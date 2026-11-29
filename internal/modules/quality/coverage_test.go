package quality

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// coverQualityColumns 是 quality 表全部列（与模型一致）。
var coverQualityColumns = []string{"id", "created_at", "updated_at", "tenant_id", "sample_no", "grain_type", "moisture", "grade", "result", "sampled_at"}

func strptr(s string) *string { return &s }

func qualityRowSet() *sqlmock.Rows {
	created := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(coverQualityColumns).
		AddRow(int64(9103), created, created, int64(1), "S-2026-0001", "小麦", 12.5, "一等", "qualified", nil)
}

// tenantMW 把租户写进 request context（写库的 BeforeCreate 需要 tenant）。
func tenantMW() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	}
}

func newQualityEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/qualities", h.List)
	g.GET("/qualities/:id", h.Get)
	g.POST("/qualities", h.Create)
	g.PUT("/qualities/:id", h.Update)
	g.DELETE("/qualities/:id", h.Delete)
	g.DELETE("/qualities", h.DeleteBatch)
	g.POST("/qualities/:id/dispose", h.Dispose)
	g.POST("/qualities/export-async", h.CreateExport)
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

func TestCoverParseTimeQuality(t *testing.T) {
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
		{"非法斜杠", strptr("2026/10/18"), "", true},
		{"乱码", strptr("not-a-time"), "", true},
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

func TestCoverJSONTextQuality(t *testing.T) {
	cases := []struct {
		in   json.RawMessage
		want string
	}{
		{nil, "[]"},
		{json.RawMessage(""), "[]"},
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

func TestCoverRawJSONQuality(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "[]"},
		{"   ", "[]"},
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

func TestCoverLikeArgQuality(t *testing.T) {
	if got := likeArg(`50%off_x\y`); got != `%50\%off\_x\\y%` {
		t.Fatalf("likeArg=%q", got)
	}
	if got := likeArg(""); got != "%%" {
		t.Fatalf("likeArg 空串=%q", got)
	}
}

// ---- service ----

func TestCoverFormApplyQuality(t *testing.T) {
	m := &Quality{}
	f := Form{SampleNo: " S1 ", GrainType: " 小麦 ", Moisture: 12.3, Grade: " 一等 ", Result: " qualified ", SampledAt: strptr("2026-10-18")}
	if err := f.apply(m); err != nil {
		t.Fatalf("apply 出错: %v", err)
	}
	if m.SampleNo != "S1" || m.GrainType != "小麦" || m.Grade != "一等" || m.Result != "qualified" || m.SampledAt == nil {
		t.Fatalf("apply 结果不符: %+v", m)
	}
	if err := (Form{SampleNo: "S", SampledAt: strptr("bad-time")}).apply(&Quality{}); err == nil {
		t.Fatal("非法 sampledAt 应报错")
	}
}

func TestCoverIds64Quality(t *testing.T) {
	got := ids64([]idgen.ID{1, 2})
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("ids64=%v", got)
	}
}

func TestCoverServiceGetQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	v, err := NewService(db).Get(ctx(), idgen.ID(9103))
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.SampleNo != "S-2026-0001" || v.Grade != "一等" {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceGetNotFoundQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverQualityColumns))
	_, err := NewService(db).Get(ctx(), idgen.ID(999))
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveCreateQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `quality`")).WillReturnResult(sqlmock.NewResult(1, 1))
	v, err := NewService(db).Save(ctx(), 0, Form{SampleNo: " S2 ", GrainType: "玉米", Moisture: 14, Grade: "二等", SampledAt: strptr("2026-10-01")})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v == nil || v.SampleNo != "S2" || v.GrainType != "玉米" || v.ID == 0 {
		t.Fatalf("Save 新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveUpdateQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `quality`")).WillReturnResult(sqlmock.NewResult(0, 1))
	v, err := NewService(db).Save(ctx(), idgen.ID(9103), Form{SampleNo: "S-2026-0001", Grade: "三等"})
	if err != nil {
		t.Fatalf("Save 更新出错: %v", err)
	}
	if v == nil || v.Grade != "三等" {
		t.Fatalf("Save 更新结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveInvalidTimeQuality(t *testing.T) {
	db, mock := mockDB(t)
	if _, err := NewService(db).Save(ctx(), 0, Form{SampleNo: "S", SampledAt: strptr("nope")}); err == nil {
		t.Fatal("非法时间应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` ORDER BY id DESC")).WillReturnRows(qualityRowSet())
	list, total, err := NewService(db).List(ctx(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].SampleNo != "S-2026-0001" {
		t.Fatalf("List 结果不符: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListFilterQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality` WHERE grade = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE grade = ?")).WillReturnRows(qualityRowSet())
	_, total, err := NewService(db).List(ctx(), ListQuery{Filters: map[string]any{"grade": "一等"}, Page: 1, PageSize: 10})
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

func TestCoverServiceListKeywordQuality(t *testing.T) {
	db, mock := mockDB(t)
	like := `%50\%off%`
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality` WHERE (sample_no LIKE ? OR grain_type LIKE ? OR grade LIKE ? OR result LIKE ?)")).
		WithArgs(like, like, like, like).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE (sample_no LIKE ? OR grain_type LIKE ? OR grade LIKE ? OR result LIKE ?)")).
		WillReturnRows(sqlmock.NewRows(coverQualityColumns))
	_, total, err := NewService(db).List(ctx(), ListQuery{Keyword: "50%off", Page: 1, PageSize: 10})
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

func TestCoverServiceListCountErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(ctx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListFindErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` ORDER BY id DESC")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(ctx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceDeleteQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `quality` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	if err := NewService(db).Delete(ctx(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- handler ----

func TestCoverHandlerListQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` ORDER BY id DESC")).WillReturnRows(qualityRowSet())
	w := doJSON(t, newQualityEngine(db), http.MethodGet, "/api/v1/qualities?page=1&pageSize=10", "")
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

func TestCoverHandlerListBadQueryQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` ORDER BY id DESC")).WillReturnRows(sqlmock.NewRows(coverQualityColumns))
	w := doJSON(t, newQualityEngine(db), http.MethodGet, "/api/v1/qualities", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerListErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).WillReturnError(errors.New("boom"))
	w := doJSON(t, newQualityEngine(db), http.MethodGet, "/api/v1/qualities", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	w := doJSON(t, newQualityEngine(db), http.MethodGet, "/api/v1/qualities/9103", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetBadIDQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodGet, "/api/v1/qualities/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerCreateQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `quality`")).WillReturnResult(sqlmock.NewResult(1, 1))
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities", `{"sampleNo":"S3","grainType":"稻谷"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerCreateBadJSONQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities", `{"grainType":"稻谷"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerUpdateQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `quality`")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, newQualityEngine(db), http.MethodPut, "/api/v1/qualities/9103", `{"sampleNo":"S-2026-0001"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerUpdateBadIDQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodPut, "/api/v1/qualities/abc", `{"sampleNo":"S"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerDeleteQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `quality` WHERE id IN (?)")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, newQualityEngine(db), http.MethodDelete, "/api/v1/qualities/9103", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `quality` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	w := doJSON(t, newQualityEngine(db), http.MethodDelete, "/api/v1/qualities?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchBadQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodDelete, "/api/v1/qualities?ids=abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerDisposeQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `quality`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/9103/dispose", `{"disposition":"degraded"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDisposeBadJSONQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/9103/dispose", `{}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

// ---- export ----

func TestCoverExportKeywordQuality(t *testing.T) {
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

func TestCoverWriteQualityRow(t *testing.T) {
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	sh, err := w.NewSheet("质检", excel.SheetOptions{Header: qualityExportHeader})
	if err != nil {
		t.Fatalf("NewSheet 出错: %v", err)
	}
	tm := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	if err := writeQualityRow(sh, &Quality{SampleNo: "S1", GrainType: "小麦", Moisture: 12.3, Grade: "一等", Result: "qualified", SampledAt: &tm}); err != nil {
		t.Fatalf("写行出错: %v", err)
	}
	if err := writeQualityRow(sh, &Quality{}); err != nil {
		t.Fatalf("写空行出错: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close 出错: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("xlsx 内容为空")
	}
}

func TestCoverExportJobInvalidParams(t *testing.T) {
	db, _ := mockDB(t)
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{bad"}, func(int, string) {}); err == nil {
		t.Fatal("非法参数应报错")
	}
}

func TestCoverExportJobCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":""}`}, func(int, string) {}); err == nil {
		t.Fatal("计数出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobKeywordZeroRows(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality` WHERE (sample_no LIKE ? OR grain_type LIKE ? OR grade LIKE ? OR result LIKE ?)")).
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

func TestCoverModuleNameQuality(t *testing.T) {
	if (module{}).Name() != "quality" {
		t.Fatalf("Name=%q", module{}.Name())
	}
}

func TestCoverSeedMenusExistingQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "quality:list").
			AddRow(int64(2), "quality:edit").
			AddRow(int64(3), "quality:delete").
			AddRow(int64(4), "dir:quality:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSeedMenusMissingQuality(t *testing.T) {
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

func TestCoverCreateExportUnavailableQuality(t *testing.T) {
	db, _ := mockDB(t)
	setJobDefault(t, nil)
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/export-async", `{"keyword":""}`)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code=%d，期望 503 (%s)", w.Code, w.Body.String())
	}
}

func TestCoverCreateExportHappyQuality(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db)}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/export-async", `{"keyword":"a"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 第 33 轮补充：质检处置 / 保存 / 响应错误分支 / 批量删除 / 导出中心 的未覆盖分支 ----

func TestCoverHandlerGetNotFoundQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverQualityColumns))
	w := doJSON(t, newQualityEngine(db), http.MethodGet, "/api/v1/qualities/999", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchSkipEmptyQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `quality` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	w := doJSON(t, newQualityEngine(db), http.MethodDelete, "/api/v1/qualities?ids=1,,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchEmptyQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodDelete, "/api/v1/qualities?ids=,", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverServiceSaveUpdateNotFoundQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverQualityColumns))
	_, err := NewService(db).Save(ctx(), idgen.ID(999), Form{SampleNo: "x"})
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveCreateErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `quality`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(ctx(), 0, Form{SampleNo: "x"}); err == nil {
		t.Fatal("新增失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveUpdateErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `quality`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(ctx(), idgen.ID(9103), Form{SampleNo: "x"}); err == nil {
		t.Fatal("更新失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDisposeAppendErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(9103)
	expectGetQuality(t, mock, id, true)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, _, err := NewService(db).Dispose(ctx(), id, "qualified"); err == nil {
		t.Fatal("留痕失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDisposeBadIDQuality(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/abc/dispose", `{"disposition":"qualified"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerDisposeServiceErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")).WillReturnRows(qualityRowSet())
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/9103/dispose", `{"disposition":"bogus"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 导出中心：actorID / 并发超限 / 一般错误的未覆盖分支 ----

func newQualityEngineClaims(db *gorm.DB, uid idgen.ID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	e.Use(func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: uid, TenantID: 1})
		c.Next()
	})
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.POST("/qualities/export-async", h.CreateExport)
	return e
}

func TestCoverCreateExportWithClaimsQuality(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	w := doJSON(t, newQualityEngineClaims(db, idgen.ID(42)), http.MethodPost, "/api/v1/qualities/export-async?keyword=k", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportTooManyQuality(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(3)))
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/export-async", "")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("code=%d，期望 429 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportSubmitErrorQuality(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).WillReturnError(errors.New("boom"))
	w := doJSON(t, newQualityEngine(db), http.MethodPost, "/api/v1/qualities/export-async", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
