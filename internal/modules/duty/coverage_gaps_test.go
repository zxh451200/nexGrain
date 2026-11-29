// 本文件补齐 duty 其余未覆盖分支：handler Update/List 出错/批量删除成功、Handover 的失败与非法 id、
// Service.Save 的各错误返回、异步导出的关键字/分页循环/出错/取消，以及 writeDutyRow。
package duty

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

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// gapDutyStore 是 core/job.Store 的最小内存实现，用于在单测里驱动一次真实的导出任务。
type gapDutyStore struct {
	mu        sync.Mutex
	j         *job.Job
	finished  *job.Job
	insertErr error
}

func (s *gapDutyStore) Insert(_ context.Context, j *job.Job) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *j
	c.ID = idgen.ID(1)
	s.j = &c
	return nil
}

func (s *gapDutyStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.ID != id {
		return nil, job.ErrNotFound
	}
	c := *s.j
	return &c, nil
}

func (s *gapDutyStore) List(context.Context, job.Filter) ([]*job.Job, int64, error) {
	return nil, 0, nil
}

func (s *gapDutyStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *gapDutyStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.Status != job.StatusQueued {
		return nil, nil
	}
	s.j.Status, s.j.Node, s.j.StartedAt = job.StatusRunning, node, &now
	c := *s.j
	return &c, nil
}

func (s *gapDutyStore) SetProgress(context.Context, idgen.ID, int, string) error { return nil }

func (s *gapDutyStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.ID != id {
		return false, nil
	}
	s.j.Status, s.j.Error, s.j.FinishedAt = status, errMsg, &now
	if status == job.StatusSuccess {
		s.j.ResultFile, s.j.ResultName, s.j.ResultSize = res.Key, res.Name, res.Size
	}
	c := *s.j
	s.finished = &c
	return true, nil
}

func (s *gapDutyStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *gapDutyStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }
func (s *gapDutyStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j != nil && s.j.ID == id {
		return s.j.Status, nil
	}
	return "", nil
}
func (s *gapDutyStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *gapDutyStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *gapDutyStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

// gapDutyManager 建一个带结果存储的 job.Manager（不自启 worker，靠 RunOnce 驱动）。
func gapDutyManager(t *testing.T, st job.Store) *job.Manager {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("建本地存储失败: %v", err)
	}
	fixed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	return job.New(job.Options{Store: st, Files: files, Node: "test", Now: func() time.Time { return fixed }})
}

// gapDutyRows 是最小可用的 duty 行（导出 Find 只需模型列的子集）。
func gapDutyRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "shift", "keeper", "handover_at", "note"}).
		AddRow(int64(1), "白班", "张三", nil, "巡查正常")
}

// ---- writeDutyRow ----

func TestGapWriteDutyRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("交接班值班", excel.SheetOptions{})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	if err := writeDutyRow(sh, &Duty{Shift: "白班", Keeper: "张三", Note: "巡查正常"}); err != nil {
		t.Fatalf("写行失败: %v", err)
	}
}

// ---- 异步导出 ----

func TestGapDutyExportJobRunWithKeyword(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `duty`").WillReturnRows(gapDutyRows())

	st := &gapDutyStore{}
	m := gapDutyManager(t, st)
	job.Register(jobTypeDutyExport, NewService(db).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := m.Submit(ctx, job.Submit{Type: jobTypeDutyExport, Owner: 1, Params: exportParams{Keyword: "白"}}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("任务应成功: %+v", st.finished)
	}
	if st.finished.ResultFile == "" || st.finished.ResultName == "" || st.finished.ResultSize <= 0 {
		t.Fatalf("结果文件元数据异常: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutyExportJobBreakWhenEmpty(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(2)))
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper", "handover_at", "note"}))

	st := &gapDutyStore{}
	m := gapDutyManager(t, st)
	job.Register(jobTypeDutyExport, NewService(db).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := m.Submit(ctx, job.Submit{Type: jobTypeDutyExport, Owner: 1}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("任务应成功: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutyExportJobFindError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `duty`").WillReturnError(errors.New("boom"))

	st := &gapDutyStore{}
	m := gapDutyManager(t, st)
	job.Register(jobTypeDutyExport, NewService(db).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := m.Submit(ctx, job.Submit{Type: jobTypeDutyExport, Owner: 1}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusFailed {
		t.Fatalf("分页查询失败应让任务失败: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler.CreateExport：操作者身份取自登录载荷 / Submit 失败分支 ----

func gapDutyClaimsRouter(svc *Service, uid idgen.ID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: uid})
		c.Next()
	})
	e.POST("/duties/export-async", NewHandler(svc).CreateExport)
	return e
}

func gapDutyPostExport(e *gin.Engine, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.With(req.Context(), idgen.ID(1)))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func TestGapDutyCreateExportWithClaims(t *testing.T) {
	st := &gapDutyStore{}
	m := gapDutyManager(t, st)
	job.Register(jobTypeDutyExport, NewService(nil).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	w := gapDutyPostExport(gapDutyClaimsRouter(NewService(nil), 42), "/duties/export-async?keyword=k")
	if w.Code != http.StatusOK {
		t.Fatalf("创建导出应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if st.j == nil || st.j.OwnerID != 42 {
		t.Fatalf("操作者应取自登录载荷: %+v", st.j)
	}
	if !strings.Contains(st.j.Params, `"keyword":"k"`) {
		t.Fatalf("任务参数应带关键字: %s", st.j.Params)
	}
}

func TestGapDutyCreateExportSubmitError(t *testing.T) {
	st := &gapDutyStore{insertErr: errors.New("boom")}
	m := gapDutyManager(t, st)
	job.Register(jobTypeDutyExport, NewService(nil).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	w := gapDutyPostExport(gapDutyClaimsRouter(NewService(nil), 1), "/duties/export-async")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("落库失败应 500，实际 %d %s", w.Code, w.Body.String())
	}
}

// ---- Handler：List 出错 / Update / 批量删除成功 ----

func TestGapDutyHandlerListError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnError(errors.New("boom"))
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/duties", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("查询出错应 500，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutyHandlerUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "张三"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `duty`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodPut, "/duties/7", `{"shift":"夜班"}`); w.Code != http.StatusOK {
		t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodPut, "/duties/abc", `{"shift":"夜班"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutyHandlerDeleteBatchOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `duty` WHERE id IN").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodDelete, "/duties?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handover：落库失败 / 非法 id ----

func TestGapDutyHandoverSaveError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "张三"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `duty`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Handover(context.Background(), 7); err == nil {
		t.Fatal("落库失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutyHandoverBadID(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/duties/abc/handover", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

// ---- Service.Save：取不到记录 / apply 出错 / Create / Save 落库失败 ----

func TestGapDutySaveUpdateNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}))
	v, err := NewService(db).Save(context.Background(), 7, Form{Shift: "夜班"})
	if err == nil || v != nil {
		t.Fatalf("取不到记录应报错并返回 nil，实际 v=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutySaveApplyError(t *testing.T) {
	db, _ := newMockDB(t)
	if _, err := NewService(db).Save(context.Background(), 0, Form{Shift: "白班", HandoverAt: strPtr("bad")}); err == nil {
		t.Fatal("非法 handoverAt 应报错")
	}
}

func TestGapDutySaveCreateError(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `duty`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := NewService(db).Save(ctx, 0, Form{Shift: "白班"}); err == nil {
		t.Fatal("Create 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapDutySaveUpdateError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "张三"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `duty`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(context.Background(), 7, Form{Shift: "夜班"}); err == nil {
		t.Fatal("Save 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
