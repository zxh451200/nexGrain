package stockio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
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

func newTestRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/stockios", h.List)
	r.GET("/stockios/spec", h.Spec)
	r.GET("/stockios/:id", h.Get)
	r.POST("/stockios/:id/confirm", h.Confirm)
	r.POST("/stockios/:id/cancel", h.Cancel)
	r.POST("/stockios", h.Create)
	r.PUT("/stockios/:id", h.Update)
	r.DELETE("/stockios/:id", h.Delete)
	r.DELETE("/stockios", h.DeleteBatch)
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
	if got := (module{}).Name(); got != "stockio" {
		t.Fatalf("模块名=%q，期望 stockio", got)
	}
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径与 :id 通配冲突会在注册时 panic，提前到测试期暴露。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

func TestNormalizeStatusAndValidateKind(t *testing.T) {
	if s, err := normalizeStatus(""); err != nil || s != StatusDraft {
		t.Fatalf("空 status 应默认 draft: %q %v", s, err)
	}
	if s, err := normalizeStatus(StatusDone); err != nil || s != StatusDone {
		t.Fatalf("合法 status 应通过: %q %v", s, err)
	}
	if _, err := normalizeStatus("bogus"); err == nil {
		t.Fatal("非法 status 应报错")
	}
	for _, k := range []string{KindIn, KindOut, KindRotate, KindTransfer} {
		if err := validateKind(k); err != nil {
			t.Fatalf("合法 kind %q 应通过: %v", k, err)
		}
	}
	if err := validateKind(""); err == nil {
		t.Fatal("空 kind 应报错")
	}
	if err := validateKind("bogus"); err == nil {
		t.Fatal("非法 kind 应报错")
	}
}

func TestFormApplyValidatesAndDefaults(t *testing.T) {
	if err := (Form{Warehouse: "1号仓", Kind: "bogus"}).apply(&Stockio{}); err == nil {
		t.Fatal("非法 kind 应报错")
	}
	if err := (Form{Warehouse: "1号仓", Kind: KindIn, Status: "bogus"}).apply(&Stockio{}); err == nil {
		t.Fatal("非法 status 应报错")
	}
	fresh := &Stockio{}
	if err := (Form{Warehouse: "1号仓", Kind: KindIn}).apply(fresh); err != nil {
		t.Fatalf("合法表单不应报错: %v", err)
	}
	if fresh.Status != StatusDraft {
		t.Fatalf("新增空 status 应默认 draft，实际 %q", fresh.Status)
	}
	existing := &Stockio{Status: StatusDone}
	if err := (Form{Warehouse: "1号仓", Kind: KindOut}).apply(existing); err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if existing.Status != StatusDone {
		t.Fatalf("空 status 不应覆盖既有状态，实际 %q", existing.Status)
	}
}

func TestSpecEndpoint(t *testing.T) {
	w := doReq(newTestRouter(NewHandler(NewService(nil))), http.MethodGet, "/stockios/spec", "")
	if w.Code != http.StatusOK {
		t.Fatalf("spec 应 200，实际 %d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{"rotate", "transfer", "draft", "confirm", "canceled"} {
		if !strings.Contains(body, want) {
			t.Fatalf("spec 缺少 %q：%s", want, body)
		}
	}
}

func TestTransitionConfirmOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `stockio`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "in", "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `stockio`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).transition(context.Background(), 7, StatusDraft, StatusDone)
	if err != nil {
		t.Fatalf("confirm 报错: %v", err)
	}
	if v.Status != StatusDone || v.OccurredAt == nil {
		t.Fatalf("confirm 结果异常: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTransitionRejectsNonDraft(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `stockio`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "in", "done"))
	if _, err := NewService(db).transition(context.Background(), 7, StatusDraft, StatusCanceled); err == nil {
		t.Fatal("非草稿不可迁移，应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTransitionNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `stockio`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).transition(context.Background(), 7, StatusDraft, StatusDone); err == nil {
		t.Fatal("记录不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerConfirmCancelBadID(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/stockios/abc/confirm", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doReq(r, http.MethodPost, "/stockios/0/cancel", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
}

func TestHandlerConfirmOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `stockio`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "out", "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `stockio`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doReq(newTestRouter(NewHandler(NewService(db))), http.MethodPost, "/stockios/7/confirm", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "done") {
		t.Fatalf("confirm 应 200 且含 done，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCancelRejectsTerminal(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `stockio`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "in", "canceled"))
	if w := doReq(newTestRouter(NewHandler(NewService(db))), http.MethodPost, "/stockios/7/cancel", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("终态作废应 400，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateDefaultsDraft(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `stockio`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	req := httptest.NewRequest(http.MethodPost, "/stockios", strings.NewReader(`{"warehouse":"1号仓","kind":"in","qty":100,"unit":"吨"}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	newTestRouter(NewHandler(NewService(db))).ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"status":"draft"`) {
		t.Fatalf("新增应默认 draft：%s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateInvalidJSON(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodPost, "/stockios", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法请求体应 400，实际 %d", w.Code)
	}
}
