package door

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

	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 door 未覆盖的 HTTP handler 分支、service 边界与菜单种子幂等。
// 复用 door_test.go 里的 mockDB / doorRows / emptyDoorRows / doJSON。

func doorEngine(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/doors", h.List)
	e.GET("/doors/:id", h.Get)
	e.POST("/doors", h.Create)
	e.PUT("/doors/:id", h.Update)
	e.DELETE("/doors/:id", h.Delete)
	e.DELETE("/doors", h.DeleteBatch)
	e.POST("/doors/:id/status", h.SetStatus)
	return e
}

func callDoor(t *testing.T, e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func doorCtx() context.Context { return tenant.With(context.Background(), 1) }

// ---- Handler：List ----

func TestHandlerListOKAndError(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `door`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(doorRows(1, "open"))

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodGet, "/doors?keyword=%E5%BC%82%E5%8A%A8&page=1&pageSize=10", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"total":1`) {
			t.Fatalf("响应缺少 total: %s", w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("计数错误", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `door`")).WillReturnError(errors.New("boom"))

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodGet, "/doors", "")
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("HTTP=%d，期望 500 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- Handler：Get ----

func TestHandlerGetBranches(t *testing.T) {
	t.Run("非法ID", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodGet, "/doors/abc", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(emptyDoorRows())

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodGet, "/doors/999", "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(doorRows(7, "open"))

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodGet, "/doors/7", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- Handler：Create / Update ----

func TestHandlerCreateAndUpdate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}

	t.Run("新增绑定失败", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodPost, "/doors", "{")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("新增成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `door`")).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		body := `{"warehouse":"1号仓","doorNo":"D-1","eventType":"abnormal_open","status":"open"}`
		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodPost, "/doors", body)
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改非法ID", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodPut, "/doors/abc", `{"warehouse":"x"}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("修改绑定失败", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodPut, "/doors/7", "{")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("修改不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(emptyDoorRows())

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodPut, "/doors/999", `{"warehouse":"x"}`)
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(doorRows(7, "open"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `door`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodPut, "/doors/7", `{"warehouse":"2号仓","status":"acked"}`)
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"warehouse":"2号仓"`) {
			t.Fatalf("响应未包含新值: %s", w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- Handler：Delete / DeleteBatch 与 parseIDs ----

func TestHandlerDeleteAndBatch(t *testing.T) {
	expectDelete := func(mock sqlmock.Sqlmock) {
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `door`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
	}

	t.Run("删除非法ID", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodDelete, "/doors/abc", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("删除成功", func(t *testing.T) {
		db, mock := mockDB(t)
		expectDelete(mock)

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodDelete, "/doors/7", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("批量非法ID", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodDelete, "/doors?ids=1,abc", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("批量空ID", func(t *testing.T) {
		w := callDoor(t, doorEngine(NewHandler(NewService(nil))), http.MethodDelete, "/doors", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("批量成功", func(t *testing.T) {
		db, mock := mockDB(t)
		expectDelete(mock)

		w := callDoor(t, doorEngine(NewHandler(NewService(db))), http.MethodDelete, "/doors?ids=1,2", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

func TestParseIDs(t *testing.T) {
	ids, ok := parseIDs([]string{" 1 ", "", "2", "3"})
	if !ok || len(ids) != 3 {
		t.Fatalf("解析=%v ok=%v，期望 3 个", ids, ok)
	}
	if _, ok := parseIDs([]string{"1", "x"}); ok {
		t.Fatal("含非法元素应返回 false")
	}
}

// ---- Service 边界：List 筛选 / 计数与查询错误、Save 新增与失败、SetStatus 写失败 ----

func TestServiceListFiltersAndErrors(t *testing.T) {
	t.Run("关键字与筛选", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `door`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(doorRows(1, "open"))

		list, total, err := NewService(db).List(doorCtx(), ListQuery{
			Keyword: " 异动 ", Filters: map[string]any{"status": "open"}, Page: 1, PageSize: 10,
		})
		if err != nil {
			t.Fatalf("List 出错: %v", err)
		}
		if total != 1 || len(list) != 1 {
			t.Fatalf("结果 total=%d len=%d，期望 1/1", total, len(list))
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("计数失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `door`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).List(doorCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("计数失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("查询失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `door`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).List(doorCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("查询失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

func TestServiceSaveCreateAndErrors(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}

	t.Run("新增成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `door`")).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		v, err := NewService(db).Save(doorCtx(), 0, Form{Warehouse: " 1号仓 ", OccurredAt: strPtr("2026-10-18 10:00:00")})
		if err != nil {
			t.Fatalf("Save 新增出错: %v", err)
		}
		if v.ID == 0 || v.Warehouse != "1号仓" {
			t.Fatalf("新增结果不符: %+v", v)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("新增写失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `door`")).WillReturnError(errors.New("boom"))
		mock.ExpectRollback()

		if _, err := NewService(db).Save(doorCtx(), 0, Form{Warehouse: "1号仓"}); err == nil {
			t.Fatal("写入失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(emptyDoorRows())

		if _, err := NewService(db).Save(doorCtx(), 999, Form{Warehouse: "1号仓"}); err == nil {
			t.Fatal("记录不存在应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

func TestServiceSetStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(doorRows(7, "open"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `door`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).SetStatus(doorCtx(), 7, "acked"); err == nil {
		t.Fatal("写回失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 菜单种子幂等 ----

func TestCoverSeedMenus(t *testing.T) {
	t.Run("幂等已齐全", func(t *testing.T) {
		db, mock := mockDB(t)
		rows := sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "door:list").
			AddRow(int64(2), "door:edit").
			AddRow(int64(3), "door:delete")
		mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(rows)
		if err := (module{}).Seed(db); err != nil {
			t.Fatalf("Seed 失败: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("补插缺失", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery("FROM `sys_menu`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "door:list"))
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
		db, mock := mockDB(t)
		mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
		if err := (module{}).SeedOnStartup(db); err == nil {
			t.Fatal("期望报错")
		}
	})
}

func TestServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `door`")).WillReturnRows(doorRows(7, "open"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `door`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Save(doorCtx(), 7, Form{Warehouse: "x"}); err == nil {
		t.Fatal("更新写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
