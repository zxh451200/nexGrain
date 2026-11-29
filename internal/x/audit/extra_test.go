package audit

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	_ "unsafe"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	logmod "nextgrain--git/modules/log"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 audit 尚缺的分支：storeFor 在「内置 log 模块已注册」（logmod.Default() 非 nil）时
// 返回真实 store；并用真实 *log.Service + sqlmock 端到端验证 Wrap 对写 / 只读请求的审计落库。
//
// 生产代码里 defaultSvc 是 modules/log 的包级未导出变量，只在 log 模块注册时写入；测试里没有公开
// 注入点，故用 //go:linkname 指向该变量来模拟「模块已注册」的状态（仅测试文件，不改任何框架代码）。

//go:linkname logDefaultSvc nextgrain--git/modules/log.defaultSvc
var logDefaultSvc atomic.Pointer[logmod.Service]

// 内置 log 模块注册后 storeFor 应返回真实 store；Wrap 走真实 Middleware 放行（无登录态不写库）。
func TestStoreForReturnsRegisteredService(t *testing.T) {
	prev := logDefaultSvc.Load()
	t.Cleanup(func() { logDefaultSvc.Store(prev) })
	logDefaultSvc.Store(logmod.NewService(nil, "UTC", zap.NewNop()))

	if storeFor() == nil {
		t.Fatal("log 模块已注册时 storeFor 应返回非 nil")
	}

	gin.SetMode(gin.TestMode)
	e := gin.New()
	ran := false
	e.POST("/x", Wrap("计量标定", "create"), func(c *gin.Context) {
		ran = true
		c.String(http.StatusOK, "ok")
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	e.ServeHTTP(w, req)
	if !ran || w.Code != http.StatusOK {
		t.Fatalf("真实 store 下应放行: ran=%v code=%d", ran, w.Code)
	}
}

// 内置模块未注册时 storeFor 返回 nil（放行分支）。
func TestStoreForNilWhenModuleInactive(t *testing.T) {
	prev := logDefaultSvc.Load()
	t.Cleanup(func() { logDefaultSvc.Store(prev) })
	logDefaultSvc.Store(nil)
	if storeFor() != nil {
		t.Fatal("log 模块未注册时 storeFor 应为 nil")
	}
}

// openOperDB 起一个 gorm + sqlmock 的库，用于观察审计中间件的落库。
func openOperDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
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

// waitExpectations 等待异步落库完成（中间件在请求结束后另起 goroutine 写库）。
func waitExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := mock.ExpectationsWereMet(); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// expectOperInsert 期待一次「写操作日志」的事务（gorm 默认把 Create 包在事务里）。
func expectOperInsert(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `sys_oper_log`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
}

func operRouter(claims *auth.Claims) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/alarms/:id/status", func(c *gin.Context) {
		if claims != nil {
			auth.SetClaims(c, claims)
		}
		c.Next()
	}, Wrap("报警管理", "acked"), func(c *gin.Context) {
		if c.Query("fail") == "1" {
			c.String(http.StatusInternalServerError, "boom")
			return
		}
		c.String(http.StatusOK, "done")
	})
	return e
}

// 写操作 + 登录态：审计中间件采集操作者/路径/状态码/耗时并异步落库（真实 *log.Service + sqlmock）。
func TestWrapRealServiceWritesOperLog(t *testing.T) {
	db, mock := openOperDB(t)
	expectOperInsert(mock)
	swapStore(t, logmod.NewService(db, "UTC", zap.NewNop()))

	w := httptest.NewRecorder()
	operRouter(&auth.Claims{UserID: 9, TenantID: 3, Username: "tester"}).
		ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/alarms/1/status?from=ui", strings.NewReader(`{"status":"acked"}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200", w.Code)
	}
	waitExpectations(t, mock)
}

// 写操作失败（状态码 >= 400）：仍落库（记录为失败 + 采集 gin 错误栈）。
func TestWrapRealServiceRecordsFailure(t *testing.T) {
	db, mock := openOperDB(t)
	expectOperInsert(mock)
	swapStore(t, logmod.NewService(db, "UTC", zap.NewNop()))

	w := httptest.NewRecorder()
	operRouter(&auth.Claims{UserID: 9, TenantID: 3, Username: "tester"}).
		ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/alarms/1/status?fail=1", strings.NewReader(`{"status":"x"}`)))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500", w.Code)
	}
	waitExpectations(t, mock)
}

// 只读请求的差异：GET 不读请求体（参数走 query），但仍被审计并放行；落库失败只记日志、不阻断响应。
func TestWrapReadRequestAuditedAndInsertFailureIgnored(t *testing.T) {
	db, mock := openOperDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `sys_oper_log`").WillReturnError(errors.New("db down"))
	mock.ExpectRollback()
	swapStore(t, logmod.NewService(db, "UTC", zap.NewNop()))

	gin.SetMode(gin.TestMode)
	e := gin.New()
	ran := false
	e.GET("/alarms", func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: 9, TenantID: 3, Username: "tester"})
		c.Next()
	}, Wrap("报警管理", "list"), func(c *gin.Context) {
		ran = true
		c.String(http.StatusOK, "list")
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/alarms?keyword=x", nil))
	if !ran || w.Code != http.StatusOK {
		t.Fatalf("GET 应放行: ran=%v code=%d", ran, w.Code)
	}
	waitExpectations(t, mock)
}
