// 本文件补齐 emergency 剩余未覆盖的语句：HTTP handler 边界（Update / List 出错 / Complete 非法 id /
// 批量删除成功）、service 的完成与保存错误分支、菜单种子 Seed/SeedOnStartup、
// 异步导出的 writeEmergencyRow 与 ExportJob 主循环，以及 CreateExport 的登录身份 / 通用错误分支。
// 风格对齐同目录 emergency_test.go（复用其 newMockDB / newTestRouter / doReq / strPtr / stubStore）。
package emergency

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

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// ---- Complete：service 写回失败 ----

func TestCoverCompleteServiceSaveError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "drill", "消防演练"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `emergency`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Complete(context.Background(), 7); err == nil {
		t.Fatal("写回失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：Complete 非法 id / List 查询失败 ----

func TestCoverCompleteHandlerBadID(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/emergencies/abc/complete", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverHandlerListError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnError(errors.New("boom"))
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/emergencies", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("列表查询失败应 500，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：Update（原先 0%）----

func TestCoverHandlerUpdate(t *testing.T) {
	t.Run("非法ID", func(t *testing.T) {
		r := newTestRouter(NewHandler(NewService(nil)))
		if w := doReq(r, http.MethodPut, "/emergencies/abc", `{"type":"drill"}`); w.Code != http.StatusBadRequest {
			t.Fatalf("非法 id 应 400，实际 %d", w.Code)
		}
	})

	t.Run("成功", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery("FROM `emergency`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "old", "旧"))
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE `emergency`").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		r := newTestRouter(NewHandler(NewService(db)))
		if w := doReq(r, http.MethodPut, "/emergencies/7", `{"type":" training "}`); w.Code != http.StatusOK {
			t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- Handler：DeleteBatch 成功（parseIDs 追加 + respond 分支）----

func TestCoverHandlerDeleteBatchOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `emergency`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodDelete, "/emergencies?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Save 的 apply 报错 / 新增写失败 / 修改写失败 ----

func TestCoverSaveErrors(t *testing.T) {
	t.Run("apply 报错", func(t *testing.T) {
		db, _ := newMockDB(t)
		if _, err := NewService(db).Save(covCtx(), 0, Form{Type: "drill", PlanAt: strPtr("bad")}); err == nil {
			t.Fatal("非法时间应报错")
		}
	})

	t.Run("新增写失败", func(t *testing.T) {
		if err := idgen.Init(1); err != nil {
			t.Fatalf("idgen.Init: %v", err)
		}
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO `emergency`").WillReturnError(errors.New("boom"))
		mock.ExpectRollback()
		if _, err := NewService(db).Save(covCtx(), 0, Form{Type: "drill"}); err == nil {
			t.Fatal("新增写失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改写失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery("FROM `emergency`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "old", "旧"))
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE `emergency`").WillReturnError(errors.New("boom"))
		mock.ExpectRollback()
		if _, err := NewService(db).Save(covCtx(), 7, Form{Type: "drill"}); err == nil {
			t.Fatal("修改写失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改不存在", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery("FROM `emergency`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
		if _, err := NewService(db).Save(covCtx(), 7, Form{Type: "drill"}); err == nil {
			t.Fatal("记录不存在应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- 导出：writeEmergencyRow（原先 0%）----

func TestCoverWriteEmergencyRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("应急培训", excel.SheetOptions{})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	at := time.Date(2026, 10, 18, 15, 4, 5, 0, time.UTC)
	if err := writeEmergencyRow(sh, &Emergency{
		Type: "drill", Title: "演练", PlanAt: &at, ActualAt: &at,
		Host: "张三", Participants: 5, Location: "1号库", Result: "合格",
	}); err != nil {
		t.Fatalf("写行失败: %v", err)
	}
	// 时间字段为 nil 时写空单元格。
	if err := writeEmergencyRow(sh, &Emergency{Type: "other"}); err != nil {
		t.Fatalf("空时间写行失败: %v", err)
	}
}

// ---- CreateExport：登录身份分支 + 通用错误分支 ----

func TestCoverCreateExportClaims(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	st := &stubStore{}
	job.SetDefault(job.New(job.Options{Store: st, Node: "test"}))
	job.Register(jobTypeEmergencyExport, NewService(nil).ExportJob)

	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: 5})
		c.Next()
	})
	e.POST("/emergencies/export-async", NewHandler(NewService(nil)).CreateExport)

	req := httptest.NewRequest(http.MethodPost, "/emergencies/export-async?keyword=abc", nil)
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d %s", w.Code, w.Body.String())
	}
	if st.stored == nil || st.stored.OwnerID != 5 {
		t.Fatalf("应以登录用户为 Owner，实际 %+v", st.stored)
	}
}

func TestCoverCreateExportGenericError(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(job.New(job.Options{Store: &stubStore{}, Node: "test"}))
	job.Register(jobTypeEmergencyExport, NewService(nil).ExportJob)
	r := newTestRouter(NewHandler(NewService(nil)))
	// 请求不带租户：Submit 返回 ErrNoTenant（非 ErrTooMany），走通用错误分支。
	if w := doReq(r, http.MethodPost, "/emergencies/export-async", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("无租户应 500，实际 %d %s", w.Code, w.Body.String())
	}
}

// ---- 菜单种子 Seed / SeedOnStartup ----

func TestCoverSeedMenus(t *testing.T) {
	t.Run("幂等已齐全", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "emergency:list").
			AddRow(int64(2), "emergency:edit").
			AddRow(int64(3), "emergency:delete")
		mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(rows)
		if err := (module{}).Seed(db); err != nil {
			t.Fatalf("Seed 失败: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("补插缺失", func(t *testing.T) {
		if err := idgen.Init(1); err != nil {
			t.Fatalf("idgen.Init: %v", err)
		}
		db, mock := newMockDB(t)
		mock.ExpectQuery("FROM `sys_menu`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "emergency:list"))
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(2, 1))
		mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(3, 1))
		mock.ExpectCommit()
		if err := (module{}).SeedOnStartup(db); err != nil {
			t.Fatalf("SeedOnStartup 出错: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("查询失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
		if err := (module{}).SeedOnStartup(db); err == nil {
			t.Fatal("查询失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- ExportJob：端到端跑主循环（需要带结果存储的 job.Manager）----

// covStore 是 job.Store 的功能完整的内存实现，用于驱动 Manager.RunOnce 真正执行 ExportJob。
type covStore struct {
	mu     sync.Mutex
	seq    int64
	jobs   map[idgen.ID]*job.Job
	insErr error
}

func newCovStore() *covStore { return &covStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *covStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *covStore) Insert(_ context.Context, j *job.Job) error {
	if s.insErr != nil {
		return s.insErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *covStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *covStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *covStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *covStore) Claim(_ context.Context, types []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.Status != job.StatusQueued {
			continue
		}
		ok := false
		for _, t := range types {
			if t == j.Type {
				ok = true
				break
			}
		}
		if !ok {
			continue
		}
		j.Status, j.Node, j.StartedAt = job.StatusRunning, node, &now
		return s.cp(j), nil
	}
	return nil, nil
}

func (s *covStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *covStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *covStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *covStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }
func (s *covStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", nil
}
func (s *covStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *covStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *covStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

func covCtx() context.Context { return tenant.With(context.Background(), 1) }

func newExportManager(t *testing.T) (*job.Manager, *covStore) {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st := newCovStore()
	return job.New(job.Options{Store: st, Files: files, Node: "test"}), st
}

func TestCoverExportJobSuccess(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeEmergencyExport, NewService(db).ExportJob)
	m, st := newExportManager(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title", "host", "participants"}).
			AddRow(int64(1), "drill", "火灾演练", "张三", 5).
			AddRow(int64(2), "training", "安全培训", "李四", 8))

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{
		Type: jobTypeEmergencyExport, Owner: 1, Params: emergencyExportParams{Keyword: "演练"},
	})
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
	if g.Status != job.StatusSuccess || g.ResultFile == "" {
		t.Fatalf("导出应成功: %+v", g)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobRowQueryError(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeEmergencyExport, NewService(db).ExportJob)
	m, st := newExportManager(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `emergency`").WillReturnError(errors.New("boom"))

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: jobTypeEmergencyExport, Owner: 1})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	g, _ := st.Get(context.Background(), j.ID)
	if g.Status != job.StatusFailed {
		t.Fatalf("行查询失败应标记失败: %+v", g)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobEmptyBreak(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeEmergencyExport, NewService(db).ExportJob)
	m, st := newExportManager(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}))

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: jobTypeEmergencyExport, Owner: 1})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	g, _ := st.Get(context.Background(), j.ID)
	if g.Status != job.StatusSuccess {
		t.Fatalf("空结果也应成功: %+v", g)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
