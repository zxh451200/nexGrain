package regreport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"nextgrain--git/core"
	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/pkg/idgen"
)

// TestMain 初始化雪花生成器（Create 路径的 BeforeCreate 需要它）并转发 -update 等测试参数。
func TestMain(m *testing.M) {
	flag.Parse()
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实库，不挂租户 scope 插件，跳过默认事务以省 Begin/Commit）。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
		Logger:                 logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

// tctx 注入租户，供写库路径使用（TenantModel.BeforeCreate 要求）。
func tctx() context.Context { return tenant.With(context.Background(), 1) }

func regreportCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "report_type", "period", "status", "sent_at", "attempts", "last_code", "last_message", "next_retry_at"}
}

func regreportRows() *sqlmock.Rows { return sqlmock.NewRows(regreportCols()) }

func regreportRow(id idgen.ID, status string, sentAt any) *sqlmock.Rows {
	now := time.Now()
	return regreportRows().AddRow(int64(id), now, now, int64(1), "monthly", "2026-09", status, sentAt, 0, 0, "", nil)
}

func sealCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "module", "doc_key", "version", "content_hash", "prev_hash"}
}

const testID = idgen.ID(1234567890123)

// expectGet 声明 get(ctx,id) 的查询。
func expectGet(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport` WHERE id = ?")).WillReturnRows(rows)
}

// expectSealLookup 声明 edoc.Append 读取上一条留痕的查询。
func expectSealLookup(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnRows(sqlmock.NewRows(sealCols()))
}

// captureUploader 记录最近一次上传的报文，便于断言落库摘要与实际报文一致（且报文符合官方契约）。
type captureUploader struct{ payload []byte }

func (c *captureUploader) Name() string { return "capture" }

func (c *captureUploader) Upload(_ context.Context, _ string, payload []byte) (Result, error) {
	c.payload = append([]byte(nil), payload...)
	return Result{Code: 0, Message: "ok"}, nil
}

// TestSendTransitionsPendingToSent 状态流转：pending -> sent，落防篡改摘要并把 sent_at 写上。
func TestSendTransitionsPendingToSent(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectBegin()
	expectSealLookup(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	cap := &captureUploader{}
	v, seal, err := NewService(db).WithUploader(cap).Send(tctx(), testID)
	if err != nil {
		t.Fatalf("Send 返回错误: %v", err)
	}
	if v == nil || v.ID != testID || v.Status != "sent" {
		t.Fatalf("状态未推进为 sent: %+v", v)
	}
	if v.SentAt == nil {
		t.Fatal("sentAt 应为非空")
	}
	if seal.Version != 1 || seal.Prev != "" {
		t.Fatalf("首次留痕应 version=1 prev=\"\"，实际 %+v", seal)
	}
	// 摘要应等于实际上传报文的 SHA-256，证明落的是同一份报文。
	if len(cap.payload) == 0 {
		t.Fatal("未捕获到上传报文")
	}
	if want := edoc.SHA256(cap.payload); seal.Hash != want {
		t.Fatalf("seal.Hash=%s, 期望 %s", seal.Hash, want)
	}
	// 上传报文应符合官方契约：外层字段齐全、digst 等于 data 的 MD5、记录带 czbz/zhgxsj。
	var env Envelope
	if err := json.Unmarshal(cap.payload, &env); err != nil {
		t.Fatalf("上传报文不是合法 JSON: %v (%s)", err, cap.payload)
	}
	if env.ID == "" || env.Digest == "" || len(env.Data) == 0 {
		t.Fatalf("上传报文缺官方字段: %+v", env)
	}
	if env.Digest != Digst(env.Data) {
		t.Fatalf("digst=%s 与 data 的 MD5 不符", env.Digest)
	}
	if !bytes.Contains(env.Data, []byte(`"czbz":"i"`)) || !bytes.Contains(env.Data, []byte(`"zhgxsj"`)) {
		t.Fatalf("data 记录应带 czbz=i 与 zhgxsj: %s", env.Data)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSendIdempotentWhenAlreadySent 幂等：已 sent 的记录直接返回，不再落摘要、不再写库。
func TestSendIdempotentWhenAlreadySent(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "sent", time.Now()))

	v, seal, err := NewService(db).Send(tctx(), testID)
	if err != nil {
		t.Fatalf("Send 返回错误: %v", err)
	}
	if v == nil || v.Status != "sent" {
		t.Fatalf("应原样返回 sent 记录: %+v", v)
	}
	if seal != (edoc.Seal{}) {
		t.Fatalf("幂等命中不应产生留痕，实际 %+v", seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err) // 若发生未声明的 INSERT/UPDATE，sqlmock 会让上面的调用报错
	}
}

// TestSendNotFound 记录不存在时返回 404 业务错误。
func TestSendNotFound(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRows())

	v, seal, err := NewService(db).Send(tctx(), testID)
	if v != nil || seal != (edoc.Seal{}) {
		t.Fatalf("不存在时不应有返回值: v=%+v seal=%+v", v, seal)
	}
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusNotFound {
		t.Fatalf("期望 404 业务错误，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSendSealAppendError 落摘要失败时整体失败，不再推进状态。
func TestSendSealAppendError(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	v, _, err := NewService(db).Send(tctx(), testID)
	if err == nil || v != nil {
		t.Fatalf("落摘要失败应返回错误且无结果: v=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err) // 不应再发生 UPDATE
	}
}

// TestGetReturnsView 详情读取。
func TestGetReturnsView(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))

	v, err := NewService(db).Get(tctx(), testID)
	if err != nil || v == nil || v.ID != testID || v.ReportType != "monthly" {
		t.Fatalf("Get=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListWithKeywordAndFilter 列表：关键字 + 筛选 + 分页。
func TestListWithKeywordAndFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `regreport`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).
		WillReturnRows(regreportRow(testID, "pending", nil))

	list, total, err := NewService(db).List(tctx(), ListQuery{
		Keyword:  "mon",
		Filters:  map[string]any{"status": "pending"},
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 返回错误: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != testID {
		t.Fatalf("List=%+v total=%d", list, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveCreate 新增（id=0 走 Create，由 BeforeCreate 生成雪花 ID）。
func TestSaveCreate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tctx(), 0, Form{ReportType: "monthly", Period: "2026-09", Status: "pending"})
	if err != nil || v == nil {
		t.Fatalf("Save 返回 %+v err=%v", v, err)
	}
	if v.ID == 0 {
		t.Fatal("新增记录应获得雪花 ID")
	}
	if v.ReportType != "monthly" || v.Status != "pending" {
		t.Fatalf("字段未写入: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveUpdate 修改（先取回再 Save）。
func TestSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tctx(), testID, Form{ReportType: "weekly", Period: "2026-10", Status: "sent"})
	if err != nil || v == nil || v.ReportType != "weekly" || v.Status != "sent" {
		t.Fatalf("Save=%+v err=%v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveInvalidSentAt 非法时间格式在落库前被拒绝（不产生任何 SQL）。
func TestSaveInvalidSentAt(t *testing.T) {
	db, mock := mockDB(t)
	bad := "2026/09/01"
	_, err := NewService(db).Save(tctx(), 0, Form{ReportType: "monthly", SentAt: &bad})
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadRequest {
		t.Fatalf("期望 400 业务错误，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDelete Delete（批量）。
func TestDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `regreport` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))

	if err := NewService(db).Delete(tctx(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 返回错误: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

type sendResp struct {
	Code int `json:"code"`
	Data struct {
		Report struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"report"`
		Seal struct {
			Version int    `json:"version"`
			Hash    string `json:"hash"`
		} `json:"seal"`
	} `json:"data"`
}

// TestSendHandler POST /regreports/:id/send 的响应形态 {"report":View,"seal":Seal}。
func TestSendHandler(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectBegin()
	expectSealLookup(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1)); c.Next() })
	e.POST("/api/v1/regreports/:id/send", NewHandler(NewService(db)).Send)

	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/regreports/"+testID.String()+"/send", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	var got sendResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	if got.Code != 0 || got.Data.Report.Status != "sent" || got.Data.Report.ID != testID.String() {
		t.Fatalf("响应=%+v", got)
	}
	if got.Data.Seal.Version != 1 || got.Data.Seal.Hash == "" {
		t.Fatalf("seal=%+v", got.Data.Seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRegisterRoutes 路由注册门禁：module.Register 不应 panic（重复/冲突注册会在注册时 panic）。
func TestRegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module{}.Register(gin.New().Group("/api/v1"), &core.Deps{})
}

// TestDeliverSuccessSealsAndSends 上传成功后：同一事务落 seal + 置 sent，并写 attempts/last_code/last_message。
func TestDeliverSuccessSealsAndSends(t *testing.T) {
	db, mock := mockDB(t)
	m := &Regreport{ReportType: "monthly", Period: "2026-09", Status: "pending"}
	m.ID = testID
	mock.ExpectBegin()
	expectSealLookup(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	seal, err := NewService(db).deliver(tctx(), m)
	if err != nil {
		t.Fatalf("deliver 返回错误: %v", err)
	}
	if m.Status != "sent" || m.SentAt == nil {
		t.Fatalf("未置 sent: %+v", m)
	}
	if m.Attempts != 1 || m.LastCode != 0 || m.LastMessage != "ok" {
		t.Fatalf("成功结果未写入: attempts=%d code=%d msg=%q", m.Attempts, m.LastCode, m.LastMessage)
	}
	if m.NextRetryAt != nil {
		t.Fatal("成功后 NextRetryAt 应为空")
	}
	if seal.Version != 1 {
		t.Fatalf("应落 seal version=1，实际 %+v", seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDeliverFailureRecordsRetry 上传失败：置 failed + 写 code/message/next_retry_at，Attempts++，且不落 seal。
func TestDeliverFailureRecordsRetry(t *testing.T) {
	db, mock := mockDB(t)
	svc := NewService(db).WithUploader(MockUploader{Fail: func(context.Context, string, []byte) (Result, error) {
		return Result{Code: 500, Message: "boom"}, errors.New("boom")
	}})
	m := &Regreport{ReportType: "monthly", Period: "2026-09", Status: "pending"}
	m.ID = testID
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))

	seal, err := svc.deliver(tctx(), m)
	if err != nil {
		t.Fatalf("deliver 返回错误: %v", err)
	}
	if seal != (edoc.Seal{}) {
		t.Fatalf("失败不应落 seal，实际 %+v", seal)
	}
	if m.Status != "failed" || m.LastCode != 500 || m.LastMessage != "boom" || m.Attempts != 1 {
		t.Fatalf("失败结果未写入: %+v", m)
	}
	if m.NextRetryAt == nil {
		t.Fatal("失败后应写 next_retry_at")
	}
	if m.SentAt != nil {
		t.Fatal("失败不应写 sent_at")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err) // 若落了 seal 或开了事务，sqlmock 会报未预期调用
	}
}

// TestRetryFailedToSent failed 记录重试成功后置 sent 并落 seal。
func TestRetryFailedToSent(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "failed", nil))
	mock.ExpectBegin()
	expectSealLookup(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, seal, err := NewService(db).Retry(tctx(), testID)
	if err != nil {
		t.Fatalf("Retry 返回错误: %v", err)
	}
	if v == nil || v.Status != "sent" || v.SentAt == nil {
		t.Fatalf("重试后应为 sent: %+v", v)
	}
	if seal.Version != 1 {
		t.Fatalf("重试成功应落 seal，实际 %+v", seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRetryIdempotentWhenSent sent 记录重试幂等：原样返回、不写库、不落 seal。
func TestRetryIdempotentWhenSent(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "sent", time.Now()))

	v, seal, err := NewService(db).Retry(tctx(), testID)
	if err != nil {
		t.Fatalf("Retry 返回错误: %v", err)
	}
	if v == nil || v.Status != "sent" {
		t.Fatalf("应原样返回 sent: %+v", v)
	}
	if seal != (edoc.Seal{}) {
		t.Fatalf("幂等不应落 seal，实际 %+v", seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRetryJobBatch 批量重试：扫描到期 failed（限批量）逐条重试并聚合汇报。
func TestRetryJobBatch(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	id2 := idgen.ID(2222222222222)
	rows := regreportRows().
		AddRow(int64(testID), now, now, int64(1), "monthly", "2026-08", "failed", nil, 1, 500, "boom", nil).
		AddRow(int64(id2), now, now, int64(1), "monthly", "2026-09", "failed", nil, 2, 500, "boom", nil)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `regreport`")).WillReturnRows(rows)
	for i := 0; i < 2; i++ {
		mock.ExpectBegin()
		expectSealLookup(mock)
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(int64(100+i), 1))
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
	}

	var lastMsg string
	_, err := NewService(db).RetryJob(tctx(), &job.Job{}, func(_ int, msg string) { lastMsg = msg })
	if err != nil {
		t.Fatalf("RetryJob 返回错误: %v", err)
	}
	if !strings.Contains(lastMsg, "成功 2 条") {
		t.Fatalf("聚合信息应含成功计数，实际 %q", lastMsg)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRetryHandler POST /regreports/:id/retry 的响应形态 {"report":View,"seal":Seal}。
func TestRetryHandler(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "failed", nil))
	mock.ExpectBegin()
	expectSealLookup(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1)); c.Next() })
	e.POST("/api/v1/regreports/:id/retry", NewHandler(NewService(db)).Retry)

	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/regreports/"+testID.String()+"/retry", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	var got sendResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	if got.Code != 0 || got.Data.Report.Status != "sent" || got.Data.Seal.Version != 1 {
		t.Fatalf("响应=%+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestUploadersHandler GET /regreports/uploaders 返回可用上传器名列表。
func TestUploadersHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/api/v1/regreports/uploaders", NewHandler(NewService(nil)).Uploaders)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/regreports/uploaders", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Code int `json:"code"`
		Data struct {
			Uploaders []string `json:"uploaders"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	found := false
	for _, n := range got.Data.Uploaders {
		if n == "mock" {
			found = true
		}
	}
	if got.Code != 0 || !found {
		t.Fatalf("uploaders=%+v", got)
	}
}

// TestSendStrictUploadFailure 严格模式（WithStrictSend(true)）下上传失败：
// 记录置 failed 并落 last_code/last_message/next_retry_at，同时返回 502 业务错误，不落 seal、不开事务。
func TestSendStrictUploadFailure(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))

	svc := NewService(db).WithStrictSend(true).WithUploader(MockUploader{
		Fail: func(context.Context, string, []byte) (Result, error) {
			return Result{Code: 500, Message: "platform down"}, errors.New("dial tcp: i/o timeout")
		},
	})
	v, seal, err := svc.Send(tctx(), testID)
	if err == nil {
		t.Fatal("严格模式上传失败应返回错误")
	}
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadGateway {
		t.Fatalf("应为 502 业务错误，实际 %v", err)
	}
	if v != nil || seal != (edoc.Seal{}) {
		t.Fatalf("失败不应有返回值: v=%+v seal=%+v", v, seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err) // 若落了 seal 或开了事务，sqlmock 会报未预期调用
	}
}

// TestSendNonStrictUploadFailureReturnsNilError 默认（非严格）模式上传失败仍返回 nil error（行为契约不变）。
func TestSendNonStrictUploadFailureReturnsNilError(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))

	svc := NewService(db).WithUploader(MockUploader{
		Fail: func(context.Context, string, []byte) (Result, error) {
			return Result{}, errors.New("boom")
		},
	})
	v, seal, err := svc.Send(tctx(), testID)
	if err != nil {
		t.Fatalf("默认模式不应返回错误: %v", err)
	}
	if v == nil || v.Status != "failed" {
		t.Fatalf("应返回 failed 记录: %+v", v)
	}
	if seal != (edoc.Seal{}) {
		t.Fatalf("失败不应落 seal: %+v", seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStrictSendIdempotentWhenSent 严格模式不影响已 sent 的幂等返回。
func TestStrictSendIdempotentWhenSent(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "sent", time.Now()))
	v, seal, err := NewService(db).WithStrictSend(true).Send(tctx(), testID)
	if err != nil || v == nil || v.Status != "sent" || seal != (edoc.Seal{}) {
		t.Fatalf("幂等命中应原样返回: v=%+v seal=%+v err=%v", v, seal, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSendHandlerStrictUploadFailure POST /regreports/:id/send：严格模式上传失败，HTTP 层应返回 502 业务错误。
func TestSendHandlerStrictUploadFailure(t *testing.T) {
	db, mock := mockDB(t)
	expectGet(mock, regreportRow(testID, "pending", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `regreport`")).WillReturnResult(sqlmock.NewResult(0, 1))

	svc := NewService(db).WithStrictSend(true).WithUploader(MockUploader{
		Fail: func(context.Context, string, []byte) (Result, error) {
			return Result{Code: 500, Message: "boom"}, errors.New("dial tcp: timeout")
		},
	})
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1)); c.Next() })
	e.POST("/api/v1/regreports/:id/send", NewHandler(svc).Send)

	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/regreports/"+testID.String()+"/send", nil))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("严格模式失败应为 502，实际 code=%d body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	if got.Code != http.StatusBadGateway {
		t.Fatalf("响应体 code=%d body=%s", got.Code, w.Body.String())
	}
	if strings.TrimSpace(got.Message) == "" {
		t.Fatalf("502 响应应带文案 message：%s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
