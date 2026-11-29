// 本文件补 duty 现有测试未覆盖的部分：模块注册 / 菜单种子、Form.apply、
// 依赖 DB 的列表 / 详情 / 增改删（go-sqlmock）、重复交接班、异步导出与 HTTP 层。
// 纯函数（parseTime/likeArg/jsonText/rawJSON）已由 duty_test.go 覆盖，这里不再重复。
package duty

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/job"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("打开 gorm 失败: %v", err)
	}
	return db, mock
}

func strPtr(s string) *string { return &s }

func newTestRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/duties", h.List)
	r.GET("/duties/:id", h.Get)
	r.POST("/duties/:id/handover", h.Handover)
	r.POST("/duties/export-async", h.CreateExport)
	r.POST("/duties", h.Create)
	r.PUT("/duties/:id", h.Update)
	r.DELETE("/duties/:id", h.Delete)
	r.DELETE("/duties", h.DeleteBatch)
	return r
}

func doReq(r *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestModuleNameAndRegister(t *testing.T) {
	if got := (module{}).Name(); got != "duty" {
		t.Fatalf("模块名=%q，期望 duty", got)
	}
	gin.SetMode(gin.TestMode)
	e := gin.New()
	// 同一 method+path 重复注册 gin 会 panic，提前到测试期暴露。
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

func TestSeedMenusPropagatesError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
	if err := (module{}).Seed(db); err == nil {
		t.Fatal("Seed 应把查询错误上抛")
	}
	mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
	if err := (module{}).SeedOnStartup(db); err == nil {
		t.Fatal("SeedOnStartup 应把查询错误上抛")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestFormApply(t *testing.T) {
	m := &Duty{}
	if err := (Form{Shift: " 白班 ", Keeper: " 张三 ", Note: " 巡查 "}).apply(m); err != nil {
		t.Fatalf("apply 不应报错: %v", err)
	}
	if m.Shift != "白班" || m.Keeper != "张三" || m.Note != " 巡查 " {
		t.Fatalf("字段处理异常: %+v", m)
	}
	if m.HandoverAt != nil {
		t.Fatal("未给 handoverAt 时应为 nil")
	}
	ok := "2026-10-18 15:04:05"
	if err := (Form{Shift: "白班", HandoverAt: &ok}).apply(&Duty{}); err != nil {
		t.Fatalf("合法 handoverAt 不应报错: %v", err)
	}
	if err := (Form{Shift: "白班", HandoverAt: strPtr("bad")}).apply(&Duty{}); err == nil {
		t.Fatal("非法 handoverAt 应报错")
	}
}

func TestListWithKeywordAndFilter(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper", "note"}).AddRow(int64(5), "白班", "张三", "巡查正常"))
	list, total, err := NewService(db).List(context.Background(),
		ListQuery{Keyword: " 白班 ", Filters: map[string]any{"keeper": "张三"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Keeper != "张三" {
		t.Fatalf("结果异常: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListCountError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Count 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListFindError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `duty`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "张三"))
	v, err := NewService(db).Get(context.Background(), 7)
	if err != nil || v == nil || v.ID != 7 {
		t.Fatalf("Get 异常: v=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `duty`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	ctx := tenant.With(context.Background(), 1)
	v, err := NewService(db).Save(ctx, 0, Form{Shift: "白班", Keeper: "张三"})
	if err != nil {
		t.Fatalf("Save(新增) 报错: %v", err)
	}
	if v.ID == 0 || v.Shift != "白班" {
		t.Fatalf("新增结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "旧"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `duty`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(context.Background(), 7, Form{Shift: " 夜班 ", Keeper: "李四"})
	if err != nil {
		t.Fatalf("Save(修改) 报错: %v", err)
	}
	if v.Shift != "夜班" || v.Keeper != "李四" {
		t.Fatalf("修改结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestDelete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `duty`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 报错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandoverAgainOverwrites(t *testing.T) {
	// 已交接过（handover_at 非空）再次交接：写入新时间、不报错。
	db, mock := newMockDB(t)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper", "handover_at"}).AddRow(int64(7), "白班", "张三", past))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `duty`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Handover(context.Background(), 7)
	if err != nil {
		t.Fatalf("重复交接不应报错: %v", err)
	}
	if v.HandoverAt == nil || !v.HandoverAt.After(past) {
		t.Fatalf("交接时间应被刷新: %v", v.HandoverAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 异步导出 ----

func TestExportJobBadParams(t *testing.T) {
	db, _ := newMockDB(t)
	_, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{not json"}, nil)
	if err == nil || !strings.Contains(err.Error(), "任务参数无效") {
		t.Fatalf("非法参数应报错，实际 %v", err)
	}
}

func TestExportJobCountError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{}"}, func(int, string) {}); err == nil {
		t.Fatal("Count 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestExportJobNoStorage(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	reported := 0
	_, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{}"}, func(int, string) { reported++ })
	if err == nil || !strings.Contains(err.Error(), "storage unavailable") {
		t.Fatalf("无结果存储应报错，实际 %v", err)
	}
	if reported == 0 {
		t.Fatal("导出应汇报一次进度")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestExportKeyword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mk := func(method, target, body string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			c.Request.Header.Set("Content-Type", "application/json")
		}
		return c
	}
	if got := exportKeyword(mk(http.MethodGet, "/?keyword=%20abc%20", "")); got != "abc" {
		t.Fatalf("查询参数关键字=%q，期望 abc", got)
	}
	if got := exportKeyword(mk(http.MethodPost, "/", `{"keyword":"xyz"}`)); got != "xyz" {
		t.Fatalf("请求体关键字=%q，期望 xyz", got)
	}
	if got := exportKeyword(mk(http.MethodGet, "/?keyword=q", `{"keyword":"body"}`)); got != "q" {
		t.Fatalf("查询参数应优先于请求体，实际 %q", got)
	}
}

type stubStore struct {
	active int64
	stored *job.Job
}

func (s *stubStore) Insert(_ context.Context, j *job.Job) error {
	j.ID = idgen.ID(123)
	s.stored = j
	return nil
}
func (s *stubStore) CountActive(context.Context, idgen.ID) (int64, error) { return s.active, nil }
func (s *stubStore) Get(context.Context, idgen.ID) (*job.Job, error)      { return nil, job.ErrNotFound }
func (s *stubStore) List(context.Context, job.Filter) ([]*job.Job, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) Claim(context.Context, []string, string, time.Time) (*job.Job, error) {
	return nil, nil
}
func (s *stubStore) SetProgress(context.Context, idgen.ID, int, string) error { return nil }
func (s *stubStore) Finish(context.Context, idgen.ID, string, job.ResultFile, string, time.Time) (bool, error) {
	return false, nil
}
func (s *stubStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *stubStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }
func (s *stubStore) Status(context.Context, idgen.ID) (string, error)          { return "", nil }
func (s *stubStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *stubStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *stubStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

func TestCreateExportUnavailable(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(nil)
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/duties/export-async", ""); w.Code != 503 {
		t.Fatalf("导出中心未启用应 503，实际 %d %s", w.Code, w.Body.String())
	}
}

func TestCreateExportSuccess(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	st := &stubStore{}
	job.SetDefault(job.New(job.Options{Store: st, Node: "test"}))
	job.Register(jobTypeDutyExport, NewService(nil).ExportJob)
	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/duties/export-async?keyword=abc", nil)
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("期望 200，实际 %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"id":"123"`) || !strings.Contains(w.Body.String(), `"duty.export"`) {
		t.Fatalf("响应异常: %s", w.Body.String())
	}
	if st.stored == nil {
		t.Fatal("任务应已入库")
	}
}

func TestCreateExportTooMany(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(job.New(job.Options{Store: &stubStore{active: 99}, Node: "test"}))
	job.Register(jobTypeDutyExport, NewService(nil).ExportJob)
	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/duties/export-async", nil)
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 429 {
		t.Fatalf("并发超限应 429，实际 %d %s", w.Code, w.Body.String())
	}
}

// ---- HTTP 层 ----

func TestHandlerListGetBadIDAndNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery("FROM `duty`").WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}))
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "张三"))
	mock.ExpectQuery("FROM `duty`").WillReturnError(gorm.ErrRecordNotFound)
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/duties?page=1&pageSize=10", ""); w.Code != 200 {
		t.Fatalf("列表应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodGet, "/duties/abc", ""); w.Code != 400 {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodGet, "/duties/0", ""); w.Code != 400 {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodGet, "/duties/7", ""); w.Code != 200 {
		t.Fatalf("详情应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodGet, "/duties/9", ""); w.Code != 404 {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerHandover(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `duty`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "shift", "keeper"}).AddRow(int64(7), "白班", "张三"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `duty`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodPost, "/duties/7/handover", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "handoverAt") {
		t.Fatalf("交接应 200 且含 handoverAt，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateInvalidJSON(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/duties", "{bad"); w.Code != 400 {
		t.Fatalf("非法请求体应 400，实际 %d", w.Code)
	}
}

func TestHandlerCreateOK(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `duty`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	req := httptest.NewRequest(http.MethodPost, "/duties", strings.NewReader(`{"shift":"白班"}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBatchBadRequest(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodDelete, "/duties?ids=abc", ""); w.Code != 400 {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodDelete, "/duties", ""); w.Code != 400 {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
}

func TestHandlerDeleteOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `duty`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodDelete, "/duties/7", ""); w.Code != 200 {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
