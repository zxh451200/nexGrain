package regreport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/job"
	"nextgrain--git/core/tenant"
)

// 本文件为「再提升覆盖率」补充的纯测试：只覆盖既有实现的分支，不改任何生产代码。
// 复用同包既有测试的 mockDB / tctx / regreportRow / expectGet / expectSealLookup / valid1207 等。

func covGin() *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	})
	return e
}

func covDo(e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// --- Handler HTTP 覆盖 ---

// TestCovHandlerListSuccess 覆盖 List 成功路径（分页 + 关键字 + 筛选）。
func TestCovHandlerListSuccess(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `regreport`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).
		WillReturnRows(regreportRow(testID, "pending", nil))
	e := covGin()
	e.GET("/api/v1/regreports", NewHandler(NewService(db)).List)
	w := covDo(e, http.MethodGet, "/api/v1/regreports?keyword=mon&page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":0`) {
		t.Fatalf("List 应 200 且 code=0: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovHandlerListError 覆盖 List 的计数出错分支（普通错误 -> 500）。
func TestCovHandlerListError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `regreport`")).WillReturnError(errors.New("boom"))
	e := covGin()
	e.GET("/api/v1/regreports", NewHandler(NewService(db)).List)
	w := covDo(e, http.MethodGet, "/api/v1/regreports", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("计数出错应 500: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovHandlerGetBranches 覆盖 Get：命中 / 不存在(404) / 非法 id(400)。
func TestCovHandlerGetBranches(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	e := covGin()
	e.GET("/api/v1/regreports/:id", NewHandler(NewService(db)).Get)
	if w := covDo(e, http.MethodGet, "/api/v1/regreports/"+testID.String(), ""); w.Code != http.StatusOK {
		t.Fatalf("命中应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	expectGet(mock2, regreportRows())
	e2 := covGin()
	e2.GET("/api/v1/regreports/:id", NewHandler(NewService(db2)).Get)
	if w := covDo(e2, http.MethodGet, "/api/v1/regreports/"+testID.String(), ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404: %d %s", w.Code, w.Body.String())
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	e3 := covGin()
	e3.GET("/api/v1/regreports/:id", NewHandler(NewService(nil)).Get)
	if w := covDo(e3, http.MethodGet, "/api/v1/regreports/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerCreate 覆盖 Create：成功新增 + 请求体非法(400)。
func TestCovHandlerCreate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	e := covGin()
	e.POST("/api/v1/regreports", NewHandler(NewService(db)).Create)
	w := covDo(e, http.MethodPost, "/api/v1/regreports", `{"reportType":"monthly","period":"2026-09","status":"pending"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("Create 应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	e2 := covGin()
	e2.POST("/api/v1/regreports", NewHandler(NewService(nil)).Create)
	if w := covDo(e2, http.MethodPost, "/api/v1/regreports", `{"period":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺必填字段应 400: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerUpdate 覆盖 Update：成功修改 + 非法 id(400)。
func TestCovHandlerUpdate(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	e := covGin()
	e.PUT("/api/v1/regreports/:id", NewHandler(NewService(db)).Update)
	w := covDo(e, http.MethodPut, "/api/v1/regreports/"+testID.String(), `{"reportType":"weekly","status":"sent"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("Update 应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	e2 := covGin()
	e2.PUT("/api/v1/regreports/:id", NewHandler(NewService(nil)).Update)
	if w := covDo(e2, http.MethodPut, "/api/v1/regreports/abc", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerDelete 覆盖 Delete：成功删除 + 非法 id(400)。
func TestCovHandlerDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `regreport` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 1))
	e := covGin()
	e.DELETE("/api/v1/regreports/:id", NewHandler(NewService(db)).Delete)
	if w := covDo(e, http.MethodDelete, "/api/v1/regreports/"+testID.String(), ""); w.Code != http.StatusOK {
		t.Fatalf("Delete 应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	e2 := covGin()
	e2.DELETE("/api/v1/regreports/:id", NewHandler(NewService(nil)).Delete)
	if w := covDo(e2, http.MethodDelete, "/api/v1/regreports/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerDeleteBatch 覆盖 DeleteBatch：成功批量 + ids 为空(400) + ids 非法(400)。
func TestCovHandlerDeleteBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `regreport` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	e := covGin()
	e.DELETE("/api/v1/regreports", NewHandler(NewService(db)).DeleteBatch)
	if w := covDo(e, http.MethodDelete, "/api/v1/regreports?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	e2 := covGin()
	e2.DELETE("/api/v1/regreports", NewHandler(NewService(nil)).DeleteBatch)
	if w := covDo(e2, http.MethodDelete, "/api/v1/regreports?ids=", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400: %d %s", w.Code, w.Body.String())
	}
	if w := covDo(e2, http.MethodDelete, "/api/v1/regreports?ids=1,abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids 应 400: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerValidate 覆盖 Validate：合规批 200 + 未知编号 404 + 请求体非法 400。
func TestCovHandlerValidate(t *testing.T) {
	payload, err := json.Marshal(map[string]any{"version": "2020", "data": []Record{valid1207()}})
	if err != nil {
		t.Fatal(err)
	}
	e := covGin()
	e.POST("/api/v1/regreports/interfaces/:number/validate", NewHandler(NewService(nil)).Validate)
	if w := covDo(e, http.MethodPost, "/api/v1/regreports/interfaces/1207/validate", string(payload)); w.Code != http.StatusOK {
		t.Fatalf("合规批应 200: %d %s", w.Code, w.Body.String())
	}
	if w := covDo(e, http.MethodPost, "/api/v1/regreports/interfaces/9999/validate", string(payload)); w.Code != http.StatusNotFound {
		t.Fatalf("未知编号应 404: %d %s", w.Code, w.Body.String())
	}
	if w := covDo(e, http.MethodPost, "/api/v1/regreports/interfaces/1207/validate", "{bad json"); w.Code != http.StatusBadRequest {
		t.Fatalf("请求体非法应 400: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerInterfaces 覆盖 Interfaces：返回 source + list（带版本筛选）。
func TestCovHandlerInterfaces(t *testing.T) {
	e := covGin()
	e.GET("/api/v1/regreports/interfaces", NewHandler(NewService(nil)).Interfaces)
	w := covDo(e, http.MethodGet, "/api/v1/regreports/interfaces?version=2020", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"source"`) || !strings.Contains(w.Body.String(), `"list"`) {
		t.Fatalf("Interfaces 应 200 且含 source/list: %d %s", w.Code, w.Body.String())
	}
}

// TestCovHandlerRetryBranches 覆盖 Retry：非法 id(400) + 记录不存在(404)。
func TestCovHandlerRetryBranches(t *testing.T) {
	e := covGin()
	e.POST("/api/v1/regreports/:id/retry", NewHandler(NewService(nil)).Retry)
	if w := covDo(e, http.MethodPost, "/api/v1/regreports/abc/retry", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400: %d %s", w.Code, w.Body.String())
	}

	db, mock := mockDB(t)
	expectGet(mock, regreportRows())
	e2 := covGin()
	e2.POST("/api/v1/regreports/:id/retry", NewHandler(NewService(db)).Retry)
	if w := covDo(e2, http.MethodPost, "/api/v1/regreports/"+testID.String()+"/retry", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovHandlerSendBadID 覆盖 Send 的非法 id 提前返回分支。
func TestCovHandlerSendBadID(t *testing.T) {
	e := covGin()
	e.POST("/api/v1/regreports/:id/send", NewHandler(NewService(nil)).Send)
	if w := covDo(e, http.MethodPost, "/api/v1/regreports/abc/send", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400: %d %s", w.Code, w.Body.String())
	}
}

// --- 模块 / 种子 / 调度 ---

// TestCovModuleNameSeed 覆盖 module.Name / Seed / SeedOnStartup（菜单齐全时零写入）。
func TestCovModuleNameSeed(t *testing.T) {
	if got := (module{}).Name(); got != "regreport" {
		t.Fatalf("Name()=%q，应为 regreport", got)
	}
	for _, fn := range []func(*gorm.DB) error{(module{}).Seed, (module{}).SeedOnStartup} {
		db, mock := mockDB(t)
		mock.ExpectQuery("SELECT `id`,`code` FROM `sys_menu` WHERE code IN").WillReturnRows(
			sqlmock.NewRows([]string{"id", "code"}).
				AddRow(1, "regreport:list").AddRow(2, "regreport:edit").
				AddRow(3, "regreport:send").AddRow(4, "regreport:delete"))
		if err := fn(db); err != nil {
			t.Fatalf("种子返回错误: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	}
}

// TestCovRetryFailed 覆盖 RetryFailed：无到期记录时返回 0,0,nil。
func TestCovRetryFailed(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnRows(regreportRows())
	sent, failed, err := RetryFailed(db, tctx(), 10)
	if err != nil || sent != 0 || failed != 0 {
		t.Fatalf("RetryFailed=(%d,%d,%v)，应为 0,0,nil", sent, failed, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovSchedulerTask 覆盖 SchedulerTask：任务元信息 + Run 成功/失败分支。
func TestCovSchedulerTask(t *testing.T) {
	task := SchedulerTask()
	if task.Name != RetryTaskName || task.Every != retryEvery || task.Run == nil {
		t.Fatalf("任务元信息异常: %+v", task)
	}

	db, mock := mockDB(t)
	now := time.Now()
	rows := regreportRows().AddRow(int64(testID), now, now, int64(1), "monthly", "2026-08", "failed", nil, 1, 500, "boom", nil)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnRows(rows)
	mock.ExpectBegin()
	expectSealLookup(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	summary, err := task.Run(context.Background(), db)
	if err != nil || !strings.Contains(summary, "成功 1 条") {
		t.Fatalf("Run=(%q,%v)，应含成功 1 条", summary, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnError(errors.New("boom"))
	if _, err := task.Run(context.Background(), db2); err == nil {
		t.Fatal("扫描失败时 Run 应返回错误")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// --- Service setter / 时间源 ---

// TestCovServiceSetters 覆盖全部 With* 链式 setter（含 nil / 空值保持原值的分支）。
func TestCovServiceSetters(t *testing.T) {
	s := NewService(nil)
	if s.WithEndpoint("http://h") != s || s.endpoint != "http://h" {
		t.Fatal("WithEndpoint 未生效")
	}
	s.WithUID("110000")
	if s.uid != "110000" {
		t.Fatal("WithUID 未生效")
	}
	s.WithOrderID("ord-1")
	if s.orderID != "ord-1" {
		t.Fatal("WithOrderID 未生效")
	}
	s.WithStrictSend(true)
	if !s.strict {
		t.Fatal("WithStrictSend 未生效")
	}
	s.WithCzbz("u")
	if s.czBz != "u" {
		t.Fatal("WithCzbz 未生效")
	}
	s.WithCzbz("   ")
	if s.czBz != "u" {
		t.Fatal("WithCzbz 空值应保持原值")
	}
	s.WithSigner(SM2Signer{})
	if s.signer.Name() != "sm2" {
		t.Fatal("WithSigner 未生效")
	}
	s.WithSigner(nil)
	if s.signer.Name() != "sm2" {
		t.Fatal("WithSigner(nil) 应保持原值")
	}
	s.WithClock(nil)
	if s.clock == nil {
		t.Fatal("WithClock(nil) 应保持原值")
	}
	s.WithClock(func() time.Time { return fixedNow })
	if !s.now().Equal(fixedNow) {
		t.Fatalf("WithClock 未生效: %v", s.now())
	}
	s.WithMessageID(func() string { return "fixed-mid" })
	if s.newMessageID() != "fixed-mid" {
		t.Fatal("WithMessageID 未生效")
	}
	s.WithMessageID(nil)
	if s.newMessageID() != "fixed-mid" {
		t.Fatal("WithMessageID(nil) 应保持原值")
	}
}

// TestCovServiceTimeSources 覆盖 now()/newMessageID() 的默认兜底分支（clock/msgID 为 nil）。
func TestCovServiceTimeSources(t *testing.T) {
	s := NewService(nil)
	if s.now().IsZero() {
		t.Fatal("默认 now() 应返回当前时间")
	}
	if mid := s.newMessageID(); len(mid) != MessageIDLength {
		t.Fatalf("默认 newMessageID 应为 %d 位，实际 %d", MessageIDLength, len(mid))
	}
	// clock 为 nil 的零值 Service：now() 走 time.Now 兜底。
	raw := &Service{}
	if raw.now().IsZero() {
		t.Fatal("零值 Service.now() 应返回当前时间")
	}
}

// --- Service CRUD 分支 ---

// TestCovServiceListErrors 覆盖 List 的计数出错与查询出错分支。
func TestCovServiceListErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `regreport`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(tctx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `regreport`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db2).List(tctx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovServiceGetNotFound 覆盖 Get 记录不存在分支。
func TestCovServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRows())
	if _, err := NewService(db).Get(tctx(), testID); err == nil {
		t.Fatal("不存在应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovServiceSaveBranches 覆盖 Save：更新时取回失败 / 新增写库失败 / 更新写库失败。
func TestCovServiceSaveBranches(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRows())
	if _, err := NewService(db).Save(tctx(), testID, Form{ReportType: "monthly"}); err == nil {
		t.Fatal("更新取回失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectExec(regexp.QuoteMeta("INSERT INTO `regreport`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db2).Save(tctx(), 0, Form{ReportType: "monthly"}); err == nil {
		t.Fatal("新增写库失败应返回错误")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db3, mock3 := mockDB(t)
	expectGet(mock3, regreportRow(testID, "pending", nil))
	mock3.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db3).Save(tctx(), testID, Form{ReportType: "monthly"}); err == nil {
		t.Fatal("更新写库失败应返回错误")
	}
	if err := mock3.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovRetryJobError 覆盖 RetryJob 在 retryDue 出错时直接返回错误。
func TestCovRetryJobError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).RetryJob(tctx(), &job.Job{}, func(int, string) {}); err == nil {
		t.Fatal("retryDue 出错时 RetryJob 应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovRetryDueLimitAndErrors 覆盖 retryDue：非法 limit 回落 / 查询出错 / 逐条失败计数。
func TestCovRetryDueLimitAndErrors(t *testing.T) {
	for _, limit := range []int{0, -1, 300} {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnRows(regreportRows())
		if a, s, f, err := NewService(db).retryDue(tctx(), limit); err != nil || a != 0 || s != 0 || f != 0 {
			t.Fatalf("limit=%d 无记录应 0,0,0,nil，实得 %d,%d,%d,%v", limit, a, s, f, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	}

	dbErr, mockErr := mockDB(t)
	mockErr.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnError(errors.New("boom"))
	if _, _, _, err := NewService(dbErr).retryDue(tctx(), 10); err == nil {
		t.Fatal("查询出错应返回错误")
	}

	dbFail, mockFail := mockDB(t)
	now := time.Now()
	rows := regreportRows().AddRow(int64(testID), now, now, int64(1), "monthly", "2026-08", "failed", nil, 1, 500, "boom", nil)
	mockFail.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnRows(rows)
	mockFail.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	svc := NewService(dbFail).WithUploader(MockUploader{Fail: func(context.Context, string, []byte) (Result, error) {
		return Result{Code: 500, Message: "boom"}, errors.New("boom")
	}})
	a, s, f, err := svc.retryDue(tctx(), 10)
	if err != nil || a != 1 || s != 0 || f != 1 {
		t.Fatalf("上传失败应 attempted=1 failed=1，实得 %d,%d,%d,%v", a, s, f, err)
	}
	if err := mockFail.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// --- report.go 分支 ---

// TestCovDeliverBuildPayloadError 覆盖 deliver 中 buildPayload 失败（SM2 签名器不支持）。
func TestCovDeliverBuildPayloadError(t *testing.T) {
	db, mock := mockDB(t)
	m := &Regreport{ReportType: "monthly", Period: "2026-09", Status: "pending"}
	m.ID = testID
	if _, err := NewService(db).WithSigner(SM2Signer{}).deliver(tctx(), m); err == nil {
		t.Fatal("签名器不支持时 deliver 应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovDeliverFailureSaveError 覆盖 deliver 上传失败后保存 failed 状态时的写库错误分支。
func TestCovDeliverFailureSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnError(errors.New("save boom"))
	svc := NewService(db).WithUploader(MockUploader{Fail: func(context.Context, string, []byte) (Result, error) {
		return Result{Code: 500, Message: "boom"}, errors.New("boom")
	}})
	m := &Regreport{ReportType: "monthly", Period: "2026-09", Status: "pending"}
	m.ID = testID
	if _, err := svc.deliver(tctx(), m); err == nil {
		t.Fatal("保存失败状态出错时 deliver 应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovRetryBackoffAndTruncate 覆盖 retryBackoff 的边界与 truncateMessage 的截断分支。
func TestCovRetryBackoffAndTruncate(t *testing.T) {
	if got := retryBackoff(0); got != retryBaseDelay {
		t.Fatalf("retryBackoff(0)=%v，应为 %v", got, retryBaseDelay)
	}
	if got := retryBackoff(-5); got != retryBaseDelay {
		t.Fatalf("retryBackoff(-5)=%v，应为 %v", got, retryBaseDelay)
	}
	if got := retryBackoff(16); got != retryMaxDelay {
		t.Fatalf("retryBackoff(16)=%v，应封顶 %v", got, retryMaxDelay)
	}
	if got := retryBackoff(99); got != retryMaxDelay {
		t.Fatalf("retryBackoff(99)=%v，应封顶 %v", got, retryMaxDelay)
	}

	if got := truncateMessage("short"); got != "short" {
		t.Fatalf("短串不应改动: %q", got)
	}
	ascii := strings.Repeat("a", messageLimit+10)
	if got := truncateMessage(ascii); len([]rune(got)) != messageLimit {
		t.Fatalf("超长 ASCII 应截到 %d 个 rune，实际 %d", messageLimit, len([]rune(got)))
	}
	wide := strings.Repeat("\u4e2d", messageLimit+10) // 多字节：字节数远超列长，rune 数超列长
	if got := truncateMessage(wide); len([]rune(got)) != messageLimit {
		t.Fatalf("超长多字节应截到 %d 个 rune，实际 %d", messageLimit, len([]rune(got)))
	}
	// 字节数超列长但 rune 数未超：按 rune 判断不应截断（避免误伤多字节字符）。
	within := strings.Repeat("\u4e2d", messageLimit-5)
	if len(within) <= messageLimit {
		t.Fatal("前置条件：该串字节数应超过列长")
	}
	if got := truncateMessage(within); got != within {
		t.Fatalf("rune 数未超列长不应截断，实得 len=%d", len(got))
	}
}

// --- message.go 分支 ---

// TestCovMessageBranches 覆盖 normalizeRecord 缺省时间 / BuildMessage(nil) / BuildEnvelope IDFunc /
// BuildUploadMessage 超批 / PlainSigner.Name。
func TestCovMessageBranches(t *testing.T) {
	rec := normalizeRecord(Record{"a": "b"}, "", time.Time{})
	if s, ok := rec["zhgxsj"].(string); !ok || s == "" || rec["czbz"] != CzbzInsert {
		t.Fatalf("normalizeRecord 应补齐 zhgxsj=当前时间与 czbz=i: %+v", rec)
	}

	out, err := BuildMessage(nil)
	if err != nil || !strings.Contains(string(out), `"reportId":""`) {
		t.Fatalf("BuildMessage(nil)=(%s,%v)，应为空业务子集", out, err)
	}

	env, err := BuildEnvelope(EnvelopeInput{IDFunc: func() string { return "fixed-id" }, Records: []Record{{"a": 1}}})
	if err != nil || env.ID != "fixed-id" {
		t.Fatalf("IDFunc 应生成 id: env.ID=%q err=%v", env.ID, err)
	}

	many := make([]Record, MaxBatchSize+1)
	for i := range many {
		many[i] = Record{"a": i}
	}
	if _, err := BuildUploadMessage(EnvelopeInput{Records: many}); err == nil {
		t.Fatal("超批应返回错误")
	}

	if got := (PlainSigner{}).Name(); got != "plain" {
		t.Fatalf("PlainSigner.Name()=%q", got)
	}
}

// --- template.go ---

// TestCovTemplateSourceAndTemplates 覆盖 ReportInterfaceTemplateSource 与全量模板遍历。
func TestCovTemplateSourceAndTemplates(t *testing.T) {
	if src := ReportInterfaceTemplateSource(); strings.TrimSpace(src) == "" {
		t.Fatal("模板出处不应为空")
	}
	tpls := ReportInterfaceTemplates()
	if len(tpls) == 0 {
		t.Fatal("应返回全量报文模板")
	}
}

// --- validate.go ---

// TestCovValidateEmptyAndNumeric 覆盖 isEmptyValue(nil) 与 isNumericValue 的非数字兜底分支。
func TestCovValidateEmptyAndNumeric(t *testing.T) {
	rec := cloneRecord(valid1207())
	rec["hwdm"] = nil // 显式 nil：isEmptyValue(nil) -> 缺失
	res, err := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if err != nil || !hasIssue(res, 0, "hwdm", IssueMissingRequired) {
		t.Fatalf("显式 nil 必填应报 missing_required: %+v err=%v", res.Issues, err)
	}

	rec2 := cloneRecord(valid1207())
	rec2["sjsl"] = true // 非数字、非字符串 -> isNumericValue 兜底 false
	res2, err := ValidateRecords("1207", IfaceVersion2020, []Record{rec2})
	if err != nil || !hasIssue(res2, 0, "sjsl", IssueBadType) {
		t.Fatalf("非数字应报 bad_type: %+v err=%v", res2.Issues, err)
	}
}

// TestCovValidateSortAcrossRecords 覆盖问题排序比较器里「index 不同」的分支（跨记录问题）。
func TestCovValidateSortAcrossRecords(t *testing.T) {
	first := cloneRecord(valid1207())
	first["sjsl"] = true // 第 0 条：bad_type
	second := cloneRecord(valid1207())
	second["hwdm"] = nil // 第 1 条：missing_required
	res, err := ValidateRecords("1207", IfaceVersion2020, []Record{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Issues) < 2 {
		t.Fatalf("应至少两条问题: %+v", res.Issues)
	}
	for i := 1; i < len(res.Issues); i++ {
		if res.Issues[i-1].Index > res.Issues[i].Index {
			t.Fatalf("问题未按 index 升序: %+v", res.Issues)
		}
	}
	if res.InvalidRecords != 2 {
		t.Fatalf("InvalidRecords=%d，应为 2", res.InvalidRecords)
	}
}

// TestCovValidateComparatorSameFieldTie 触发问题排序比较器里「同 index 同 field 再比 code」的分支：
// 只有当同一记录的同一字段同时不在模板 required 中、又落在官方类型表里（unknown_field 与 bad_type 并存）时才会走到。
// 该条件依赖内置数据，若不存在则跳过（结构上不可达）。
func TestCovValidateComparatorSameFieldTie(t *testing.T) {
	for _, e := range ReportInterfaces() {
		if e.Version != IfaceVersion2020 {
			continue
		}
		tpl, err := ReportInterfaceTemplate(e.Number, IfaceVersion2020)
		if err != nil || !tpl.Have || len(tpl.Fields) == 0 {
			continue
		}
		required := map[string]bool{}
		for _, f := range tpl.Fields {
			required[f.Key] = true
		}
		for k, ty := range reportColumnTypes(e.Number) {
			if required[k] || ty != "number" {
				continue
			}
			res, err := ValidateRecords(e.Number, IfaceVersion2020, []Record{{k: true}})
			if err != nil {
				t.Fatal(err)
			}
			var unknown, badType bool
			for _, is := range res.Issues {
				if is.Index == 0 && is.Field == k && is.Code == IssueUnknownField {
					unknown = true
				}
				if is.Index == 0 && is.Field == k && is.Code == IssueBadType {
					badType = true
				}
			}
			if !unknown || !badType {
				t.Fatalf("字段 %s 应同时产出 unknown_field 与 bad_type: %+v", k, res.Issues)
			}
			return
		}
	}
	t.Skip("未找到「既非 required 又在类型表里」的数值字段，跳过（该分支结构上不可达）")
}
