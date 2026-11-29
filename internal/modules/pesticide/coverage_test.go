package pesticide

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// TestMain 初始化雪花 ID 生成器（Create 的 BeforeCreate 需要）。
func TestMain(m *testing.M) {
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// coverPesticideColumns 是 pesticide 表全部列（与模型一致）。
var coverPesticideColumns = []string{"id", "created_at", "updated_at", "tenant_id", "name", "batch_no", "quantity", "unit", "action", "occurred_at"}

func strptr(s string) *string { return &s }

func pesticideRowSet() *sqlmock.Rows {
	created := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(coverPesticideColumns).
		AddRow(int64(8001), created, created, int64(1), "磷化铝", "B-001", 20.0, "kg", "in_stock", nil)
}

func tenantMW() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	}
}

func newPesticideEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/pesticides", h.List)
	g.GET("/pesticides/:id", h.Get)
	g.GET("/pesticides/:id/ledger", h.Ledger)
	g.POST("/pesticides", h.Create)
	g.PUT("/pesticides/:id", h.Update)
	g.DELETE("/pesticides/:id", h.Delete)
	g.DELETE("/pesticides", h.DeleteBatch)
	g.POST("/pesticides/:id/flow", h.Flow)
	g.POST("/pesticides/export-async", h.CreateExport)
	return e
}

func doJSON(t *testing.T, e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

// ---- util 纯函数 ----

func TestCoverParseTimePesticide(t *testing.T) {
	cases := []struct {
		name    string
		in      *string
		want    string
		wantErr bool
	}{
		{"nil", nil, "", false},
		{"空串", strptr(""), "", false},
		{"纯空白", strptr("  "), "", false},
		{"仅日期", strptr("2026-10-18"), "2026-10-18 00:00:00", false},
		{"空格分隔秒", strptr("2026-10-18 15:04:05"), "2026-10-18 15:04:05", false},
		{"RFC3339", strptr("2026-10-18T15:04:05Z"), "2026-10-18 15:04:05", false},
		{"非法", strptr("2026/10/18"), "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseTime(c.in)
			if c.wantErr {
				if err == nil {
					t.Fatalf("应报错，实际 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if c.want == "" {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", *got)
				}
				return
			}
			if got == nil || got.UTC().Format("2006-01-02 15:04:05") != c.want {
				t.Fatalf("解析不符，实际 %v", got)
			}
		})
	}
}

func TestCoverJSONTextPesticide(t *testing.T) {
	cases := []struct {
		in   json.RawMessage
		want string
	}{
		{nil, "[]"},
		{json.RawMessage("null"), "[]"},
		{json.RawMessage("abc"), "[]"},
		{json.RawMessage(`{"a":1}`), "[]"},
		{json.RawMessage(`[1,2]`), "[1,2]"},
		{json.RawMessage("  [1]  "), "[1]"},
	}
	for _, c := range cases {
		if got := jsonText(c.in); got != c.want {
			t.Fatalf("jsonText(%s)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestCoverRawJSONPesticide(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "[]"},
		{"abc", "[]"},
		{"[1,2]", "[1,2]"},
		{`{"a":1}`, `{"a":1}`},
	}
	for _, c := range cases {
		if got := string(rawJSON(c.in)); got != c.want {
			t.Fatalf("rawJSON(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestCoverLikeArgPesticide(t *testing.T) {
	if got := likeArg(`50%off_x\y`); got != `%50\%off\_x\\y%` {
		t.Fatalf("likeArg=%q", got)
	}
	if got := likeArg(""); got != "%%" {
		t.Fatalf("likeArg 空串=%q", got)
	}
}

// ---- service ----

func TestCoverFormApplyPesticide(t *testing.T) {
	m := &Pesticide{}
	f := Form{Name: " 磷化铝 ", BatchNo: " B-1 ", Quantity: 5.5, Unit: " kg ", Action: " in_stock ", OccurredAt: strptr("2026-10-18")}
	if err := f.apply(m); err != nil {
		t.Fatalf("apply 出错: %v", err)
	}
	if m.Name != "磷化铝" || m.BatchNo != "B-1" || m.Unit != "kg" || m.Action != "in_stock" || m.OccurredAt == nil {
		t.Fatalf("apply 结果不符: %+v", m)
	}
	if err := (Form{Name: "N", OccurredAt: strptr("bad-time")}).apply(&Pesticide{}); err == nil {
		t.Fatal("非法 occurredAt 应报错")
	}
}

func TestCoverIds64Pesticide(t *testing.T) {
	got := ids64([]idgen.ID{1, 2})
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("ids64=%v", got)
	}
}

func TestCoverServiceGetPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	v, err := NewService(db).Get(context.Background(), idgen.ID(8001))
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.Name != "磷化铝" || v.Action != "in_stock" {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceGetNotFoundPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverPesticideColumns))
	_, err := NewService(db).Get(context.Background(), idgen.ID(999))
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveCreatePesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `pesticide`")).WillReturnResult(sqlmock.NewResult(1, 1))
	v, err := NewService(db).Save(tenant.With(context.Background(), 1), 0, Form{Name: " 敌敌畏 ", BatchNo: "B-2", Quantity: 3, Unit: "L", Action: "in_stock", OccurredAt: strptr("2026-10-01")})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v == nil || v.Name != "敌敌畏" || v.ID == 0 {
		t.Fatalf("Save 新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveUpdatePesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	v, err := NewService(db).Save(context.Background(), idgen.ID(8001), Form{Name: "磷化铝", Unit: "袋"})
	if err != nil {
		t.Fatalf("Save 更新出错: %v", err)
	}
	if v == nil || v.Unit != "袋" {
		t.Fatalf("Save 更新结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveInvalidTimePesticide(t *testing.T) {
	db, mock := mockDB(t)
	if _, err := NewService(db).Save(context.Background(), 0, Form{Name: "N", OccurredAt: strptr("nope")}); err == nil {
		t.Fatal("非法时间应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` ORDER BY id DESC")).WillReturnRows(pesticideRowSet())
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Name != "磷化铝" {
		t.Fatalf("List 结果不符: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListFilterPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide` WHERE action = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE action = ?")).WillReturnRows(pesticideRowSet())
	_, total, err := NewService(db).List(context.Background(), ListQuery{Filters: map[string]any{"action": "in_stock"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 {
		t.Fatalf("total=%d，期望 1", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListKeywordPesticide(t *testing.T) {
	db, mock := mockDB(t)
	like := `%50\%off%`
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide` WHERE (name LIKE ? OR batch_no LIKE ? OR unit LIKE ? OR action LIKE ?)")).
		WithArgs(like, like, like, like).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE (name LIKE ? OR batch_no LIKE ? OR unit LIKE ? OR action LIKE ?)")).
		WillReturnRows(sqlmock.NewRows(coverPesticideColumns))
	_, total, err := NewService(db).List(context.Background(), ListQuery{Keyword: "50%off", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 0 {
		t.Fatalf("total=%d，期望 0", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListErrorsPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` ORDER BY id DESC")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db2).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 出错应返回错误")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceDeletePesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `pesticide` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceFlowPlainPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8002)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverPesticideColumns).
			AddRow(int64(id), time.Now(), time.Now(), int64(1), "磷化铝", "B-1", 20.0, "kg", "in_stock", nil))
	expectSealAppend(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Flow(tenant.With(context.Background(), 1), id, "issue", "", false)
	if err != nil {
		t.Fatalf("Flow 出错: %v", err)
	}
	if v == nil || v.Action != "issued" {
		t.Fatalf("Flow 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceFlowSaveErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8003)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	expectSealAppend(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Flow(tenant.With(context.Background(), 1), id, "issue", "", false); err == nil {
		t.Fatal("写库出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- handler ----

func TestCoverHandlerListPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` ORDER BY id DESC")).WillReturnRows(pesticideRowSet())
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides?page=1&pageSize=10", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || body.Data.Total != 1 {
		t.Fatalf("响应不符: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerListErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).WillReturnError(errors.New("boom"))
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides/8001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetBadIDPesticide(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerCreatePesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `pesticide`")).WillReturnResult(sqlmock.NewResult(1, 1))
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides", `{"name":"磷化铝","action":"in_stock"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerCreateBadJSONPesticide(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides", `{"action":"in_stock"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerUpdatePesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).WillReturnRows(pesticideRowSet())
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, newPesticideEngine(db), http.MethodPut, "/api/v1/pesticides/8001", `{"name":"磷化铝"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeletePesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `pesticide` WHERE id IN (?)")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, newPesticideEngine(db), http.MethodDelete, "/api/v1/pesticides/8001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `pesticide` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	w := doJSON(t, newPesticideEngine(db), http.MethodDelete, "/api/v1/pesticides?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchBadPesticide(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newPesticideEngine(db), http.MethodDelete, "/api/v1/pesticides?ids=abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerFlowPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8004)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverPesticideColumns).
			AddRow(int64(id), time.Now(), time.Now(), int64(1), "磷化铝", "B-1", 20.0, "kg", "in_stock", nil))
	expectSealAppend(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides/8004/flow", `{"action":"issue"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerFlowReviewPesticide(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8005)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverPesticideColumns).
			AddRow(int64(id), time.Now(), time.Now(), int64(1), "磷化铝", "B-1", 20.0, "kg", "in_stock", nil))
	expectSealAppend(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	e.Use(func(c *gin.Context) { auth.SetClaims(c, &auth.Claims{Username: "alice"}); c.Next() })
	h := NewHandler(NewService(db))
	e.POST("/api/v1/pesticides/:id/flow", h.Flow)
	w := doJSON(t, e, http.MethodPost, "/api/v1/pesticides/8005/flow", `{"action":"issue","reviewer":"bob","approved":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerFlowBadJSONPesticide(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides/8004/flow", `{}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerFlowBadIDPesticide(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides/abc/flow", `{"action":"issue"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

// ---- export ----

func TestCoverExportKeywordPesticide(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/x?keyword=%20abc%20", nil)
	if got := exportKeyword(c); got != "abc" {
		t.Fatalf("query 关键字=%q", got)
	}
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"keyword":"k1"}`))
	c2.Request.Header.Set("Content-Type", "application/json")
	if got := exportKeyword(c2); got != "k1" {
		t.Fatalf("body 关键字=%q", got)
	}
	c3, _ := gin.CreateTestContext(httptest.NewRecorder())
	c3.Request = httptest.NewRequest(http.MethodPost, "/x", nil)
	if got := exportKeyword(c3); got != "" {
		t.Fatalf("空体关键字=%q", got)
	}
}

func TestCoverWritePesticideRow(t *testing.T) {
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	sh, err := w.NewSheet("药剂", excel.SheetOptions{Header: pesticideExportHeader})
	if err != nil {
		t.Fatalf("NewSheet 出错: %v", err)
	}
	tm := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	if err := writePesticideRow(sh, &Pesticide{Name: "磷化铝", BatchNo: "B-1", Quantity: 20, Unit: "kg", Action: "in_stock", OccurredAt: &tm}); err != nil {
		t.Fatalf("写行出错: %v", err)
	}
	if err := writePesticideRow(sh, &Pesticide{}); err != nil {
		t.Fatalf("写空行出错: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close 出错: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("xlsx 内容为空")
	}
}

func TestCoverExportJobInvalidParamsPesticide(t *testing.T) {
	db, _ := mockDB(t)
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{bad"}, func(int, string) {}); err == nil {
		t.Fatal("非法参数应报错")
	}
}

func TestCoverExportJobCountErrorPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":""}`}, func(int, string) {}); err == nil {
		t.Fatal("计数出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobZeroRowsPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `pesticide` WHERE (name LIKE ? OR batch_no LIKE ? OR unit LIKE ? OR action LIKE ?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	var lastMsg string
	_, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":"a%b"}`}, func(_ int, s string) { lastMsg = s })
	if err == nil {
		t.Fatal("无导出存储时应报错")
	}
	if lastMsg != "共 0 行" {
		t.Fatalf("进度消息=%q", lastMsg)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- module / seed ----

func TestCoverModuleNamePesticide(t *testing.T) {
	if (module{}).Name() != "pesticide" {
		t.Fatalf("Name=%q", module{}.Name())
	}
}

func TestCoverRoutesRegisterPesticide(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	(module{}).Register(e.Group("/api/v1"), &core.Deps{})
}

func TestCoverSeedMenusExistingPesticide(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "pesticide:list").
			AddRow(int64(2), "pesticide:edit").
			AddRow(int64(3), "pesticide:delete").
			AddRow(int64(4), "dir:pesticide:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSeedMenusMissingPesticide(t *testing.T) {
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

// ---- 导出中心接入 ----

func setJobDefault(t *testing.T, m *job.Manager) {
	t.Helper()
	prev := job.Default()
	job.SetDefault(m)
	t.Cleanup(func() { job.SetDefault(prev) })
}

func TestCoverCreateExportUnavailablePesticide(t *testing.T) {
	db, _ := mockDB(t)
	setJobDefault(t, nil)
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides/export-async", `{"keyword":""}`)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code=%d，期望 503 (%s)", w.Code, w.Body.String())
	}
}

func TestCoverCreateExportHappyPesticide(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypePesticideExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db)}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	w := doJSON(t, newPesticideEngine(db), http.MethodPost, "/api/v1/pesticides/export-async", `{"keyword":"a"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
