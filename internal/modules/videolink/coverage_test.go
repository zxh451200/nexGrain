package videolink

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 videolink 未覆盖的 HTTP handler 分支、service 边界、信令探测的入参校验、
// 菜单种子幂等与路由注册。复用 videolink_test.go 里的 mockDB / videolinkRows / doJSON。

func vlinkEngine(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/videolinks", h.List)
	e.GET("/videolinks/:id", h.Get)
	e.POST("/videolinks", h.Create)
	e.PUT("/videolinks/:id", h.Update)
	e.DELETE("/videolinks/:id", h.Delete)
	e.DELETE("/videolinks", h.DeleteBatch)
	e.POST("/videolinks/:id/check", h.Check)
	e.POST("/videolinks/:id/probe", h.Probe)
	e.POST("/videolinks/:id/record-info", h.RecordInfo)
	return e
}

func callVlink(t *testing.T, e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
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

func vlinkCtx() context.Context { return tenant.With(context.Background(), 1) }

// ---- Handler：List ----

func TestHandlerListOKAndError(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videolink`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(1, 99, "normal"))

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodGet, "/videolinks?keyword=%E6%B5%B7%E5%BA%B7&page=1&pageSize=10", "")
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
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videolink`")).WillReturnError(errors.New("boom"))

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodGet, "/videolinks", "")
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
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodGet, "/videolinks/abc", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodGet, "/videolinks/999", "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(7, 99, "normal"))

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodGet, "/videolinks/7", "")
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
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodPost, "/videolinks", "{")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("新增成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `videolink`")).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		body := `{"platform":"海康","channelNo":"CH-1","onlineRate":99.5,"status":"normal"}`
		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodPost, "/videolinks", body)
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改非法ID", func(t *testing.T) {
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodPut, "/videolinks/abc", `{"platform":"x"}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("修改绑定失败", func(t *testing.T) {
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodPut, "/videolinks/7", "{")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("修改不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodPut, "/videolinks/999", `{"platform":"x"}`)
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(7, 90, "normal"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodPut, "/videolinks/7", `{"platform":"大华"}`)
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"platform":"大华"`) {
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
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
	}

	t.Run("删除非法ID", func(t *testing.T) {
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodDelete, "/videolinks/abc", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("删除成功", func(t *testing.T) {
		db, mock := mockDB(t)
		expectDelete(mock)

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodDelete, "/videolinks/7", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("批量非法ID", func(t *testing.T) {
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodDelete, "/videolinks?ids=1,abc", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("批量空ID", func(t *testing.T) {
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodDelete, "/videolinks", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("批量成功", func(t *testing.T) {
		db, mock := mockDB(t)
		expectDelete(mock)

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodDelete, "/videolinks?ids=1,2", "")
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

// ---- Handler：Probe ----

func TestHandlerProbeBranches(t *testing.T) {
	t.Run("非法ID", func(t *testing.T) {
		w := callVlink(t, vlinkEngine(NewHandler(NewService(nil))), http.MethodPost, "/videolinks/abc/probe", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodPost, "/videolinks/999/probe", "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("未配置仍200", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(7, 90, "normal"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		w := callVlink(t, vlinkEngine(NewHandler(NewService(db))), http.MethodPost, "/videolinks/7/probe", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"status":"failed"`) {
			t.Fatalf("未配置应写入 failed: %s", w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- 信令探测入参校验（不触网，只走配置校验分支）----

func TestProbePlatformValidation(t *testing.T) {
	ctx := context.Background()
	if _, _, err := probePlatform(ctx, &Videolink{}); err == nil {
		t.Fatal("缺少平台 IP/端口应报错")
	}
	if _, _, err := probePlatform(ctx, &Videolink{PlatformIP: "1.1.1.1", PlatformPort: 5060}); err == nil {
		t.Fatal("缺少设备编码应报错")
	}
}

func TestRecordInfoPlatformValidation(t *testing.T) {
	ctx := context.Background()
	if _, err := recordInfoPlatform(ctx, &Videolink{}, RecordInfoRequest{}); err == nil {
		t.Fatal("缺少平台 IP/端口应报错")
	}
	if _, err := recordInfoPlatform(ctx, &Videolink{PlatformIP: "1.1.1.1", PlatformPort: 5060}, RecordInfoRequest{}); err == nil {
		t.Fatal("缺少设备编码应报错")
	}
}

// ---- 纯函数边界 ----

func TestOnlineRate(t *testing.T) {
	if got := onlineRate(0, 0); got != 0 {
		t.Fatalf("空结果=%v，期望 0", got)
	}
	if got := onlineRate(95, 100); got != 95 {
		t.Fatalf("onlineRate=%v，期望 95", got)
	}
	if got := onlineRate(1, 3); got != 33.3 {
		t.Fatalf("onlineRate=%v，期望 33.3", got)
	}
}

func TestClipMessage(t *testing.T) {
	if got := clipMessage("  hi  "); got != "hi" {
		t.Fatalf("裁剪空白=%q", got)
	}
	long := strings.Repeat("a", 300)
	if got := clipMessage(long); len(got) != 255 {
		t.Fatalf("长文本截断长度=%d，期望 255", len(got))
	}
	mb := strings.Repeat("中", 200)
	got := clipMessage(mb)
	if len(got) > 255 || !utf8.ValidString(got) {
		t.Fatalf("多字节截断不合法: len=%d valid=%v", len(got), utf8.ValidString(got))
	}
}

// ---- Service 边界：List 筛选 / 计数与查询错误、Save 新增与失败 ----

func TestServiceListFiltersAndErrors(t *testing.T) {
	t.Run("关键字与筛选", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videolink`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(1, 90, "normal"))

		list, total, err := NewService(db).List(vlinkCtx(), ListQuery{
			Keyword: " 海康 ", Filters: map[string]any{"status": "normal"}, Page: 1, PageSize: 10,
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
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videolink`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).List(vlinkCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("计数失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("查询失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videolink`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).List(vlinkCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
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
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `videolink`")).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		v, err := NewService(db).Save(vlinkCtx(), 0, Form{Platform: " 海康 ", DevicePassword: "secret"})
		if err != nil {
			t.Fatalf("Save 新增出错: %v", err)
		}
		if v.ID == 0 || v.Platform != "海康" {
			t.Fatalf("新增结果不符: %+v", v)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("新增写失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `videolink`")).WillReturnError(errors.New("boom"))
		mock.ExpectRollback()

		if _, err := NewService(db).Save(vlinkCtx(), 0, Form{Platform: "海康"}); err == nil {
			t.Fatal("写入失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("修改不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

		if _, err := NewService(db).Save(vlinkCtx(), 999, Form{Platform: "海康"}); err == nil {
			t.Fatal("记录不存在应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- 菜单种子幂等 + 路由注册 ----

func TestCoverSeedMenus(t *testing.T) {
	t.Run("幂等已齐全", func(t *testing.T) {
		db, mock := mockDB(t)
		rows := sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "videolink:list").
			AddRow(int64(2), "videolink:edit").
			AddRow(int64(3), "videolink:delete")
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
			WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "videolink:list"))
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

func TestRouteRegisterNoPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	// 同 method+path 重复注册 gin 会 panic，这里提前到测试期暴露。
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// ---- 补齐剩余可覆盖分支：badReq、审计中间件空 store、Check 写失败 ----

func TestBadReq(t *testing.T) {
	err := badReq("x")
	if err == nil {
		t.Fatal("badReq 不应返回 nil")
	}
}

func TestProbeAndRecordInfoAuditNilStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/p", probeAudit(), func(c *gin.Context) { c.String(http.StatusOK, "p") })
	e.POST("/r", recordInfoAudit(), func(c *gin.Context) { c.String(http.StatusOK, "r") })
	for _, p := range []string{"/p", "/r"} {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, p, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s HTTP=%d，期望 200", p, w.Code)
		}
	}
}

func TestServiceCheckSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(7, 90, "normal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Check(vlinkCtx(), 7); err == nil {
		t.Fatal("写回失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestClipMessageCutMidChar(t *testing.T) {
	raw := strings.Repeat("a", 254) + strings.Repeat("中", 10)
	got := clipMessage(raw)
	if !utf8.ValidString(got) || len(got) > 255 {
		t.Fatalf("多字节中段截断不合法: len=%d valid=%v", len(got), utf8.ValidString(got))
	}
	if len(got) != 254 {
		t.Fatalf("应回退到完整字符边界 254，实际 %d", len(got))
	}
}

func TestServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(7, 90, "normal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Save(vlinkCtx(), 7, Form{Platform: "x"}); err == nil {
		t.Fatal("更新写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
