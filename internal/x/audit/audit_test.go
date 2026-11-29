package audit

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	logmod "nextgrain--git/modules/log"
)

// TestWrapPassesThroughWhenLogInactive 内置 log 模块未启用时 logmod.Default() 为 nil，
// Wrap 应原样放行（不阻断请求，也不依赖审计服务）。
func TestWrapPassesThroughWhenLogInactive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	ran := false
	e.POST("/x", Wrap("regreport", "create"), func(c *gin.Context) {
		ran = true
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":1}`))
	req.Header.Set("Content-Type", "application/json")
	e.ServeHTTP(w, req)

	if !ran {
		t.Fatal("放行时后续 handler 必须被调用")
	}
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("响应被改写: code=%d body=%q", w.Code, w.Body.String())
	}
}

// TestWrapReturnsMiddleware Wrap 返回可挂载的中间件；参数不同也互不影响。
func TestWrapReturnsMiddleware(t *testing.T) {
	if Wrap("m", "create") == nil {
		t.Fatal("Wrap 不应返回 nil")
	}
	if Wrap("m", "delete") == nil {
		t.Fatal("Wrap 不应返回 nil")
	}
}

// TestWrapPreservesHandlerAbort 放行路径不应吞掉后续 handler 主动写入的状态。
func TestWrapPreservesHandlerAbort(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/y", Wrap("m", "list"), func(c *gin.Context) {
		c.AbortWithStatus(http.StatusForbidden)
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/y", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("code=%d, 期望 403", w.Code)
	}
}

// fakeStore 是注入用的假审计 store：记录被调用的 module/typ，返回的中间件放行并打标记。
type fakeStore struct {
	module string
	typ    string
	calls  int
	nexted bool
}

func (f *fakeStore) Middleware(module, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		f.module, f.typ = module, typ
		f.calls++
		c.Next()
		f.nexted = true
	}
}

// swapStore 注入 storeFor 并在用例结束后还原，避免污染其它用例。
func swapStore(t *testing.T, s auditStore) {
	t.Helper()
	old := storeFor
	storeFor = func() auditStore { return s }
	t.Cleanup(func() { storeFor = old })
}

// swapMiddlewareFor 注入 middlewareFor 并在用例结束后还原。
func swapMiddlewareFor(t *testing.T, fn func(module, typ string) gin.HandlerFunc) {
	t.Helper()
	old := middlewareFor
	middlewareFor = fn
	t.Cleanup(func() { middlewareFor = old })
}

// TestWrapNilStoreCallsNext 显式注入 nil store：应走放行分支（不依赖内置模块是否注册）。
func TestWrapNilStoreCallsNext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	swapStore(t, nil)
	e := gin.New()
	ran := false
	e.POST("/x", Wrap("regreport", "create"), func(c *gin.Context) {
		ran = true
		c.String(http.StatusOK, "ok")
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{}`)))
	if !ran {
		t.Fatal("store 为 nil 时必须放行到后续 handler")
	}
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("放行时响应被改写: code=%d body=%q", w.Code, w.Body.String())
	}
}

// TestWrapNonNilStoreDispatchesMiddleware 注入 fake store 覆盖「store 非 nil、真正调用 s.Middleware」分支：
// 断言 module/typ 被原样透传，且中间件执行了 c.Next()（后续 handler 被调用）。
func TestWrapNonNilStoreDispatchesMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeStore{}
	swapStore(t, fake)
	e := gin.New()
	ran := false
	e.POST("/alarms/:id/status", Wrap("报警管理", "acked"), func(c *gin.Context) {
		ran = true
		c.String(http.StatusOK, "done")
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/alarms/1/status", strings.NewReader(`{"status":"acked"}`)))

	if fake.calls != 1 {
		t.Fatalf("非 nil store 的 Middleware 应被调用 1 次，实际 %d", fake.calls)
	}
	if fake.module != "报警管理" || fake.typ != "acked" {
		t.Fatalf("module/typ 透传错误: got (%q,%q)", fake.module, fake.typ)
	}
	if !fake.nexted {
		t.Fatal("中间件内部必须执行 c.Next()")
	}
	if !ran {
		t.Fatal("c.Next() 后应执行后续 handler")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200", w.Code)
	}
}

// TestWrapRealServiceStorePassThrough 注入真实 *log.Service（未注册内置模块、无 DB、无登录态）覆盖真实调用路径：
// s.Middleware(module,typ)(c) 会被真正执行并放行；无登录态时不应写库（不 panic/不阻塞）。
func TestWrapRealServiceStorePassThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	swapStore(t, logmod.NewService(nil, "UTC", nil))
	e := gin.New()
	ran := false
	e.POST("/x", Wrap("regreport", "create"), func(c *gin.Context) {
		ran = true
		c.String(http.StatusOK, "ok")
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":1}`)))
	if !ran {
		t.Fatal("真实 store 非 nil 时应放行到后续 handler")
	}
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("响应被改写: code=%d body=%q", w.Code, w.Body.String())
	}
}

// TestWrapMiddlewareForSeamIsUsed Wrap 必须经可注入的 middlewareFor 取中间件：注入后应能观测到 module/typ 透传。
func TestWrapMiddlewareForSeamIsUsed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var gotModule, gotTyp string
	swapMiddlewareFor(t, func(module, typ string) gin.HandlerFunc {
		gotModule, gotTyp = module, typ
		return func(c *gin.Context) { c.Next() }
	})
	_ = Wrap("粮情检测", "collect")
	if gotModule != "粮情检测" || gotTyp != "collect" {
		t.Fatalf("Wrap 未把 module/typ 透传给 middlewareFor: (%q,%q)", gotModule, gotTyp)
	}
}

// TestWrapMountsOnGinRouterAndRuns Wrap 返回的中间件可直接挂在 gin 路由上跑通（多 method）。
func TestWrapMountsOnGinRouterAndRuns(t *testing.T) {
	gin.SetMode(gin.TestMode)
	swapStore(t, nil)
	e := gin.New()
	e.POST("/a", Wrap("m", "create"), func(c *gin.Context) { c.String(http.StatusOK, "post") })
	e.GET("/b", Wrap("m", "list"), func(c *gin.Context) { c.String(http.StatusOK, "get") })
	w1 := httptest.NewRecorder()
	e.ServeHTTP(w1, httptest.NewRequest(http.MethodPost, "/a", nil))
	w2 := httptest.NewRecorder()
	e.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/b", nil))
	if w1.Body.String() != "post" || w2.Body.String() != "get" {
		t.Fatalf("挂载后未跑通: post=%q get=%q", w1.Body.String(), w2.Body.String())
	}
}
