package kb

import (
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

	"nextgrain--git/core"
	"nextgrain--git/core/config"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 kb CRUD handler / service、索引重建、内置标准种子、module、seed、util 与纯函数的覆盖；
// 复用同包既有测试的 sqlmock + gin/httptest 风格（见 service_test.go / handler_test.go）。

func kbTenant() context.Context { return tenant.With(context.Background(), 1) }

func kbCRow() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(kbCols()).
		AddRow(int64(201), int64(1), "标准摘录", "国家标准", "正文内容", "tag", "1", at, at)
}

func kbEngine(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	})
	e.GET("/kbs", h.List)
	e.GET("/kbs/:id", h.Get)
	e.POST("/kbs", h.Create)
	e.PUT("/kbs/:id", h.Update)
	e.DELETE("/kbs/:id", h.Delete)
	e.DELETE("/kbs", h.DeleteBatch)
	return e
}

func kbDo(t *testing.T, e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// ---- util.go 纯函数 ----

func TestCoverKbParseTime(t *testing.T) {
	sp := func(s string) *string { return &s }
	cases := []struct {
		name    string
		in      *string
		want    string
		wantErr bool
	}{
		{"nil", nil, "", false},
		{"空串", sp(""), "", false},
		{"纯空白", sp("  "), "", false},
		{"日期", sp("2026-01-02"), "2026-01-02 00:00:00", false},
		{"空格秒", sp("2026-01-02 15:04:05"), "2026-01-02 15:04:05", false},
		{"RFC3339", sp("2026-01-02T15:04:05Z"), "2026-01-02 15:04:05", false},
		{"非法", sp("not-a-time"), "", true},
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
					t.Fatalf("期望 nil，实际 %v", got)
				}
				return
			}
			if got == nil || got.UTC().Format("2006-01-02 15:04:05") != c.want {
				t.Fatalf("解析不符，实际 %v", got)
			}
		})
	}
}

func TestCoverKbJSONText(t *testing.T) {
	cases := map[string]string{
		"":        "[]",
		"null":    "[]",
		"[1,2]":   "[1,2]",
		"{}":      "[]",
		"badjson": "[]",
		"\"x\"":   "[]",
	}
	for in, want := range cases {
		if got := jsonText([]byte(in)); got != want {
			t.Fatalf("jsonText(%q)=%q，期望 %q", in, got, want)
		}
	}
}

func TestCoverKbRawJSON(t *testing.T) {
	cases := map[string]string{
		"":      "[]",
		"  ":    "[]",
		"[1]":   "[1]",
		"{oops": "[]",
		"null":  "null",
	}
	for in, want := range cases {
		if got := string(rawJSON(in)); got != want {
			t.Fatalf("rawJSON(%q)=%q，期望 %q", in, got, want)
		}
	}
}

func TestCoverKbLikeArg(t *testing.T) {
	if got := likeArg("50%off_x"); got != `%50\%off\_x%` {
		t.Fatalf("likeArg=%q", got)
	}
	if got := likeArg(`a\b`); got != `%a\\b%` {
		t.Fatalf("likeArg=%q", got)
	}
}

// ---- search.go：snippet / ellipsis ----

func TestCoverKbSnippet(t *testing.T) {
	if snippet("", []string{"x"}) != "" {
		t.Fatal("空内容应为空")
	}
	// 命中词在开头，长文本：只有尾部省略号。
	long := strings.Repeat("甲", 500) + "关键词" + strings.Repeat("乙", 500)
	got := snippet(long, []string{"关键词"})
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("命中居中应双侧省略: %q", got)
	}
	// 命中词找不到：从开头取，无省略号。
	got = snippet("短内容", []string{"zzz"})
	if got != "短内容" {
		t.Fatalf("无命中应返回原文: %q", got)
	}
	// 正文短于展示长度：整段返回，无省略号。
	if s := snippet("很短", []string{"很"}); s != "很短" {
		t.Fatalf("短文本=%q", s)
	}
}

func TestCoverKbEllipsis(t *testing.T) {
	rs := []rune(strings.Repeat("甲", 100))
	if got := ellipsis(rs, 10, 50); !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("中部应双侧省略: %q", got)
	}
	if got := ellipsis(rs, -5, 200); strings.HasPrefix(got, "…") || strings.HasSuffix(got, "…") {
		t.Fatalf("越界应归一到整段: %q", got)
	}
	if got := ellipsis(rs, 60, 10); got != "……" {
		t.Fatalf("start>end 归并后双侧省略: %q", got)
	}
}

// ---- service.go ----

func TestCoverKbBadReqAndIds64(t *testing.T) {
	if err := badReq("x"); err == nil {
		t.Fatal("badReq 应返回错误")
	}
	got := ids64([]idgen.ID{4, 5})
	if len(got) != 2 || got[0] != 4 || got[1] != 5 {
		t.Fatalf("ids64=%v", got)
	}
}

func TestCoverKbServiceGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(kbCRow())
	v, err := NewService(db).Get(kbTenant(), idgen.ID(201))
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.Title != "标准摘录" || v.Category != "国家标准" {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(kbCols()))
	if _, err := NewService(db).Get(kbTenant(), idgen.ID(999)); err == nil {
		t.Fatal("不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` ORDER BY id DESC")).WillReturnRows(kbCRow())
	list, total, err := NewService(db).List(kbTenant(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Title != "标准摘录" {
		t.Fatalf("List 结果不符: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceListKeywordFilters(t *testing.T) {
	db, mock := mockDB(t)
	like := likeArg("粮情")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE")).
		WithArgs(like, like, like, like, "1").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE")).WillReturnRows(kbCRow())
	_, total, err := NewService(db).List(kbTenant(), ListQuery{
		Keyword: " 粮情 ", Filters: map[string]any{"status": "1"}, Page: 1, PageSize: 5,
	})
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

func TestCoverKbServiceListErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(kbTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` ORDER BY id DESC")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db2).List(kbTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 出错应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(kbCRow())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `kb`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	// rebuildChunks：删旧片段 + 写新片段
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(kbTenant(), idgen.ID(201), Form{Title: "改名", Content: "新正文。"})
	if err != nil {
		t.Fatalf("Save 更新出错: %v", err)
	}
	if v == nil || v.Title != "改名" || v.Content != "新正文。" {
		t.Fatalf("Save 更新结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(kbCols()))
	if _, err := NewService(db).Save(kbTenant(), idgen.ID(999), Form{Title: "x"}); err == nil {
		t.Fatal("更新不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceDelete(t *testing.T) {
	db, mock := mockDB(t)
	// 空 ids：直接返回，无任何 SQL。
	if err := NewService(db).Delete(kbTenant(), nil); err != nil {
		t.Fatalf("空 ids 应无错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	// 正常删除：先清片段再删文档。
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(kbTenant(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceStatusErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Status(kbTenant()); err == nil {
		t.Fatal("文档计数出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db2).Status(kbTenant()); err == nil {
		t.Fatal("片段计数出错应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- handler.go ----

func TestCoverKbHandlerList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` ORDER BY id DESC")).WillReturnRows(kbCRow())
	w := getReq(kbEngine(NewHandler(NewService(db))), "/kbs?page=1&pageSize=10")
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

func TestCoverKbHandlerListError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).WillReturnError(errors.New("boom"))
	w := getReq(kbEngine(NewHandler(NewService(db))), "/kbs")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(kbCRow())
	w := getReq(kbEngine(NewHandler(NewService(db))), "/kbs/201")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(kbCols()))
	w := getReq(kbEngine(NewHandler(NewService(db))), "/kbs/999")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerBadID(t *testing.T) {
	db, _ := mockDB(t)
	e := kbEngine(NewHandler(NewService(db)))
	for _, target := range []string{"/kbs/abc", "/kbs/0"} {
		if w := getReq(e, target); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d，期望 400", target, w.Code)
		}
	}
}

func TestCoverKbHandlerCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := postJSON(kbEngine(NewHandler(NewService(db))), "/kbs", `{"title":"新文档","content":"正文。"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerCreateBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	w := postJSON(kbEngine(NewHandler(NewService(db))), "/kbs", `{"category":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverKbHandlerUpdate(t *testing.T) {
	db, mock := mockDB(t)
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(kbCRow())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `kb`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := kbDo(t, kbEngine(NewHandler(NewService(db))), http.MethodPut, "/kbs/201", `{"title":"改名","content":"正文。"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerUpdateBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := kbDo(t, kbEngine(NewHandler(NewService(db))), http.MethodPut, "/kbs/abc", `{"title":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverKbHandlerDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id IN (?)")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb` WHERE id IN (?)")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := kbDo(t, kbEngine(NewHandler(NewService(db))), http.MethodDelete, "/kbs/201", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerDeleteBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := kbDo(t, kbEngine(NewHandler(NewService(db))), http.MethodDelete, "/kbs/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverKbHandlerDeleteBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	w := kbDo(t, kbEngine(NewHandler(NewService(db))), http.MethodDelete, "/kbs?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerDeleteBatchBad(t *testing.T) {
	db, _ := mockDB(t)
	e := kbEngine(NewHandler(NewService(db)))
	if w := kbDo(t, e, http.MethodDelete, "/kbs", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 ids: code=%d，期望 400", w.Code)
	}
	if w := kbDo(t, e, http.MethodDelete, "/kbs?ids=abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids: code=%d，期望 400", w.Code)
	}
}

func TestCoverKbHandlerStatusError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb`")).WillReturnError(errors.New("boom"))
	w := getReq(testEngine(t, db, nil), "/kb/status")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerReindexByID(t *testing.T) {
	db, mock := mockDB(t)
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(int64(201), int64(1), "文档", "分类", "正文内容。", "", "1", nil, nil))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id = ?")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := postJSON(testEngine(t, db, nil), "/kb/reindex", `{"docId":"201"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Data struct {
			Chunks int `json:"chunks"`
		} `json:"data"`
	}
	decode(t, w, &r)
	if r.Data.Chunks != 1 {
		t.Fatalf("chunks=%d，期望 1", r.Data.Chunks)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerSeedStandardsCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	for range builtinStandards() {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE title")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb`")).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectCommit()
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
	}
	w := postJSON(testEngine(t, db, nil), "/kb/seed-standards", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Data struct {
			Created int `json:"created"`
		} `json:"data"`
	}
	decode(t, w, &r)
	if r.Data.Created != len(builtinStandards()) {
		t.Fatalf("created=%d，期望 %d", r.Data.Created, len(builtinStandards()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- index.go ----

func TestCoverKbIndexDocEmpty(t *testing.T) {
	db, mock := mockDB(t)
	n, err := NewService(db).indexDoc(kbTenant(), idgen.ID(1), "   ")
	if err != nil || n != 0 {
		t.Fatalf("空正文应返回 0,nil: n=%d err=%v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbIndexDocError(t *testing.T) {
	db, mock := mockDB(t)
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).indexDoc(kbTenant(), idgen.ID(1), "正文"); err == nil {
		t.Fatal("写入出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbRebuildChunksDeleteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if err := NewService(db).rebuildChunks(kbTenant(), idgen.ID(1), "正文"); err == nil {
		t.Fatal("删除旧片段出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceReindexByID(t *testing.T) {
	db, mock := mockDB(t)
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(int64(201), int64(1), "文档", "分类", "正文内容。", "", "1", nil, nil))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id = ?")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	n, err := NewService(db).Reindex(kbTenant(), idgen.ID(201))
	if err != nil {
		t.Fatalf("Reindex 出错: %v", err)
	}
	if n != 1 {
		t.Fatalf("chunks=%d，期望 1", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceReindexFullEmptyContent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb`")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(int64(201), int64(1), "空文档", "分类", "", "", "1", nil, nil))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id > 0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	n, err := NewService(db).Reindex(kbTenant(), 0)
	if err != nil {
		t.Fatalf("Reindex 出错: %v", err)
	}
	if n != 0 {
		t.Fatalf("空正文应写入 0 片段: %d", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- ask.go ----

func TestCoverKbAskNilAIAndTopK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb_chunk`")).WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "规定粮情测控系统的技术要求。", 20, nil, nil))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id IN")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(101, 1, "GB/T 26882 粮情测控系统", "国家标准", "", "", "1", nil, nil))
	ans, err := newServiceWithAI(db, nil).Ask(kbTenant(), "粮情测控", 0)
	if err != nil {
		t.Fatalf("Ask 出错: %v", err)
	}
	if ans.Enabled || len(ans.Hits) != 1 {
		t.Fatalf("未装配应 enabled=false 且返回命中: %+v", ans)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbAskBadOutput(t *testing.T) {
	srv, _, _, _ := fakeUpstream(t, http.StatusOK, "")
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb_chunk`")).WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "规定粮情测控系统的技术要求。", 20, nil, nil))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id IN")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(101, 1, "GB/T 26882 粮情测控系统", "国家标准", "", "", "1", nil, nil))
	if _, err := newServiceWithAI(db, aiGatewayFor(srv.URL)).Ask(kbTenant(), "粮情测控", 100); err == nil {
		t.Fatal("空输出应报错（ErrBadOutput）")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbAskUser(t *testing.T) {
	got := askUser("问题", []Hit{{DocID: 1, Title: "T", Category: "C", Snippet: "S"}})
	if !strings.Contains(got, `"question":"问题"`) || !strings.Contains(got, `"no":1`) {
		t.Fatalf("askUser=%q", got)
	}
}

// ---- module.go / seed.go ----

func TestCoverKbModuleName(t *testing.T) {
	if (module{}).Name() != "kb" {
		t.Fatalf("Name=%q", module{}.Name())
	}
}

func TestCoverKbDepsNil(t *testing.T) {
	if depsConfig(nil) != nil || depsLog(nil) != nil {
		t.Fatal("nil Deps 应返回 nil")
	}
	if depsConfig(&core.Deps{}) != nil || depsLog(&core.Deps{}) != nil {
		t.Fatal("空 Deps 应返回 nil")
	}
}

func TestCoverKbRateLimit(t *testing.T) {
	if kbRateLimit(nil) == nil {
		t.Fatal("nil Deps 应返回直通中间件")
	}
	if kbRateLimit(&core.Deps{}) == nil {
		t.Fatal("缺 Config 应返回直通中间件")
	}
	if kbRateLimit(&core.Deps{Config: &config.Config{}}) == nil {
		t.Fatal("有 Config 应返回中间件")
	}
}

func TestCoverKbSeedMenusExisting(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "kb:list").
			AddRow(int64(2), "kb:edit").
			AddRow(int64(3), "kb:delete").
			AddRow(int64(4), "dir:kb:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbSeedMenusMissing(t *testing.T) {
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

// ---- 追加：限流直通执行、索引/标准/删除错误分支 ----

func TestCoverKbRateLimitPassthrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/x", kbRateLimit(nil), func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestCoverKbStandardsCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE title")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).SeedStandards(kbTenant()); err == nil {
		t.Fatal("计数出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerSeedStandardsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE title")).WillReturnError(errors.New("boom"))
	w := postJSON(testEngine(t, db, nil), "/kb/seed-standards", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceDeleteChunkError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if err := NewService(db).Delete(kbTenant(), []idgen.ID{1}); err == nil {
		t.Fatal("删片段出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbIndexDocsErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).indexDocs(kbTenant()); err == nil {
		t.Fatal("片段查询出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb_chunk`")).WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "内容", 2, nil, nil))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id IN")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db2).indexDocs(kbTenant()); err == nil {
		t.Fatal("文档查询出错应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbReindexIndexDocError(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb`")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(int64(201), int64(1), "文档", "分类", "正文。", "", "1", nil, nil))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id > 0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb_chunk`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Reindex(kbTenant(), 0); err == nil {
		t.Fatal("写片段出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbHandlerReindexError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb`")).WillReturnError(errors.New("boom"))
	w := postJSON(testEngine(t, db, nil), "/kb/reindex", `{}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceSaveCreateError(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(kbTenant(), 0, Form{Title: "x", Content: "正文。"}); err == nil {
		t.Fatal("新增写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverKbServiceSaveRebuildError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(kbCRow())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `kb`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(kbTenant(), idgen.ID(201), Form{Title: "改名", Content: "正文。"}); err == nil {
		t.Fatal("重建片段出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
