package pesticide

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 pesticide 里真正跑异步导出、流转事务中途失败、handler 错误分支与 Save 写失败的路径。
// 复用 coverage_test.go 的 mockDB / newPesticideEngine / doJSON / expectSealAppend / setJobDefault。

// ---- 内存版 job.Store：驱动 job.Manager.RunOnce 真跑一遍 exportx.Run ----

type memJobStore struct {
	mu       sync.Mutex
	queued   *job.Job
	finished bool
	status   string
}

func (s *memJobStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	s.queued = j
	s.mu.Unlock()
	return nil
}

func (s *memJobStore) Get(_ context.Context, _ idgen.ID) (*job.Job, error) { return nil, nil }

func (s *memJobStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	return nil, 0, nil
}

func (s *memJobStore) CountActive(_ context.Context, _ idgen.ID) (int64, error) { return 0, nil }

func (s *memJobStore) Claim(_ context.Context, _ []string, _ string, _ time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.queued
	s.queued = nil
	return j, nil
}

func (s *memJobStore) SetProgress(_ context.Context, _ idgen.ID, _ int, _ string) error { return nil }

func (s *memJobStore) Finish(_ context.Context, _ idgen.ID, status string, _ job.ResultFile, _ string, _ time.Time) (bool, error) {
	s.mu.Lock()
	s.finished, s.status = true, status
	s.mu.Unlock()
	return true, nil
}

func (s *memJobStore) Cancel(_ context.Context, _ idgen.ID, _ time.Time) (bool, error) {
	return false, nil
}

func (s *memJobStore) Requeue(_ context.Context, _ idgen.ID) (bool, error) { return false, nil }

func (s *memJobStore) Status(_ context.Context, _ idgen.ID) (string, error) {
	return job.StatusRunning, nil
}

func (s *memJobStore) ResetRunning(_ context.Context, _, _ string, _ time.Time) (int64, error) {
	return 0, nil
}

func (s *memJobStore) Delete(_ context.Context, _ idgen.ID) (bool, error) { return false, nil }

func (s *memJobStore) Expired(_ context.Context, _ time.Time, _ int) ([]*job.Job, error) {
	return nil, nil
}

func (s *memJobStore) finishedStatus() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// buildExportManager 装配一个带内存 Store + 本地临时存储的 Manager，并登记药剂导出处理器。
func buildExportManager(t *testing.T, db *gorm.DB) (*job.Manager, *memJobStore) {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("本地存储初始化失败: %v", err)
	}
	ms := &memJobStore{}
	mgr := job.New(job.Options{Store: ms, Files: files, FlushEvery: time.Hour, PollEvery: time.Hour})
	job.Register(jobTypePesticideExport, NewService(db).ExportJob)
	return mgr, ms
}

func seedExportJob(ms *memJobStore, params string) {
	j := &job.Job{Type: jobTypePesticideExport, Params: params, Status: job.StatusQueued}
	j.ID = idgen.ID(9100)
	j.TenantID = idgen.ID(1)
	ms.queued = j
}

// exportBatchFind 是导出循环里按 id 游标分批读取的 SQL（关键字为空时）。
const exportBatchFind = "SELECT * FROM `pesticide` WHERE id > ? ORDER BY id ASC LIMIT ?"

// countExpect 声明一次导出计数查询。
func countExpect(mock sqlmock.Sqlmock, n int64) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(n))
}

// ---- ExportJob 经 Manager.RunOnce 真跑（成功 / 空结果 / 循环内查询失败 / 取消）----

func TestCoverExportJobRunSuccessPesticide(t *testing.T) {
	db, mock := mockDB(t)
	countExpect(mock, 2)
	mock.ExpectQuery(regexp.QuoteMeta(exportBatchFind)).
		WillReturnRows(sqlmock.NewRows(coverPesticideColumns).
			AddRow(int64(1), time.Now(), time.Now(), int64(1), "磷化铝", "B-1", 20.0, "kg", "in_stock", nil).
			AddRow(int64(2), time.Now(), time.Now(), int64(1), "敌敌畏", "B-2", 3.0, "L", "issued", nil))

	mgr, ms := buildExportManager(t, db)
	seedExportJob(ms, `{"keyword":""}`)
	if !mgr.RunOnce() {
		t.Fatal("RunOnce 应执行一个任务")
	}
	if got := ms.finishedStatus(); got != job.StatusSuccess {
		t.Fatalf("任务终态=%q，期望 success", got)
	}
	if !ms.finished {
		t.Fatal("Finish 未被调用")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobRunZeroRowsPesticide(t *testing.T) {
	db, mock := mockDB(t)
	countExpect(mock, 5)
	mock.ExpectQuery(regexp.QuoteMeta(exportBatchFind)).WillReturnRows(sqlmock.NewRows(coverPesticideColumns))

	mgr, ms := buildExportManager(t, db)
	seedExportJob(ms, `{"keyword":""}`)
	if !mgr.RunOnce() {
		t.Fatal("RunOnce 应执行一个任务")
	}
	if got := ms.finishedStatus(); got != job.StatusSuccess {
		t.Fatalf("任务终态=%q，期望 success", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobRunLoopQueryErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	countExpect(mock, 5)
	mock.ExpectQuery(regexp.QuoteMeta(exportBatchFind)).WillReturnError(errors.New("boom"))

	mgr, ms := buildExportManager(t, db)
	seedExportJob(ms, `{"keyword":""}`)
	if !mgr.RunOnce() {
		t.Fatal("RunOnce 应执行一个任务")
	}
	if got := ms.finishedStatus(); got != job.StatusFailed {
		t.Fatalf("任务终态=%q，期望 failed", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- CreateExport：登录态 / 并发超限 / 提交报错 ----

func exportEngineWithClaims(db *gorm.DB, cl *auth.Claims) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	if cl != nil {
		e.Use(func(c *gin.Context) {
			auth.SetClaims(c, cl)
			c.Next()
		})
	}
	h := NewHandler(NewService(db))
	e.Group("/api/v1").POST("/pesticides/export-async", h.CreateExport)
	return e
}

func TestCoverCreateExportTooManyPesticide(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypePesticideExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), MaxPerUser: 1}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))

	w := doJSON(t, exportEngineWithClaims(db, &auth.Claims{UserID: 42}), http.MethodPost, "/api/v1/pesticides/export-async", `{"keyword":""}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("code=%d，期望 429 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportSubmitErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypePesticideExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db)}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnError(errors.New("boom"))

	w := doJSON(t, exportEngineWithClaims(db, nil), http.MethodPost, "/api/v1/pesticides/export-async", `{"keyword":""}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Flow 事务中途失败 + 空动作归一 ----

func TestCoverFlowEmptyActionPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8101)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverPesticideColumns).
			AddRow(int64(id), time.Now(), time.Now(), int64(1), "磷化铝", "B-1", 20.0, "kg", "", nil))
	expectSealAppend(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Flow(tenant.With(context.Background(), 1), id, "issue", "", false)
	if err != nil {
		t.Fatalf("Flow 出错: %v", err)
	}
	if v == nil || v.Action != "issued" {
		t.Fatalf("Flow 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverFlowSealAppendErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8102)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Flow(tenant.With(context.Background(), 1), id, "issue", "", false); err == nil {
		t.Fatal("留痕写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverFlowLedgerAppendErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8103)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `pesticide_ledger`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Flow(tenant.With(context.Background(), 1), id, "issue", "", false); err == nil {
		t.Fatal("台账写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：respond 错误分支 + parseIDs 跳过空串 ----

func TestCoverRespondErrorBranchPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverPesticideColumns))
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides/999", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverParseIDsSkipEmptyPesticide(t *testing.T) {
	ids, ok := parseIDs([]string{" ", "7", ""})
	if !ok || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("解析=%v ok=%v，期望仅 [7]", ids, ok)
	}
}

// ---- Service.Save 三条失败路径 ----

func TestCoverServiceSaveErrorsPesticide(t *testing.T) {
	t.Run("取记录失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverPesticideColumns))
		if _, err := NewService(db).Save(context.Background(), 999, Form{Name: "x"}); err == nil {
			t.Fatal("记录不存在应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("新增写失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `pesticide`")).WillReturnError(errors.New("boom"))
		if _, err := NewService(db).Save(tenant.With(context.Background(), 1), 0, Form{Name: "x"}); err == nil {
			t.Fatal("新增写失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改写失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnError(errors.New("boom"))
		if _, err := NewService(db).Save(tenant.With(context.Background(), 1), 8001, Form{Name: "x"}); err == nil {
			t.Fatal("修改写失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}
