package security

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 security 尚未覆盖的真实分支：HTTP handler（List/Get/Create/Update/Delete/
// DeleteBatch 的非法 id、缺参、绑定失败、404、成功）、service 新增 / 列表关键字筛选 /
// 计数错误 / 变更不存在，以及 seed 幂等（sqlmock 写法参考同包 security_test.go）。

func covInitIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func covCtx() context.Context { return tenant.With(context.Background(), 1) }

func securityRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/securities", h.List)
	e.GET("/securities/:id", h.Get)
	e.POST("/securities", h.Create)
	e.PUT("/securities/:id", h.Update)
	e.DELETE("/securities/:id", h.Delete)
	e.DELETE("/securities", h.DeleteBatch)
	return e
}

func doSecurityReq(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func assertStatus(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望报错，实际为 nil")
	}
	var e *response.Error
	if !errors.As(err, &e) || e.Status != code {
		t.Fatalf("期望状态 %d，实际 %v", code, err)
	}
}

// ---- 路由注册门禁 ----

func TestCoverSecurityRoutesRegisterNoPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module{}.Register(gin.New().Group("/api/v1"), &core.Deps{})
}

// ---- HTTP：List ----

func TestCoverSecurityHandlerList(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `security`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(securityRows(7, "normal"))
		e := securityRouter(NewHandler(NewService(db)))
		w := doSecurityReq(e, http.MethodGet, "/securities?keyword=消防&page=1&pageSize=10", "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
			t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	t.Run("计数失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `security`")).WillReturnError(errors.New("boom"))
		e := securityRouter(NewHandler(NewService(db)))
		if w := doSecurityReq(e, http.MethodGet, "/securities", ""); w.Code != http.StatusInternalServerError {
			t.Fatalf("计数失败应 500，实际 %d", w.Code)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- HTTP：Get ----

func TestCoverSecurityHandlerGet(t *testing.T) {
	e := securityRouter(NewHandler(NewService(nil)))
	for _, id := range []string{"abc", "0"} {
		if w := doSecurityReq(e, http.MethodGet, "/securities/"+id, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("id=%q 应 400，实际 %d", id, w.Code)
		}
	}

	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(emptySecurityRows())
	if w := doSecurityReq(securityRouter(NewHandler(NewService(db))), http.MethodGet, "/securities/9", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(securityRows(7, "normal"))
	w := doSecurityReq(securityRouter(NewHandler(NewService(db2))), http.MethodGet, "/securities/7", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"消防主机"`) {
		t.Fatalf("详情应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：Create ----

func TestCoverSecurityHandlerCreate(t *testing.T) {
	e := securityRouter(NewHandler(NewService(nil)))
	if w := doSecurityReq(e, http.MethodPost, "/securities", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doSecurityReq(e, http.MethodPost, "/securities", `{"kind":"smoke"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 name 应 400，实际 %d", w.Code)
	}

	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `security`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doSecurityReq(securityRouter(NewHandler(NewService(db))), http.MethodPost, "/securities",
		`{"name":" 消防主机 ","kind":"smoke","location":"A区","status":"normal"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"消防主机"`) {
		t.Fatalf("新增应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：Update ----

func TestCoverSecurityHandlerUpdate(t *testing.T) {
	e := securityRouter(NewHandler(NewService(nil)))
	if w := doSecurityReq(e, http.MethodPut, "/securities/abc", `{"name":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doSecurityReq(e, http.MethodPut, "/securities/7", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}

	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(emptySecurityRows())
	if w := doSecurityReq(securityRouter(NewHandler(NewService(db))), http.MethodPut, "/securities/9", `{"name":"x"}`); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(securityRows(7, "normal"))
	mock2.ExpectBegin()
	mock2.ExpectExec(regexp.QuoteMeta("UPDATE `security`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock2.ExpectCommit()
	w := doSecurityReq(securityRouter(NewHandler(NewService(db2))), http.MethodPut, "/securities/7", `{"name":"改名"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"改名"`) {
		t.Fatalf("修改应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：Delete ----

func TestCoverSecurityHandlerDelete(t *testing.T) {
	e := securityRouter(NewHandler(NewService(nil)))
	if w := doSecurityReq(e, http.MethodDelete, "/securities/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `security`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if w := doSecurityReq(securityRouter(NewHandler(NewService(db))), http.MethodDelete, "/securities/7", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：DeleteBatch ----

func TestCoverSecurityHandlerDeleteBatch(t *testing.T) {
	e := securityRouter(NewHandler(NewService(nil)))
	for _, q := range []string{"ids=abc", "ids=", "ids=1,abc"} {
		if w := doSecurityReq(e, http.MethodDelete, "/securities?"+q, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("%s 应 400，实际 %d", q, w.Code)
		}
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `security`")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if w := doSecurityReq(securityRouter(NewHandler(NewService(db))), http.MethodDelete, "/securities?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：List ----

func TestCoverSecurityServiceListKeywordFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `security`")).
		WithArgs("%消防%", "%消防%", "%消防%", "%消防%", "normal").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).
		WithArgs("%消防%", "%消防%", "%消防%", "%消防%", "normal", 10).
		WillReturnRows(securityRows(7, "normal"))
	list, total, err := NewService(db).List(covCtx(), ListQuery{
		Keyword: " 消防 ", Filters: map[string]any{"status": "normal"}, Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Name != "消防主机" {
		t.Fatalf("列表结果不符: total=%d %+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `security`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(covCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Save / Get / SetStatus ----

func TestCoverSecurityServiceSaveCreate(t *testing.T) {
	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `security`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(covCtx(), 0, Form{Name: " 新主机 ", Kind: "smoke", Location: "A区", Status: "normal"})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v.ID == 0 || v.Name != "新主机" || v.Kind != "smoke" {
		t.Fatalf("新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(emptySecurityRows())
	_, err := NewService(db).Save(covCtx(), 9, Form{Name: "x"})
	assertStatus(t, err, http.StatusNotFound)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(emptySecurityRows())
	_, err := NewService(db).Get(covCtx(), 99)
	assertStatus(t, err, http.StatusNotFound)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceSetStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(securityRows(7, "normal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `security`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).SetStatus(covCtx(), 7, "acked"); err == nil {
		t.Fatal("落库失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- seed 幂等 ----

func TestCoverSecuritySeedIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "security:list").
			AddRow(int64(2), "security:edit").
			AddRow(int64(3), "security:delete").
			AddRow(int64(4), "dir:security:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecuritySeedOnStartupBackfill(t *testing.T) {
	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_menu`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_menu`")).WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_menu`")).WillReturnResult(sqlmock.NewResult(3, 1))
	mock.ExpectCommit()
	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecuritySeedQueryError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).WillReturnError(errors.New("boom"))
	if err := (module{}).Seed(db); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `security`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(covCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceSaveCreateWriteError(t *testing.T) {
	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `security`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(covCtx(), 0, Form{Name: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSecurityServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `security`")).WillReturnRows(securityRows(7, "normal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `security`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(covCtx(), 7, Form{Name: "x"}); err == nil {
		t.Fatal("更新写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
