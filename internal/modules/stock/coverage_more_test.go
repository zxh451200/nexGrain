package stock

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 stock 剩余未覆盖分支：Service List/Save 的 DB 报错、parseIDs 非法 id、
// 储存年限未来日期归零、损溢落库 / 列表报错与判定边界、模块 Seed/SeedOnStartup，
// 以及异步导出 ExportJob 的真正执行路径（内存 Store + Manager.RunOnce 驱动）。

// ---- Service：DB 报错分支 ----

func TestServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(ctxWithTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Save(ctxWithTenant(), 12, Form{Warehouse: "x"}); err == nil {
		t.Fatal("更新不存在的记录应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `stock`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 1, Form{Warehouse: "x"}); err == nil {
		t.Fatal("UPDATE 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：批量删除里的非法 id ----

func TestHandlerDeleteBatchInvalidID(t *testing.T) {
	db, _ := mockDB(t)
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodDelete, "/stocks?ids=1,abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("含非法 id 应 400，实际 %d", w.Code)
	}
}

// ---- 储存年限：未来入库日期归零 ----

func TestLifecycleFutureDateClamped(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "in_date"}).AddRow(int64(1), time.Now().AddDate(3, 0, 0)))
	got, err := NewService(db).Lifecycle(context.Background(), 1)
	if err != nil {
		t.Fatalf("Lifecycle 出错: %v", err)
	}
	if got.Years != 0 || got.Overdue {
		t.Fatalf("未来入库日期应归零且不超期，实际 %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 损溢：判定情形三未超定额；落库 / 列表报错 ----

func TestJudgeLossCaseThreeWithinQuota(t *testing.T) {
	r := &LossSurplusResult{
		StorageWaterImpurityLoss: 10,
		StorageWaterImpurityGain: 5,
		StorageLoss:              30,
		NaturalLossQuota:         100,
	}
	judgeLoss(r, 50)
	if r.LossClause != "三" || r.ReasonableLoss != r.StorageLoss || r.ExcessLoss != 0 {
		t.Fatalf("情形三未超定额应全额认定合理损耗: %+v", r)
	}
}

func TestCreateLossSurplusWriteError(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `stock_loss_surplus`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).CreateLossSurplus(ctxWithTenant(), LossSurplusForm{BizDate: ptr("2026-03-01")}); err == nil {
		t.Fatal("落库失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListLossSurplusFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock_loss_surplus`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock_loss_surplus`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).ListLossSurplus(ctxWithTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 模块：Seed / SeedOnStartup ----

func TestModuleSeedAndStartup(t *testing.T) {
	seedRows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "stock:list").AddRow(int64(2), "stock:edit").AddRow(int64(3), "stock:delete")
	}
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(seedRows())
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	db2, mock2 := mockDB(t)
	mock2.ExpectQuery("FROM `sys_menu`").WillReturnRows(seedRows())
	if err := (module{}).SeedOnStartup(db2); err != nil {
		t.Fatalf("SeedOnStartup 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 异步导出：真跑一遍 ExportJob ----

// discardStorage 是不落盘的 Storage：把内容读掉后丢弃，用于正常导出路径。
type discardStorage struct{}

func (discardStorage) Put(_ context.Context, _ string, r io.Reader, _ int64, _ storage.PutOptions) error {
	_, err := io.Copy(io.Discard, r)
	return err
}
func (discardStorage) PutStream(_ context.Context, _ string, r io.Reader, _ storage.PutOptions) error {
	_, err := io.Copy(io.Discard, r)
	return err
}
func (discardStorage) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return nil, storage.ErrNotFound
}
func (discardStorage) Delete(context.Context, string) error         { return nil }
func (discardStorage) Exists(context.Context, string) (bool, error) { return false, nil }
func (discardStorage) Stat(context.Context, string) (*storage.ObjectInfo, error) {
	return nil, storage.ErrNotFound
}
func (discardStorage) PresignGet(context.Context, string, time.Duration, storage.PresignOptions) (string, error) {
	return "", storage.ErrNotSupported
}

// errStorageDown 模拟结果存储不可用。
var errStorageDown = errors.New("storage down")

// failStorage 的 PutStream 立即失败，使 WriteResult 在写表头时就断开管道。
type failStorage struct{}

func (failStorage) Put(context.Context, string, io.Reader, int64, storage.PutOptions) error {
	return errStorageDown
}
func (failStorage) PutStream(context.Context, string, io.Reader, storage.PutOptions) error {
	return errStorageDown
}
func (failStorage) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return nil, errStorageDown
}
func (failStorage) Delete(context.Context, string) error         { return nil }
func (failStorage) Exists(context.Context, string) (bool, error) { return false, errStorageDown }
func (failStorage) Stat(context.Context, string) (*storage.ObjectInfo, error) {
	return nil, errStorageDown
}
func (failStorage) PresignGet(context.Context, string, time.Duration, storage.PresignOptions) (string, error) {
	return "", errStorageDown
}

// stockStore 是内存 job.Store，用于在不连 sys_job 的情况下驱动 Manager.RunOnce。
type stockStore struct {
	mu   sync.Mutex
	jobs map[idgen.ID]*job.Job
	seq  int64
}

func newStockStore() *stockStore { return &stockStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *stockStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *stockStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *stockStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *stockStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *stockStore) CountActive(_ context.Context, owner idgen.ID) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, j := range s.jobs {
		if j.OwnerID == owner && (j.Status == job.StatusQueued || j.Status == job.StatusRunning) {
			n++
		}
	}
	return n, nil
}

func (s *stockStore) Claim(_ context.Context, types []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *job.Job
	for _, j := range s.jobs {
		if j.Status != job.StatusQueued || !containsStr(types, j.Type) {
			continue
		}
		if best == nil || j.ID < best.ID {
			best = j
		}
	}
	if best == nil {
		return nil, nil
	}
	best.Status, best.Node, best.StartedAt = job.StatusRunning, node, &now
	return s.cp(best), nil
}

func containsStr(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (s *stockStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *stockStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.Status != job.StatusRunning {
		return false, nil
	}
	j.Status, j.FinishedAt, j.Error = status, &now, errMsg
	if status == job.StatusSuccess {
		j.Progress, j.ResultFile, j.ResultName, j.ResultSize = 100, res.Key, res.Name, res.Size
	}
	return true, nil
}

func (s *stockStore) Cancel(_ context.Context, id idgen.ID, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || (j.Status != job.StatusQueued && j.Status != job.StatusRunning) {
		return false, nil
	}
	j.Status, j.FinishedAt = job.StatusCanceled, &now
	return true, nil
}

func (s *stockStore) Requeue(_ context.Context, id idgen.ID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.Status != job.StatusFailed {
		return false, nil
	}
	j.Status, j.Progress, j.Error, j.Node, j.StartedAt, j.FinishedAt = job.StatusQueued, 0, "", "", nil, nil
	return true, nil
}

func (s *stockStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", job.ErrNotFound
}

func (s *stockStore) ResetRunning(_ context.Context, node, msg string, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, j := range s.jobs {
		if j.Status == job.StatusRunning && j.Node == node {
			j.Status, j.Error, j.FinishedAt = job.StatusFailed, msg, &now
			n++
		}
	}
	return n, nil
}

func (s *stockStore) Delete(_ context.Context, id idgen.ID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && job.IsFinal(j.Status) {
		delete(s.jobs, id)
		return true, nil
	}
	return false, nil
}

func (s *stockStore) Expired(_ context.Context, before time.Time, limit int) ([]*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*job.Job
	for _, j := range s.jobs {
		if job.IsFinal(j.Status) && j.FinishedAt != nil && j.FinishedAt.Before(before) && len(out) < limit {
			out = append(out, s.cp(j))
		}
	}
	return out, nil
}

// runStockExport 用内存 Store + 给定 Storage 真正跑一遍 stock.export 处理器并返回终态。
func runStockExport(t *testing.T, db *gorm.DB, files storage.Storage) *job.Job {
	t.Helper()
	st := newStockStore()
	m := job.New(job.Options{Store: st, Files: files, Node: "test",
		FlushEvery: 5 * time.Millisecond, PollEvery: 5 * time.Millisecond, MaxPerUser: 100})
	t.Cleanup(m.Stop)
	job.Register(jobTypeStockExport, NewService(db).ExportJob)
	j, err := m.Submit(ctxWithTenant(), job.Submit{Type: jobTypeStockExport, Owner: 1, Params: exportParams{}})
	if err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("RunOnce 未执行任务")
	}
	got, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatalf("读取终态出错: %v", err)
	}
	return got
}

func TestExportJobRunsAndWrites(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	got := runStockExport(t, db, discardStorage{})
	if got.Status != job.StatusSuccess || got.ResultName == "" {
		t.Fatalf("导出应成功并产出结果文件: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestExportJobEmptyBatchBreaks(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(5))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows(stockCols()))
	got := runStockExport(t, db, discardStorage{})
	if got.Status != job.StatusSuccess {
		t.Fatalf("空批次应正常结束: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestExportJobQueryErrorFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock`").WillReturnError(errors.New("boom"))
	got := runStockExport(t, db, discardStorage{})
	if got.Status != job.StatusFailed {
		t.Fatalf("分批查询失败应标记失败: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestExportJobStorageUnavailableFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	got := runStockExport(t, db, failStorage{})
	if got.Status != job.StatusFailed {
		t.Fatalf("结果存储不可用应标记失败: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- CreateExport：带登录态但缺租户 → Submit 走通用错误分支 ----

func TestCreateExportClaimsAndSubmitError(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)

	job.Register(jobTypeStockExport, NewService(nil).ExportJob)
	job.SetDefault(job.New(job.Options{Store: newStockStore(), Node: "test"}))

	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) { auth.SetClaims(c, &auth.Claims{UserID: 42, TenantID: 1}) })
	e.POST("/stocks/export-async", NewHandler(NewService(nil)).CreateExport)

	// 请求未带租户：Submit 返回 ErrNoTenant，走 switch 的通用错误分支（同时覆盖 actorID=cl.UserID）。
	req := httptest.NewRequest(http.MethodPost, "/stocks/export-async", nil)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("提交失败应 500，实际 %d %s", w.Code, w.Body.String())
	}
}
