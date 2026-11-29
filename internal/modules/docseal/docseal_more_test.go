// 本文件补 docseal 只读接口的单元测试：台账列表（分组 / 关键字 / 分页 / 空数据 / DB 错误）、
// 单证链条（参数校验 / 不存在 / 断链 / DB 错误）与 HTTP 层（spec / list / chain / verify）。
// groupChains / Verify / SpecDoc 已由 docseal_test.go 覆盖，这里不重复。
package docseal

import (
	"context"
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

	xedoc "nextgrain--git/internal/x/edoc"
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
	r.GET("/docseals", h.List)
	r.GET("/docseals/spec", h.Spec)
	r.GET("/docseals/chain", h.Chain)
	r.POST("/docseals/verify", h.Verify)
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

var (
	sealT0 = time.Date(2026, 10, 18, 10, 0, 0, 0, time.UTC)
	sealT1 = time.Date(2026, 10, 18, 11, 0, 0, 0, time.UTC)
)

// sealRows 返回按 module/doc_key/version 升序的台账行（模拟 DB 排序结果）。
func sealRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash", "created_at", "updated_at"}).
		AddRow(int64(1), "pesticide", "9", 1, "p1", "", sealT0, sealT0).
		AddRow(int64(2), "quality", "1", 1, "h1", "", sealT0, sealT0).
		AddRow(int64(3), "quality", "1", 2, "h2", "h1", sealT1, sealT1)
}

// qualityRows 只含 quality/1 两个版本，供 Chain（按 module+docKey 过滤）测试使用。
func qualityRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash", "created_at", "updated_at"}).
		AddRow(int64(2), "quality", "1", 1, "h1", "", sealT0, sealT0).
		AddRow(int64(3), "quality", "1", 2, "h2", "h1", sealT1, sealT1)
}

func TestServiceListGroupsAndPagination(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sealRows())
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("分组后应为 2 份单证: total=%d len=%d", total, len(list))
	}
	if list[0].Module != "pesticide" || list[0].Versions != 1 || list[0].HeadHash != "p1" || !list[0].ChainOk {
		t.Fatalf("首行异常: %+v", list[0])
	}
	if list[1].Module != "quality" || list[1].Versions != 2 || list[1].HeadHash != "h2" || !list[1].ChainOk {
		t.Fatalf("次行异常: %+v", list[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceListKeywordFilter(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sealRows())
	list, total, err := NewService(db).List(context.Background(), ListQuery{Keyword: "QUALITY", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Module != "quality" {
		t.Fatalf("关键字筛选异常: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceListPaginationBeyond(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sealRows())
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 2, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 2 || len(list) != 0 {
		t.Fatalf("越界页应返回空列表但 total 保留: total=%d len=%d", total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceListEmpty(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}))
	list, total, err := NewService(db).List(context.Background(), ListQuery{})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 0 || len(list) != 0 {
		t.Fatalf("空数据应返回空: total=%d len=%d", total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceListDBError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{}); err == nil {
		t.Fatal("DB 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceChainOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(qualityRows())
	v, err := NewService(db).Chain(context.Background(), " quality ", " 1 ")
	if err != nil {
		t.Fatalf("Chain 报错: %v", err)
	}
	if v.Module != "quality" || v.DocKey != "1" {
		t.Fatalf("参数应被裁剪: %+v", v)
	}
	if !v.Verified || len(v.Versions) != 2 {
		t.Fatalf("校验/版本数异常: verified=%v versions=%d", v.Verified, len(v.Versions))
	}
	if len(v.Algorithms) != 1 || v.Algorithms[0] != "SHA-256" || v.Algorithm != "SHA-256" {
		t.Fatalf("算法口径异常: algorithm=%q algorithms=%v", v.Algorithm, v.Algorithms)
	}
	if v.Versions[1].Prev != "h1" {
		t.Fatalf("链条 prev 应串联: %+v", v.Versions[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceChainBadArgs(t *testing.T) {
	db, _ := newMockDB(t)
	if _, err := NewService(db).Chain(context.Background(), "", "1"); err == nil {
		t.Fatal("module 为空应报错")
	}
	if _, err := NewService(db).Chain(context.Background(), "quality", "  "); err == nil {
		t.Fatal("docKey 为空应报错")
	}
}

func TestServiceChainNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version"}))
	if _, err := NewService(db).Chain(context.Background(), "quality", "1"); err == nil {
		t.Fatal("无留痕应返回 404")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceChainBroken(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(
		sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}).
			AddRow(int64(1), "quality", "1", 1, "h1", "").
			AddRow(int64(2), "quality", "1", 2, "h2", "tampered"))
	v, err := NewService(db).Chain(context.Background(), "quality", "1")
	if err != nil {
		t.Fatalf("Chain 报错: %v", err)
	}
	if v.Verified {
		t.Fatal("断链应判为不通过")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceVerifyTrims(t *testing.T) {
	svc := &Service{}
	r := svc.Verify(VerifyRequest{Seals: []SealInput{{Hash: " a ", Prev: " ", Version: 1}}})
	if !r.Verified {
		t.Fatalf("首环裁剪后应自洽: %+v", r)
	}
	if r.Seals[0].Hash != " a " {
		t.Fatalf("回显应保留原值: %+v", r.Seals[0])
	}
}

// ---- HTTP 层 ----

func TestHandlerSpec(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	w := doReq(r, http.MethodGet, "/docseals/spec", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "SHA-256") {
		t.Fatalf("口径接口异常: %d %s", w.Code, w.Body.String())
	}
}

func TestHandlerList(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sealRows())
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodGet, "/docseals?page=1&pageSize=10", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "quality") {
		t.Fatalf("台账接口异常: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerChainBadArgs(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	if w := doReq(r, http.MethodGet, "/docseals/chain", ""); w.Code != 400 {
		t.Fatalf("缺参数应 400，实际 %d", w.Code)
	}
}

func TestHandlerChainOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(qualityRows())
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodGet, "/docseals/chain?module=quality&docKey=1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "verified") {
		t.Fatalf("链条接口异常: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerVerify(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	body := `{"seals":[{"hash":"a","prev":"","version":1},{"hash":"b","prev":"a","version":2}]}`
	w := doReq(r, http.MethodPost, "/docseals/verify", body)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"verified":true`) {
		t.Fatalf("校验接口异常: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(r, http.MethodPost, "/docseals/verify", "{bad"); w.Code != 400 {
		t.Fatalf("非法请求体应 400，实际 %d", w.Code)
	}
}

// 确认 xedoc.SealRow 的字段名与测试构造一致（编译期约束）。
var _ = xedoc.SealRow{Module: "m", DocKey: "k", Version: 1, ContentHash: "h", PrevHash: "p"}
