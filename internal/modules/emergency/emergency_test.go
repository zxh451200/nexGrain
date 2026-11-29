// 本文件补 emergency 的单元测试：纯函数（parseTime/likeArg/jsonText/rawJSON/类型标签）、
// 完成登记（Complete）、依赖 DB 的服务逻辑（go-sqlmock，不连真实库、未挂租户插件）
// 与 HTTP 层（gin + httptest）。风格对齐现有 duty/docseal 测试。
package emergency

import (
	"context"
	"encoding/json"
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
	r.GET("/emergencies", h.List)
	r.GET("/emergencies/:id", h.Get)
	r.POST("/emergencies/export-async", h.CreateExport)
	r.POST("/emergencies/:id/complete", h.Complete)
	r.POST("/emergencies", h.Create)
	r.PUT("/emergencies/:id", h.Update)
	r.DELETE("/emergencies/:id", h.Delete)
	r.DELETE("/emergencies", h.DeleteBatch)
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

func TestModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "emergency" {
		t.Fatalf("模块名=%q，期望 emergency", got)
	}
}

// ---- 纯函数 ----

func TestParseTime(t *testing.T) {
	cases := []struct {
		name  string
		in    *string
		want  string
		isErr bool
	}{
		{"nil 返回 nil", nil, "", false},
		{"空串返回 nil", strPtr(""), "", false},
		{"仅日期", strPtr("2026-10-18"), "2026-10-18T00:00:00Z", false},
		{"空格分隔日期时间", strPtr("2026-10-18 15:04:05"), "2026-10-18T15:04:05Z", false},
		{"RFC3339 带时区", strPtr("2026-10-18T15:04:05Z"), "2026-10-18T15:04:05Z", false},
		{"非法格式报错", strPtr("2026/10/18"), "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseTime(c.in)
			if c.isErr {
				if err == nil {
					t.Fatalf("非法输入应报错，实际 got=%v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if c.want == "" {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", *got)
				}
				return
			}
			if got == nil || got.UTC().Format(time.RFC3339) != c.want {
				t.Fatalf("期望 %s，实际 %v", c.want, got)
			}
		})
	}
}

func TestLikeArg(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "%%"},
		{"abc", "%abc%"},
		{"a%b", `%a\%b%`},
		{"a_b", `%a\_b%`},
		{`a\b`, `%a\\b%`},
	}
	for _, c := range cases {
		if got := likeArg(c.in); got != c.want {
			t.Fatalf("likeArg(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestJSONTextAndRawJSON(t *testing.T) {
	for _, c := range []struct {
		in   json.RawMessage
		want string
	}{
		{nil, "[]"},
		{json.RawMessage("null"), "[]"},
		{json.RawMessage("abc"), "[]"},
		{json.RawMessage(`{"a":1}`), "[]"},
		{json.RawMessage(`[1,2]`), "[1,2]"},
	} {
		if got := jsonText(c.in); got != c.want {
			t.Fatalf("jsonText(%s)=%q，期望 %q", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"", "[]"},
		{"abc", "[]"},
		{"[1,2]", "[1,2]"},
	} {
		if got := string(rawJSON(c.in)); got != c.want {
			t.Fatalf("rawJSON(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestEmergencyTypeLabel(t *testing.T) {
	if emergencyTypeLabel("drill") != "应急演练" || emergencyTypeLabel("training") != "安全培训" {
		t.Fatal("已知类型应映射为中文标签")
	}
	if emergencyTypeLabel("other") != "other" {
		t.Fatal("未知类型应原样输出")
	}
}

func TestFormApply(t *testing.T) {
	m := &Emergency{}
	f := Form{Type: " drill ", Title: " 演练 ", PlanAt: strPtr("2026-10-18 15:04:05"), Host: " 张三 ", Participants: 12}
	if err := f.apply(m); err != nil {
		t.Fatalf("apply 不应报错: %v", err)
	}
	if m.Type != "drill" || m.Title != "演练" || m.Host != "张三" || m.Participants != 12 {
		t.Fatalf("字段应被裁剪，实际 %+v", m)
	}
	if m.PlanAt == nil || m.ActualAt != nil {
		t.Fatalf("时间字段异常: planAt=%v actualAt=%v", m.PlanAt, m.ActualAt)
	}
	if err := (Form{Type: "drill", PlanAt: strPtr("bad")}).apply(&Emergency{}); err == nil {
		t.Fatal("非法 planAt 应报错")
	}
	if err := (Form{Type: "drill", ActualAt: strPtr("bad")}).apply(&Emergency{}); err == nil {
		t.Fatal("非法 actualAt 应报错")
	}
}

// ---- 服务层（go-sqlmock） ----

func TestListWithKeywordAndFilter(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title", "host", "participants", "location"}).
			AddRow(int64(5), "drill", "消防演练", "张三", 20, "一号仓"))
	list, total, err := NewService(db).List(context.Background(),
		ListQuery{Keyword: " 消防 ", Filters: map[string]any{"type": "drill"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Title != "消防演练" {
		t.Fatalf("结果异常: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListCountError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Count 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListFindError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `emergency`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "drill", "消防演练"))
	v, err := NewService(db).Get(context.Background(), 7)
	if err != nil || v == nil || v.ID != 7 {
		t.Fatalf("Get 异常: v=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Get(context.Background(), 7); err == nil {
		t.Fatal("记录不存在应报错")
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
	mock.ExpectExec("INSERT INTO `emergency`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	ctx := tenant.With(context.Background(), 1)
	v, err := NewService(db).Save(ctx, 0, Form{Type: "drill", Title: "演练"})
	if err != nil {
		t.Fatalf("Save(新增) 报错: %v", err)
	}
	if v.ID == 0 || v.Type != "drill" {
		t.Fatalf("新增结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "old", "旧"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `emergency`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(context.Background(), 7, Form{Type: " training ", Title: "培训"})
	if err != nil {
		t.Fatalf("Save(修改) 报错: %v", err)
	}
	if v.Type != "training" || v.Title != "培训" {
		t.Fatalf("修改结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestDelete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `emergency`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 报错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestComplete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "drill", "消防演练"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `emergency`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Complete(context.Background(), 7)
	if err != nil {
		t.Fatalf("Complete 报错: %v", err)
	}
	if v.ActualAt == nil {
		t.Fatal("完成后 ActualAt 不应为 nil")
	}
	if v.Title != "消防演练" {
		t.Fatalf("未保留原字段: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCompleteAgainOverwrites(t *testing.T) {
	// 已登记过完成时间（actual_at 非空）再次完成：写入新时间、不报错。
	db, mock := newMockDB(t)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "actual_at"}).AddRow(int64(7), "drill", past))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `emergency`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Complete(context.Background(), 7)
	if err != nil {
		t.Fatalf("重复完成不应报错: %v", err)
	}
	if v.ActualAt == nil || !v.ActualAt.After(past) {
		t.Fatalf("完成时间应被刷新: %v", v.ActualAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCompleteNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Complete(context.Background(), 7); err == nil {
		t.Fatal("记录不存在应报错")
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
	mock.ExpectQuery("FROM `emergency`").WillReturnError(errors.New("boom"))
	_, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{}"}, func(int, string) {})
	if err == nil {
		t.Fatal("Count 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestExportJobNoStorage(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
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
	if w := doReq(r, http.MethodPost, "/emergencies/export-async", ""); w.Code != 503 {
		t.Fatalf("导出中心未启用应 503，实际 %d %s", w.Code, w.Body.String())
	}
}

func TestCreateExportSuccess(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	st := &stubStore{}
	job.SetDefault(job.New(job.Options{Store: st, Node: "test"}))
	job.Register(jobTypeEmergencyExport, NewService(nil).ExportJob)
	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/emergencies/export-async?keyword=abc", nil)
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("期望 200，实际 %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"id":"123"`) || !strings.Contains(w.Body.String(), `"emergency.export"`) {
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
	job.Register(jobTypeEmergencyExport, NewService(nil).ExportJob)
	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/emergencies/export-async", nil)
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
	mock.ExpectQuery("FROM `emergency`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery("FROM `emergency`").WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}))
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "drill", "消防演练"))
	mock.ExpectQuery("FROM `emergency`").WillReturnError(gorm.ErrRecordNotFound)
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/emergencies?page=1&pageSize=10", ""); w.Code != 200 {
		t.Fatalf("列表应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodGet, "/emergencies/abc", ""); w.Code != 400 {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodGet, "/emergencies/0", ""); w.Code != 400 {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodGet, "/emergencies/7", ""); w.Code != 200 {
		t.Fatalf("详情应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodGet, "/emergencies/9", ""); w.Code != 404 {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerComplete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `emergency`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title"}).AddRow(int64(7), "drill", "消防演练"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `emergency`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodPost, "/emergencies/7/complete", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "actualAt") {
		t.Fatalf("完成登记应 200 且含 actualAt，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateInvalidJSON(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/emergencies", "{bad"); w.Code != 400 {
		t.Fatalf("非法请求体应 400，实际 %d", w.Code)
	}
}

func TestHandlerCreateOK(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `emergency`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	req := httptest.NewRequest(http.MethodPost, "/emergencies", strings.NewReader(`{"type":"drill"}`))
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
	if w := doReq(r, http.MethodDelete, "/emergencies?ids=abc", ""); w.Code != 400 {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodDelete, "/emergencies", ""); w.Code != 400 {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
}

func TestHandlerDeleteOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `emergency`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodDelete, "/emergencies/7", ""); w.Code != 200 {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
