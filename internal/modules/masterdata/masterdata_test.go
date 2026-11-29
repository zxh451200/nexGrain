// 本文件补 masterdata 的单元测试：纯函数（parseTime/likeArg/jsonText/rawJSON/标签）、
// 变更状态机（nextStatus）、依赖 DB 的服务逻辑（go-sqlmock，不连真实库、未挂租户插件）
// 与 HTTP 层（gin + httptest）。风格对齐现有 duty/docseal 测试。
package masterdata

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

// newTestRouter 只挂业务 handler（不带权限 / 审计中间件），把 handler 逻辑单独跑起来。
// 注册顺序与 module.Register 一致：静态路径写在 /:id 之前。
func newTestRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/masterdatas", h.List)
	r.GET("/masterdatas/:id", h.Get)
	r.POST("/masterdatas/export-async", h.CreateExport)
	r.POST("/masterdatas/:id/approve", h.Approve)
	r.POST("/masterdatas/:id/reject", h.Reject)
	r.POST("/masterdatas/:id/apply", h.Apply)
	r.POST("/masterdatas", h.Create)
	r.PUT("/masterdatas/:id", h.Update)
	r.DELETE("/masterdatas/:id", h.Delete)
	r.DELETE("/masterdatas", h.DeleteBatch)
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
	if got := (module{}).Name(); got != "masterdata" {
		t.Fatalf("模块名=%q，期望 masterdata", got)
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
		{"纯空白返回 nil", strPtr("   "), "", false},
		{"仅日期", strPtr("2026-10-18"), "2026-10-18T00:00:00Z", false},
		{"空格分隔日期时间", strPtr("2026-10-18 15:04:05"), "2026-10-18T15:04:05Z", false},
		{"T 分隔到分钟", strPtr("2026-10-18T15:04"), "2026-10-18T15:04:00Z", false},
		{"RFC3339 带时区", strPtr("2026-10-18T15:04:05Z"), "2026-10-18T15:04:05Z", false},
		{"非法格式报错", strPtr("2026/10/18"), "", true},
		{"乱码报错", strPtr("not-a-time"), "", true},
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
			if got == nil {
				t.Fatalf("期望 %s，实际 nil", c.want)
			}
			if w := got.UTC().Format(time.RFC3339); w != c.want {
				t.Fatalf("解析=%s，期望 %s", w, c.want)
			}
		})
	}
}

func TestLikeArg(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", "%%"},
		{"abc", "%abc%"},
		{"a%b", `%a\%b%`},
		{"a_b", `%a\_b%`},
		{`a\b`, `%a\\b%`},
		{`100%\x_y`, `%100\%\\x\_y%`},
	}
	for _, c := range cases {
		if got := likeArg(c.in); got != c.want {
			t.Fatalf("likeArg(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestJSONTextAndRawJSON(t *testing.T) {
	textCases := []struct {
		in   json.RawMessage
		want string
	}{
		{nil, "[]"},
		{json.RawMessage(""), "[]"},
		{json.RawMessage("null"), "[]"},
		{json.RawMessage("abc"), "[]"},
		{json.RawMessage(`{"a":1}`), "[]"},
		{json.RawMessage(`[1,2]`), "[1,2]"},
		{json.RawMessage("  [1]  "), "[1]"},
	}
	for _, c := range textCases {
		if got := jsonText(c.in); got != c.want {
			t.Fatalf("jsonText(%s)=%q，期望 %q", c.in, got, c.want)
		}
	}
	rawCases := []struct{ in, want string }{
		{"", "[]"},
		{"   ", "[]"},
		{"abc", "[]"},
		{"[1,2]", "[1,2]"},
		{`{"a":1}`, `{"a":1}`},
	}
	for _, c := range rawCases {
		if got := string(rawJSON(c.in)); got != c.want {
			t.Fatalf("rawJSON(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestKindStatusLabels(t *testing.T) {
	if masterdataKindLabel("warehouse") != "仓房" || masterdataKindLabel("grain_type") != "品种" {
		t.Fatal("已知类别应映射为中文标签")
	}
	if masterdataKindLabel("unknown") != "unknown" {
		t.Fatal("未知类别应原样输出")
	}
	if masterdataStatusLabel("draft") != "草稿" || masterdataStatusLabel("applied") != "已生效" {
		t.Fatal("已知状态应映射为中文标签")
	}
	if masterdataStatusLabel("unknown") != "unknown" {
		t.Fatal("未知状态应原样输出")
	}
}

func TestNextStatus(t *testing.T) {
	cases := []struct {
		name, cur, action, want string
		wantErr                 bool
	}{
		{"空状态视为草稿-approve", "", "approve", "approved", false},
		{"草稿-approve", "draft", "approve", "approved", false},
		{"已审批-approve 非法", "approved", "approve", "", true},
		{"草稿-reject", "draft", "reject", "rejected", false},
		{"已驳回-reject 非法", "rejected", "reject", "", true},
		{"已审批-apply", "approved", "apply", "applied", false},
		{"草稿-apply 非法", "draft", "apply", "", true},
		{"已生效-apply 非法", "applied", "apply", "", true},
		{"未知动作非法", "draft", "bogus", "", true},
		{"空动作非法", "draft", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := nextStatus(c.cur, c.action)
			if c.wantErr {
				if err == nil {
					t.Fatalf("应报错，实际 status=%q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if got != c.want {
				t.Fatalf("状态=%q，期望 %q", got, c.want)
			}
		})
	}
}

func TestFormApply(t *testing.T) {
	m := &Masterdata{}
	if err := (Form{Kind: " warehouse ", Code: " c1 ", Name: " 一号仓 ", Status: " draft "}).apply(m); err != nil {
		t.Fatalf("apply 不应报错: %v", err)
	}
	if m.Kind != "warehouse" || m.Code != "c1" || m.Name != "一号仓" || m.Status != "draft" {
		t.Fatalf("字段应被裁剪，实际 %+v", m)
	}
	if m.EffectiveAt != nil {
		t.Fatal("未给 effectiveAt 时应为 nil")
	}
	if err := (Form{Kind: "k", EffectiveAt: strPtr("bad-time")}).apply(&Masterdata{}); err == nil {
		t.Fatal("非法 effectiveAt 应报错")
	}
	ok := "2026-10-18 15:04:05"
	if err := (Form{Kind: "k", EffectiveAt: &ok}).apply(&Masterdata{}); err != nil {
		t.Fatalf("合法 effectiveAt 不应报错: %v", err)
	}
}

// ---- 服务层（go-sqlmock） ----

func TestListWithKeywordAndFilter(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "code", "name", "status", "operator"}).
			AddRow(int64(5), "warehouse", "c1", "一号仓", "draft", "张三"))

	list, total, err := NewService(db).List(context.Background(),
		ListQuery{Keyword: " 仓 ", Filters: map[string]any{"status": "draft"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("total=%d len=%d，期望 1/1", total, len(list))
	}
	if list[0].ID != 5 || list[0].Name != "一号仓" {
		t.Fatalf("行数据异常: %+v", list[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListCountError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Count 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListFindError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "warehouse", "draft"))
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
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(gorm.ErrRecordNotFound)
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
	mock.ExpectExec("INSERT INTO `masterdata`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	ctx := tenant.With(context.Background(), 1)
	v, err := NewService(db).Save(ctx, 0, Form{Kind: "warehouse", Code: "c1"})
	if err != nil {
		t.Fatalf("Save(新增) 报错: %v", err)
	}
	if v.ID == 0 || v.Kind != "warehouse" {
		t.Fatalf("新增结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "old", "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(context.Background(), 7, Form{Kind: " warehouse ", Code: "c9"})
	if err != nil {
		t.Fatalf("Save(修改) 报错: %v", err)
	}
	if v.Kind != "warehouse" || v.Code != "c9" {
		t.Fatalf("修改结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveInvalidEffectiveAt(t *testing.T) {
	db, _ := newMockDB(t)
	if _, err := NewService(db).Save(context.Background(), 0, Form{Kind: "k", EffectiveAt: strPtr("bad")}); err == nil {
		t.Fatal("非法 effectiveAt 应报错且不落库")
	}
}

func TestDelete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `masterdata`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 报错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestAdvanceTransitions(t *testing.T) {
	cases := []struct {
		name, start, action, want string
	}{
		{"approve", "draft", "approve", "approved"},
		{"approve-空状态默认草稿", "", "approve", "approved"},
		{"reject", "draft", "reject", "rejected"},
		{"apply", "approved", "apply", "applied"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			mock.ExpectQuery("FROM `masterdata`").
				WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), c.start))
			mock.ExpectBegin()
			mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			svc := NewService(db)
			var v *View
			var err error
			switch c.action {
			case "approve":
				v, err = svc.Approve(context.Background(), 7)
			case "reject":
				v, err = svc.Reject(context.Background(), 7)
			case "apply":
				v, err = svc.Apply(context.Background(), 7)
			}
			if err != nil {
				t.Fatalf("%s 应成功: %v", c.action, err)
			}
			if v.Status != c.want {
				t.Fatalf("状态=%s，期望 %s", v.Status, c.want)
			}
			if c.action == "apply" && v.EffectiveAt == nil {
				t.Fatal("apply 应写入生效时间")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestAdvanceInvalidTransition(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), "applied"))
	_, err := NewService(db).Approve(context.Background(), 7)
	if err == nil || !strings.Contains(err.Error(), "非法的变更动作") {
		t.Fatalf("非法状态应报错，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestAdvanceNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Apply(context.Background(), 7); err == nil {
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
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(errors.New("boom"))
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
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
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
	if got := exportKeyword(mk(http.MethodPost, "/", "")); got != "" {
		t.Fatalf("空请求体应返回空，实际 %q", got)
	}
	if got := exportKeyword(mk(http.MethodGet, "/?keyword=q", `{"keyword":"body"}`)); got != "q" {
		t.Fatalf("查询参数应优先于请求体，实际 %q", got)
	}
}

// stubStore 是 job.Store 的最小替身：只让 Submit 的并发上限检查与入库生效。
type stubStore struct {
	active    int64
	stored    *job.Job
	insertErr error
}

func (s *stubStore) Insert(_ context.Context, j *job.Job) error {
	if s.insertErr != nil {
		return s.insertErr
	}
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
	if w := doReq(r, http.MethodPost, "/masterdatas/export-async", ""); w.Code != 503 {
		t.Fatalf("导出中心未启用应 503，实际 %d %s", w.Code, w.Body.String())
	}
}

func TestCreateExportSuccess(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	st := &stubStore{}
	job.SetDefault(job.New(job.Options{Store: st, Node: "test"}))
	job.Register(jobTypeMasterdataExport, NewService(nil).ExportJob)

	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/masterdatas/export-async?keyword=abc", nil)
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("期望 200，实际 %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"id":"123"`) || !strings.Contains(w.Body.String(), `"masterdata.export"`) {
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
	job.Register(jobTypeMasterdataExport, NewService(nil).ExportJob)

	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/masterdatas/export-async", nil)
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
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}))
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "warehouse", "draft"))
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(gorm.ErrRecordNotFound)
	r := newTestRouter(NewHandler(NewService(db)))

	if w := doReq(r, http.MethodGet, "/masterdatas?page=1&pageSize=10", ""); w.Code != 200 {
		t.Fatalf("列表应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodGet, "/masterdatas/abc", ""); w.Code != 400 {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodGet, "/masterdatas/0", ""); w.Code != 400 {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodGet, "/masterdatas/7", ""); w.Code != 200 {
		t.Fatalf("详情应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodGet, "/masterdatas/9", ""); w.Code != 404 {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerApprove(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodPost, "/masterdatas/7/approve", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "approved") {
		t.Fatalf("审批应 200 且状态为 approved，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateInvalidJSON(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/masterdatas", "{bad"); w.Code != 400 {
		t.Fatalf("非法请求体应 400，实际 %d", w.Code)
	}
}

func TestHandlerCreateOK(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `masterdata`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	req := httptest.NewRequest(http.MethodPost, "/masterdatas", strings.NewReader(`{"kind":"warehouse"}`))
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
	if w := doReq(r, http.MethodDelete, "/masterdatas?ids=abc", ""); w.Code != 400 {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodDelete, "/masterdatas", ""); w.Code != 400 {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
}

func TestHandlerDeleteOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodDelete, "/masterdatas/7", ""); w.Code != 200 {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
