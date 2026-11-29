package calib

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 calib 尚缺的分支：异步导出真跑一遍 exportx.Run（内存 job.Store + Manager.RunOnce）、
// 导出任务提交错误分支、带登录态的占位所有者、Seed/SeedOnStartup、列表查询与更新落库报错。

// memJobStore 是 job.Store 的最小内存实现，语义与 core/job 的 GormStore 一致（状态迁移带旧状态条件）。
type memJobStore struct {
	mu        sync.Mutex
	jobs      map[idgen.ID]*job.Job
	seq       int64
	insertErr error
}

func newMemJobStore() *memJobStore { return &memJobStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *memJobStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *memJobStore) Insert(_ context.Context, j *job.Job) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *memJobStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *memJobStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *memJobStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *memJobStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.Status != job.StatusQueued {
			continue
		}
		j.Status, j.Node, j.StartedAt = job.StatusRunning, node, &now
		return s.cp(j), nil
	}
	return nil, nil
}

func (s *memJobStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *memJobStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *memJobStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *memJobStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }
func (s *memJobStore) Status(context.Context, idgen.ID) (string, error) {
	return job.StatusRunning, nil
}
func (s *memJobStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *memJobStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *memJobStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

// newCalibManager 起一个带本地结果文件存储的任务管理器（未 Start，直接用 RunOnce 驱动）。
func newCalibManager(t *testing.T, st job.Store) *job.Manager {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	return job.New(job.Options{Store: st, Files: files, Node: "test"})
}

func calibRows2() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(calibCols()).
		AddRow(int64(1), at, at, int64(1), "温度计1", "温度仪表", "TC-1", at, at, "合格", "").
		AddRow(int64(2), at, at, int64(1), "温度计2", "温度仪表", "TC-2", at, nil, "合格", "")
}

// 真跑一遍 exportx.Run：Count -> 分批 Find -> writeCalibRow -> 写结果文件 -> Finish。
func TestExportJobRunsThroughManager(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows2())

	st := newMemJobStore()
	m := newCalibManager(t, st)
	const typ = "calib.export.test.run"
	job.Register(typ, NewService(db).ExportJob)

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: typ, Owner: 7, Params: exportParams{Keyword: "温度"}})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	g, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Status != job.StatusSuccess {
		t.Fatalf("状态=%s error=%s", g.Status, g.Error)
	}
	if g.ResultFile == "" || g.ResultSize <= 0 || g.Progress != 100 {
		t.Fatalf("结果元数据异常: %+v", g)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// 关键字筛选下的分批：第一批返回不足总数，第二批空即 break（覆盖 len(rows)==0 分支）。
func TestExportJobBatchBreakWhenExhausted(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(5))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows2())
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows(calibCols()))

	st := newMemJobStore()
	m := newCalibManager(t, st)
	const typ = "calib.export.test.break"
	job.Register(typ, NewService(db).ExportJob)

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: typ, Owner: 1, Params: exportParams{}})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	m.RunOnce()
	g, _ := st.Get(context.Background(), j.ID)
	if g.Status != job.StatusSuccess {
		t.Fatalf("空批应正常结束: 状态=%s error=%s", g.Status, g.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// 分批查询报错：任务失败（覆盖闭包内的 Find 错误分支）。
func TestExportJobBatchFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(5))
	mock.ExpectQuery("FROM `calib`").WillReturnError(errors.New("boom"))

	st := newMemJobStore()
	m := newCalibManager(t, st)
	const typ = "calib.export.test.finderr"
	job.Register(typ, NewService(db).ExportJob)

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: typ, Owner: 1, Params: exportParams{}})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	m.RunOnce()
	g, _ := st.Get(context.Background(), j.ID)
	if g.Status != job.StatusFailed {
		t.Fatalf("分批查询失败应失败: 状态=%s", g.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// Count 之后被取消：闭包开头命中 ctx.Err()，在写任何行之前返回（覆盖该分支）。
func TestExportJobStopsWhenContextCanceled(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))

	st := newMemJobStore()
	m := newCalibManager(t, st)
	const typ = "calib.export.test.cancel"
	svc := NewService(db)
	job.Register(typ, func(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
		cctx, cancel := context.WithCancel(ctx)
		return svc.ExportJob(cctx, j, func(int, string) { cancel() })
	})

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: typ, Owner: 1, Params: exportParams{}})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	m.RunOnce()
	g, _ := st.Get(context.Background(), j.ID)
	if g.Status != job.StatusFailed {
		t.Fatalf("取消后应失败: 状态=%s", g.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 导出任务提交 ----

func withJobDefault(t *testing.T, m *job.Manager) {
	t.Helper()
	old := job.Default()
	job.SetDefault(m)
	t.Cleanup(func() { job.SetDefault(old) })
}

func claimsRouter(h *Handler, uid idgen.ID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/calibs/export-async", func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: uid, TenantID: 1, Username: "tester"})
		c.Next()
	}, h.CreateExport)
	return e
}

// 提交失败（非 ErrTooMany）返回 500（覆盖 switch 的通用错误分支）。
func TestCreateExportSubmitError(t *testing.T) {
	job.Register(jobTypeCalibExport, NewService(nil).ExportJob)
	withJobDefault(t, newCalibManager(t, &memJobStore{jobs: map[idgen.ID]*job.Job{}, insertErr: errors.New("boom")}))

	req := httptest.NewRequest(http.MethodPost, "/calibs/export-async", strings.NewReader(""))
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	claimsRouter(NewHandler(NewService(nil)), 7).ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("提交失败应 500，实际 %d %s", w.Code, w.Body.String())
	}
}

// 带登录态提交：操作者身份证号透传到任务（覆盖取 Claims.UserID 的分支）。
func TestCreateExportUsesClaimsActor(t *testing.T) {
	job.Register(jobTypeCalibExport, NewService(nil).ExportJob)
	st := newMemJobStore()
	withJobDefault(t, newCalibManager(t, st))

	req := httptest.NewRequest(http.MethodPost, "/calibs/export-async?keyword=k", strings.NewReader(""))
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	claimsRouter(NewHandler(NewService(nil)), 42).ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("创建导出应 200，实际 %d %s", w.Code, w.Body.String())
	}
	jobs, _, _ := st.List(context.Background(), job.Filter{})
	if len(jobs) != 1 || jobs[0].OwnerID != 42 {
		t.Fatalf("操作者应透传，实际 %+v", jobs)
	}
	var p exportParams
	if err := jobs[0].Decode(&p); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if p.ActorID != 42 || p.Keyword != "k" {
		t.Fatalf("参数不符: %+v", p)
	}
}

// ---- Seed / SeedOnStartup ----

func TestModuleSeedAndSeedOnStartup(t *testing.T) {
	db, mock := mockDB(t)
	present := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "calib:list").AddRow(int64(2), "calib:edit").AddRow(int64(3), "calib:delete")
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu`")).WillReturnRows(present())
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu`")).WillReturnRows(present())

	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service 落库报错分支 ----

func TestServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `calib`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(ctxWithTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("分页查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `calib`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 1, Form{Name: "x"}); err == nil {
		t.Fatal("更新失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
