package energy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

// coverage_gaps_test.go 补齐 energy 剩余未覆盖分支：Service List/Save/Summary 的 DB 报错、
// summarize 按仓房排序的并列兜底、模块 Seed/SeedOnStartup、CreateExport 的登录态与通用错误，
// 以及异步导出 ExportJob 的真正执行路径（内存 Store + Manager.RunOnce 驱动）。
// 复用同包既有 mockDB / energyRows / ctxWithTenant 等辅助，不重复既有断言。

// ---- Service：DB 报错分支 ----

func TestGapServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(ctxWithTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `biz_energy`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 1, Form{Warehouse: "x", Kind: KindElectricity}); err == nil {
		t.Fatal("UPDATE 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapServiceSummaryFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Summary(ctxWithTenant(), SummaryQuery{}); err == nil {
		t.Fatal("汇总取数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- summarize：按仓房碳排并列时按仓房名兜底排序 ----

func TestGapSummarizeWarehouseTieBreak(t *testing.T) {
	rows := []aggRow{
		newAggRow("b仓", KindElectricity, 1000, 0, "kW·h", date(2026, 1, 1)),
		newAggRow("a仓", KindElectricity, 1000, 0, "kW·h", date(2026, 1, 1)),
	}
	_, byWarehouse, _, _ := summarize(rows)
	if len(byWarehouse) != 2 || byWarehouse[0].Warehouse != "a仓" || byWarehouse[1].Warehouse != "b仓" {
		t.Fatalf("碳排并列应按仓房名升序兜底: %+v", byWarehouse)
	}
}

// ---- 模块：Seed / SeedOnStartup ----

func TestGapModuleSeedAndStartup(t *testing.T) {
	seedRows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "energy:list").
			AddRow(int64(2), "energy:edit").
			AddRow(int64(3), "energy:delete")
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

// ---- CreateExport：登录态 actorID + Submit 通用错误 ----

func TestGapCreateExportClaimsAndGenericError(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	job.Register(jobTypeEnergyExport, NewService(nil).ExportJob)
	job.SetDefault(job.New(job.Options{Store: newEnergyStore(), Node: "test"}))

	gin.SetMode(gin.TestMode)
	withClaims := func() *gin.Engine {
		e := gin.New()
		e.Use(func(c *gin.Context) { auth.SetClaims(c, &auth.Claims{UserID: 11, TenantID: 1}) })
		e.POST("/energies/export-async", NewHandler(NewService(nil)).CreateExport)
		return e
	}

	req := httptest.NewRequest(http.MethodPost, "/energies/export-async?keyword=k", nil)
	req = req.WithContext(ctxWithTenant())
	w := httptest.NewRecorder()
	withClaims().ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"energy.export"`) {
		t.Fatalf("带登录态创建导出应 200: %d %s", w.Code, w.Body.String())
	}

	// 带登录态但不带租户：Submit 返回 ErrNoTenant，走 switch 的通用错误分支。
	req2 := httptest.NewRequest(http.MethodPost, "/energies/export-async", nil)
	w2 := httptest.NewRecorder()
	withClaims().ServeHTTP(w2, req2)
	if w2.Code != http.StatusInternalServerError {
		t.Fatalf("提交失败应 500，实际 %d %s", w2.Code, w2.Body.String())
	}
}

// ---- 异步导出：内存 Store + 给定 Storage 真跑一遍 ExportJob ----

// energyDiscardStorage 是不落盘的 Storage：把内容读掉后丢弃，用于正常导出路径。
type energyDiscardStorage struct{}

func (energyDiscardStorage) Put(_ context.Context, _ string, r io.Reader, _ int64, _ storage.PutOptions) error {
	_, err := io.Copy(io.Discard, r)
	return err
}
func (energyDiscardStorage) PutStream(_ context.Context, _ string, r io.Reader, _ storage.PutOptions) error {
	_, err := io.Copy(io.Discard, r)
	return err
}
func (energyDiscardStorage) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return nil, storage.ErrNotFound
}
func (energyDiscardStorage) Delete(context.Context, string) error { return nil }
func (energyDiscardStorage) Exists(context.Context, string) (bool, error) {
	return false, nil
}
func (energyDiscardStorage) Stat(context.Context, string) (*storage.ObjectInfo, error) {
	return nil, storage.ErrNotFound
}
func (energyDiscardStorage) PresignGet(context.Context, string, time.Duration, storage.PresignOptions) (string, error) {
	return "", storage.ErrNotSupported
}

var errEnergyStorageDown = errors.New("storage down")

// energyFailStorage 的 PutStream 立即失败，使结果写入在流式写出时断开。
type energyFailStorage struct{}

func (energyFailStorage) Put(context.Context, string, io.Reader, int64, storage.PutOptions) error {
	return errEnergyStorageDown
}
func (energyFailStorage) PutStream(context.Context, string, io.Reader, storage.PutOptions) error {
	return errEnergyStorageDown
}
func (energyFailStorage) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return nil, errEnergyStorageDown
}
func (energyFailStorage) Delete(context.Context, string) error { return nil }
func (energyFailStorage) Exists(context.Context, string) (bool, error) {
	return false, errEnergyStorageDown
}
func (energyFailStorage) Stat(context.Context, string) (*storage.ObjectInfo, error) {
	return nil, errEnergyStorageDown
}
func (energyFailStorage) PresignGet(context.Context, string, time.Duration, storage.PresignOptions) (string, error) {
	return "", errEnergyStorageDown
}

// energyStore 是内存 job.Store，用于在不连 sys_job 的情况下驱动 Manager.RunOnce。
type energyStore struct {
	mu   sync.Mutex
	jobs map[idgen.ID]*job.Job
	seq  int64
}

func newEnergyStore() *energyStore { return &energyStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *energyStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *energyStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *energyStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *energyStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *energyStore) CountActive(_ context.Context, owner idgen.ID) (int64, error) {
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

func (s *energyStore) Claim(_ context.Context, types []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *job.Job
	for _, j := range s.jobs {
		if j.Status != job.StatusQueued || !energyContains(types, j.Type) {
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

func energyContains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (s *energyStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *energyStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *energyStore) Cancel(_ context.Context, id idgen.ID, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || (j.Status != job.StatusQueued && j.Status != job.StatusRunning) {
		return false, nil
	}
	j.Status, j.FinishedAt = job.StatusCanceled, &now
	return true, nil
}

func (s *energyStore) Requeue(_ context.Context, id idgen.ID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.Status != job.StatusFailed {
		return false, nil
	}
	j.Status, j.Progress, j.Error, j.Node, j.StartedAt, j.FinishedAt = job.StatusQueued, 0, "", "", nil, nil
	return true, nil
}

func (s *energyStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", job.ErrNotFound
}

func (s *energyStore) ResetRunning(_ context.Context, node, msg string, now time.Time) (int64, error) {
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

func (s *energyStore) Delete(_ context.Context, id idgen.ID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && job.IsFinal(j.Status) {
		delete(s.jobs, id)
		return true, nil
	}
	return false, nil
}

func (s *energyStore) Expired(_ context.Context, before time.Time, limit int) ([]*job.Job, error) {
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

// runEnergyExport 用内存 Store + 给定 Storage 真正跑一遍 energy.export 处理器并返回终态。
func runEnergyExport(t *testing.T, db *gorm.DB, files storage.Storage) *job.Job {
	t.Helper()
	st := newEnergyStore()
	m := job.New(job.Options{Store: st, Files: files, Node: "test", MaxPerUser: 100})
	t.Cleanup(m.Stop)
	job.Register(jobTypeEnergyExport, NewService(db).ExportJob)
	j, err := m.Submit(ctxWithTenant(), job.Submit{Type: jobTypeEnergyExport, Owner: 1, Params: exportParams{}})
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

func TestGapExportJobRunsAndWrites(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	got := runEnergyExport(t, db, energyDiscardStorage{})
	if got.Status != job.StatusSuccess || got.ResultName == "" {
		t.Fatalf("导出应成功并产出结果文件: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobEmptyBatchBreaks(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(5))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows(energyCols()))
	got := runEnergyExport(t, db, energyDiscardStorage{})
	if got.Status != job.StatusSuccess {
		t.Fatalf("空批次应正常结束: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobQueryErrorFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(errors.New("boom"))
	got := runEnergyExport(t, db, energyDiscardStorage{})
	if got.Status != job.StatusFailed {
		t.Fatalf("分批查询失败应标记失败: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobStorageUnavailableFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	got := runEnergyExport(t, db, energyFailStorage{})
	if got.Status != job.StatusFailed {
		t.Fatalf("结果存储不可用应标记失败: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
