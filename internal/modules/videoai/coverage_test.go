package videoai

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

// 本文件补齐 videoai 尚未覆盖的真实分支：HTTP handler（List/Get/Create/Update/Delete/
// DeleteBatch 的非法 id、缺参、绑定失败、404、成功）、service 新增 / 列表关键字筛选 /
// 计数错误 / 变更不存在，以及 seed 幂等（sqlmock 写法参考同包 videoai_test.go）。

func covInitIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func covCtx() context.Context { return tenant.With(context.Background(), 1) }

func videoaiRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/videoais", h.List)
	e.GET("/videoais/:id", h.Get)
	e.POST("/videoais", h.Create)
	e.PUT("/videoais/:id", h.Update)
	e.DELETE("/videoais/:id", h.Delete)
	e.DELETE("/videoais", h.DeleteBatch)
	return e
}

func doVideoaiReq(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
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

func TestCoverVideoaiRoutesRegisterNoPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module{}.Register(gin.New().Group("/api/v1"), &core.Deps{})
}

// ---- HTTP：List ----

func TestCoverVideoaiHandlerList(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videoai`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
		e := videoaiRouter(NewHandler(NewService(db)))
		w := doVideoaiReq(e, http.MethodGet, "/videoais?keyword=攀爬&page=1&pageSize=10", "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
			t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	t.Run("计数失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videoai`")).WillReturnError(errors.New("boom"))
		e := videoaiRouter(NewHandler(NewService(db)))
		if w := doVideoaiReq(e, http.MethodGet, "/videoais", ""); w.Code != http.StatusInternalServerError {
			t.Fatalf("计数失败应 500，实际 %d", w.Code)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- HTTP：Get ----

func TestCoverVideoaiHandlerGet(t *testing.T) {
	e := videoaiRouter(NewHandler(NewService(nil)))
	for _, id := range []string{"abc", "0"} {
		if w := doVideoaiReq(e, http.MethodGet, "/videoais/"+id, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("id=%q 应 400，实际 %d", id, w.Code)
		}
	}

	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(emptyVideoaiRows())
	if w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db))), http.MethodGet, "/videoais/9", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
	w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db2))), http.MethodGet, "/videoais/7", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"channel":"CH-01"`) {
		t.Fatalf("详情应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：Create ----

func TestCoverVideoaiHandlerCreate(t *testing.T) {
	e := videoaiRouter(NewHandler(NewService(nil)))
	if w := doVideoaiReq(e, http.MethodPost, "/videoais", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doVideoaiReq(e, http.MethodPost, "/videoais", `{"behavior":"攀爬"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 channel 应 400，实际 %d", w.Code)
	}

	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `videoai`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db))), http.MethodPost, "/videoais",
		`{"channel":" 新通道 ","behavior":"攀爬","level":"high","occurredAt":"2026-10-18 10:00:00","status":"pending"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"channel":"新通道"`) {
		t.Fatalf("新增应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：Update ----

func TestCoverVideoaiHandlerUpdate(t *testing.T) {
	e := videoaiRouter(NewHandler(NewService(nil)))
	if w := doVideoaiReq(e, http.MethodPut, "/videoais/abc", `{"channel":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doVideoaiReq(e, http.MethodPut, "/videoais/7", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}

	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(emptyVideoaiRows())
	if w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db))), http.MethodPut, "/videoais/9", `{"channel":"x"}`); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
	mock2.ExpectBegin()
	mock2.ExpectExec(regexp.QuoteMeta("UPDATE `videoai`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock2.ExpectCommit()
	w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db2))), http.MethodPut, "/videoais/7", `{"channel":"改名"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"channel":"改名"`) {
		t.Fatalf("修改应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：Delete ----

func TestCoverVideoaiHandlerDelete(t *testing.T) {
	e := videoaiRouter(NewHandler(NewService(nil)))
	if w := doVideoaiReq(e, http.MethodDelete, "/videoais/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `videoai`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db))), http.MethodDelete, "/videoais/7", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：DeleteBatch ----

func TestCoverVideoaiHandlerDeleteBatch(t *testing.T) {
	e := videoaiRouter(NewHandler(NewService(nil)))
	for _, q := range []string{"ids=abc", "ids=", "ids=1,abc"} {
		if w := doVideoaiReq(e, http.MethodDelete, "/videoais?"+q, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("%s 应 400，实际 %d", q, w.Code)
		}
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `videoai`")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if w := doVideoaiReq(videoaiRouter(NewHandler(NewService(db))), http.MethodDelete, "/videoais?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：List ----

func TestCoverVideoaiServiceListKeywordFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videoai`")).
		WithArgs("%攀爬%", "%攀爬%", "%攀爬%", "%攀爬%", "pending").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).
		WithArgs("%攀爬%", "%攀爬%", "%攀爬%", "%攀爬%", "pending", 10).
		WillReturnRows(videoaiRows(7, "pending"))
	list, total, err := NewService(db).List(covCtx(), ListQuery{
		Keyword: " 攀爬 ", Filters: map[string]any{"status": "pending"}, Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Channel != "CH-01" {
		t.Fatalf("列表结果不符: total=%d %+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videoai`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(covCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videoai`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(covCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Save / Get / SetStatus ----

func TestCoverVideoaiServiceSaveCreate(t *testing.T) {
	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `videoai`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(covCtx(), 0, Form{
		Channel: " 新通道 ", Behavior: "攀爬", Level: "high",
		OccurredAt: strPtr("2026-10-18 10:00:00"), Status: "pending",
	})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v.ID == 0 || v.Channel != "新通道" || v.OccurredAt == nil {
		t.Fatalf("新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceSaveCreateWriteError(t *testing.T) {
	covInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `videoai`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(covCtx(), 0, Form{Channel: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(emptyVideoaiRows())
	_, err := NewService(db).Save(covCtx(), 9, Form{Channel: "x"})
	assertStatus(t, err, http.StatusNotFound)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videoai`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(covCtx(), 7, Form{Channel: "x"}); err == nil {
		t.Fatal("更新写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(emptyVideoaiRows())
	_, err := NewService(db).Get(covCtx(), 99)
	assertStatus(t, err, http.StatusNotFound)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiServiceSetStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videoai`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).SetStatus(covCtx(), 7, "confirmed"); err == nil {
		t.Fatal("落库失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- seed 幂等 ----

func TestCoverVideoaiSeedIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "videoai:list").
			AddRow(int64(2), "videoai:edit").
			AddRow(int64(3), "videoai:delete").
			AddRow(int64(4), "dir:videoai:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverVideoaiSeedOnStartupBackfill(t *testing.T) {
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

func TestCoverVideoaiSeedQueryError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).WillReturnError(errors.New("boom"))
	if err := (module{}).Seed(db); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
