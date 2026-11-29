// 本文件补齐 base 其余未覆盖分支：codegen 空串分支、CodeSpec 处理器、List 的 Filters/Find 出错、
// Save 与 SetStatus 的错误返回、util 的 jsonText/rawJSON，以及异步导出（真实驱动一次 worker）。
package base

import (
	"context"
	"encoding/json"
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

// ---- codegen：hasOnlyDigits 的空串分支（seqValue / validateEnterprise 走不到） ----

func TestGapHasOnlyDigits(t *testing.T) {
	if hasOnlyDigits("") {
		t.Fatal("空串应为 false")
	}
	if hasOnlyDigits("1a") {
		t.Fatal("含非数字应为 false")
	}
	if !hasOnlyDigits("012") {
		t.Fatal("纯数字应为 true")
	}
}

// ---- Handler：CodeSpec ----

func TestGapHandlerCodeSpec(t *testing.T) {
	db, _ := mockDB(t)
	e := baseRouter(NewHandler(NewService(db)))
	w := doBaseReq(e, http.MethodGet, "/bases/codes/spec", "")
	if w.Code != http.StatusOK {
		t.Fatalf("口径说明应 200，实际 %d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, ModeLST1714) || !strings.Contains(body, ModeInterface2020) {
		t.Fatalf("口径说明应含两代口径: %s", body)
	}
}

// ---- Service.List：Filters 生效、Find 出错 ----

func TestGapListWithFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `base` WHERE status = ?")).
		WithArgs("enabled").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE status = ?")).
		WithArgs("enabled", 10).
		WillReturnRows(sqlmock.NewRows(baseColumns))

	list, total, err := NewService(db).List(context.Background(), ListQuery{
		Filters: map[string]any{"status": "enabled"}, Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 0 || len(list) != 0 {
		t.Fatalf("期望空结果，实际 total=%d len=%d", total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `base`").WillReturnError(errors.New("boom"))

	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service.Save：更新时取不到记录、Create/Save 落库失败 ----

func TestGapSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows(baseColumns))

	v, err := NewService(db).Save(context.Background(), idgen.ID(7), Form{Name: "x"})
	if err == nil || v != nil {
		t.Fatalf("取不到记录应报错并返回 nil，实际 v=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapSaveCreateError(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `base`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := NewService(db).Save(ctx, 0, Form{Name: "新库"}); err == nil {
		t.Fatal("Create 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `base` SET").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Save(context.Background(), idgen.ID(7), Form{Name: "改名"}); err == nil {
		t.Fatal("Save 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service.SetStatus：查询出错 / 落库失败 ----

func TestGapSetStatusGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnError(errors.New("boom"))

	if _, err := NewService(db).SetStatus(context.Background(), idgen.ID(7), "enabled"); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapSetStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `base` SET").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).SetStatus(context.Background(), idgen.ID(7), "disabled"); err == nil {
		t.Fatal("落库失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- util：jsonText / rawJSON ----

func TestGapJSONTextAndRawJSON(t *testing.T) {
	cases := []struct {
		in   json.RawMessage
		want string
	}{
		{nil, "[]"},
		{json.RawMessage("null"), "[]"},
		{json.RawMessage("abc"), "[]"},
		{json.RawMessage(`{"a":1}`), "[]"},
		{json.RawMessage(`[1,2]`), "[1,2]"},
	}
	for _, c := range cases {
		if got := jsonText(c.in); got != c.want {
			t.Errorf("jsonText(%s)=%q，期望 %q", c.in, got, c.want)
		}
	}
	raw := []struct {
		in   string
		want string
	}{
		{"", "[]"},
		{"   ", "[]"},
		{"abc", "[]"},
		{"[1,2]", "[1,2]"},
	}
	for _, c := range raw {
		if got := string(rawJSON(c.in)); got != c.want {
			t.Errorf("rawJSON(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

// ---- 异步导出 ----

// gapJobStore 是 core/job.Store 的最小内存实现，用于在单测里驱动一次真实的导出任务。
type gapJobStore struct {
	mu        sync.Mutex
	j         *job.Job
	finished  *job.Job
	insertErr error
}

func (s *gapJobStore) Insert(_ context.Context, j *job.Job) error {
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

func (s *gapJobStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.ID != id {
		return nil, job.ErrNotFound
	}
	c := *s.j
	return &c, nil
}

func (s *gapJobStore) List(context.Context, job.Filter) ([]*job.Job, int64, error) {
	return nil, 0, nil
}

func (s *gapJobStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *gapJobStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.Status != job.StatusQueued {
		return nil, nil
	}
	s.j.Status, s.j.Node, s.j.StartedAt = job.StatusRunning, node, &now
	c := *s.j
	return &c, nil
}

func (s *gapJobStore) SetProgress(context.Context, idgen.ID, int, string) error { return nil }

func (s *gapJobStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *gapJobStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *gapJobStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }
func (s *gapJobStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j != nil && s.j.ID == id {
		return s.j.Status, nil
	}
	return "", nil
}
func (s *gapJobStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *gapJobStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *gapJobStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

// gapExportManager 建一个带结果存储的 job.Manager（不自启 worker，靠 RunOnce 驱动）。
func gapExportManager(t *testing.T, st job.Store) *job.Manager {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("建本地存储失败: %v", err)
	}
	fixed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	return job.New(job.Options{Store: st, Files: files, Node: "test", Now: func() time.Time { return fixed }})
}

func TestGapExportJobCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{}"}, func(int, string) {}); err == nil {
		t.Fatal("Count 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobNoStorage(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	reported := 0
	_, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":"kw"}`}, func(int, string) { reported++ })
	if err == nil || !strings.Contains(err.Error(), "storage unavailable") {
		t.Fatalf("无结果存储应报错，实际 %v", err)
	}
	if reported == 0 {
		t.Fatal("应汇报一次进度")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGapExportJobRunWithKeyword 真实驱动一次导出：带关键字分页读、写表头与数据行、落结果文件。
func TestGapExportJobRunWithKeyword(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `base`").WillReturnRows(baseRows())

	st := &gapJobStore{}
	m := gapExportManager(t, st)
	job.Register(jobTypeBaseExport, NewService(db).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := m.Submit(ctx, job.Submit{Type: jobTypeBaseExport, Owner: 1, Params: exportParams{Keyword: "kw"}}); err != nil {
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

// TestGapExportJobBreakWhenEmpty 行数为正但查询无行时跳出循环（不报错、产出空数据表）。
func TestGapExportJobBreakWhenEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(2)))
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows(baseColumns))

	st := &gapJobStore{}
	m := gapExportManager(t, st)
	job.Register(jobTypeBaseExport, NewService(db).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := m.Submit(ctx, job.Submit{Type: jobTypeBaseExport, Owner: 1}); err != nil {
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

// TestGapExportJobFindError 循环内分页查询失败：任务失败。
func TestGapExportJobFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `base`").WillReturnError(errors.New("boom"))

	st := &gapJobStore{}
	m := gapExportManager(t, st)
	job.Register(jobTypeBaseExport, NewService(db).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := m.Submit(ctx, job.Submit{Type: jobTypeBaseExport, Owner: 1}); err != nil {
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

// gapClaimsRouter 在路由前塞入登录载荷（模拟中间件），用于验证 CreateExport 取操作者身份。
func gapClaimsRouter(svc *Service, uid idgen.ID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: uid})
		c.Next()
	})
	e.POST("/bases/export-async", NewHandler(svc).CreateExport)
	return e
}

func gapPostExport(e *gin.Engine, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.With(req.Context(), idgen.ID(1)))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func TestGapCreateExportWithClaims(t *testing.T) {
	st := &gapJobStore{}
	m := gapExportManager(t, st)
	job.Register(jobTypeBaseExport, NewService(nil).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	w := gapPostExport(gapClaimsRouter(NewService(nil), 42), "/bases/export-async?keyword=k")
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

func TestGapCreateExportSubmitError(t *testing.T) {
	st := &gapJobStore{insertErr: errors.New("boom")}
	m := gapExportManager(t, st)
	job.Register(jobTypeBaseExport, NewService(nil).ExportJob)
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(m)

	w := gapPostExport(gapClaimsRouter(NewService(nil), 1), "/bases/export-async")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("落库失败应 500，实际 %d %s", w.Code, w.Body.String())
	}
}
