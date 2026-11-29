package patrol

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 本文件补齐 patrol 尚未覆盖的分支：HTTP 层（详情 / 修改 / 批量删除 / 绑定失败 / 非法 id / 404 / 500）、
// service 边界与错误分支、util 纯函数的全部时间格式，以及模块菜单种子的幂等（sqlmock）。
// 纯测试：未改动任何生产代码，复用同包既有 sqlmock + httptest 风格。

func putJSON(e *gin.Engine, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func strPtr(s string) *string { return &s }

// ---- 模块契约 ----

func TestCoverModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "patrol" {
		t.Fatalf("模块名=%q，期望 patrol", got)
	}
}

// ---- HTTP：详情 / 修改 ----

func TestCoverGetHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))

	w := getReq(testEngine(t, db), "/patrols/101")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r respView
	decode(t, w, &r)
	if r.Code != 0 || r.Data.ID != 101 || r.Data.Warehouse != "1号平房仓" {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGetHandlerNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	w := getReq(testEngine(t, db), "/patrols/7")
	if w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGetHandlerBadID(t *testing.T) {
	w := getReq(testEngine(t, nil), "/patrols/abc")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverUpdateHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := putJSON(testEngine(t, db), "/patrols/101", `{"warehouse":"2号仓"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r respView
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Warehouse != "2号仓" {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverUpdateHandlerBadID(t *testing.T) {
	w := putJSON(testEngine(t, nil), "/patrols/abc", `{"warehouse":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverUpdateHandlerBindFail(t *testing.T) {
	w := putJSON(testEngine(t, nil), "/patrols/101", `{}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺必填字段应 400，实际 %d", w.Code)
	}
}

func TestCoverUpdateHandlerNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	w := putJSON(testEngine(t, db), "/patrols/7", `{"warehouse":"x"}`)
	if w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：新增校验 / 批量删除 ----

func TestCoverCreateHandlerBindFail(t *testing.T) {
	w := postJSON(testEngine(t, nil), "/patrols", `{}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺必填字段应 400，实际 %d", w.Code)
	}
}

func TestCoverDeleteBatchHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `patrol`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	w := deleteReq(testEngine(t, db), "/patrols?ids=1,2")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDeleteBatchHandlerBadID(t *testing.T) {
	w := deleteReq(testEngine(t, nil), "/patrols?ids=abc")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverDeleteBatchHandlerEmpty(t *testing.T) {
	w := deleteReq(testEngine(t, nil), "/patrols")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺 ids 应 400，实际 %d", w.Code)
	}
}

// ---- HTTP：列表错误 / finish / report / items ----

func TestCoverListHandlerError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `patrol`").WillReturnError(errors.New("boom"))

	w := getReq(testEngine(t, db), "/patrols")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("计数失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverFinishHandlerEmptyBody(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	// 空请求体：只写 finished_at，不落检查项。
	w := postJSON(testEngine(t, db), "/patrols/101/finish", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r respView
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Status != StatusDone {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverFinishHandlerBindFail(t *testing.T) {
	w := postJSON(testEngine(t, nil), "/patrols/101/finish", "{bad")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法请求体应 400，实际 %d", w.Code)
	}
}

func TestCoverReportHandlerBadID(t *testing.T) {
	w := postJSON(testEngine(t, nil), "/patrols/abc/report", `{"point":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverReportHandlerBindFail(t *testing.T) {
	w := postJSON(testEngine(t, nil), "/patrols/101/report", `{}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺必填字段应 400，实际 %d", w.Code)
	}
}

func TestCoverItemsHandlerNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	w := getReq(testEngine(t, db), "/patrols/7/items")
	if w.Code != http.StatusNotFound {
		t.Fatalf("任务不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverItemsHandlerError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectQuery("SELECT \\* FROM `patrol_item`").WillReturnError(errors.New("boom"))

	w := getReq(testEngine(t, db), "/patrols/101/items")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("查询失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：列表 / 保存 / 流转错误分支 ----

func TestCoverServiceListWithFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `patrol`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))

	list, total, err := NewService(db).List(ctx(), ListQuery{Filters: map[string]any{"warehouse": "1号平房仓"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("list=%+v total=%d", list, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `patrol`").WillReturnError(errors.New("boom"))

	if _, _, err := NewService(db).List(ctx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `patrol`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(errors.New("boom"))

	if _, _, err := NewService(db).List(ctx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	if _, err := NewService(db).Get(ctx(), 7); err == nil {
		t.Fatal("不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveBadScheduledAt(t *testing.T) {
	if _, err := NewService(nil).Save(ctx(), 0, Form{Warehouse: "x", ScheduledAt: strPtr("not-a-time")}); err == nil {
		t.Fatal("非法时间应报错")
	}
}

func TestCoverServiceSaveCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `patrol`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Save(ctx(), 0, Form{Warehouse: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	if _, err := NewService(db).Save(ctx(), 7, Form{Warehouse: "x"}); err == nil {
		t.Fatal("不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceStartSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Start(ctx(), 101); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceFinishTxError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Finish(ctx(), 101, FinishForm{Findings: "x"}); err == nil {
		t.Fatal("事务失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceReportCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Report(ctx(), 101, ItemForm{Point: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceItemsFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectQuery("SELECT \\* FROM `patrol_item`").WillReturnError(errors.New("boom"))

	if _, err := NewService(db).Items(ctx(), 101); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- util 纯函数分支 ----

func TestCoverParseTimeLayouts(t *testing.T) {
	if v, err := parseTime(nil); err != nil || v != nil {
		t.Fatalf("nil 应返回 (nil, nil)：%v %v", v, err)
	}
	blank := "   "
	if v, err := parseTime(&blank); err != nil || v != nil {
		t.Fatalf("空串应返回 (nil, nil)：%v %v", v, err)
	}
	for _, s := range []string{
		"2026-10-20T08:30:00Z",
		"2026-10-20T08:30:00",
		"2026-10-20 08:30:00",
		"2026-10-20T08:30",
		"2026-10-20 08:30",
		"2026-10-20",
	} {
		if v, err := parseTime(&s); err != nil || v == nil {
			t.Fatalf("应能解析 %q：%v %v", s, v, err)
		}
	}
	bad := "20/10/2026"
	if _, err := parseTime(&bad); err == nil {
		t.Fatalf("非法时间 %q 应报错", bad)
	}
}

func TestCoverJSONText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "[]"},
		{"   ", "[]"},
		{"null", "[]"},
		{`{"a":1}`, "[]"},
		{"not-json", "[]"},
		{`["a.jpg"]`, `["a.jpg"]`},
	}
	for _, tc := range cases {
		if got := jsonText(json.RawMessage(tc.in)); got != tc.want {
			t.Fatalf("jsonText(%q)=%q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestCoverRawJSON(t *testing.T) {
	if got := string(rawJSON("")); got != "[]" {
		t.Fatalf("空串应回退 []，实际 %q", got)
	}
	if got := string(rawJSON("   ")); got != "[]" {
		t.Fatalf("空白应回退 []，实际 %q", got)
	}
	if got := string(rawJSON("not-json")); got != "[]" {
		t.Fatalf("非法 JSON 应回退 []，实际 %q", got)
	}
	if got := string(rawJSON(`["a.jpg"]`)); got != `["a.jpg"]` {
		t.Fatalf("合法 JSON 应原样返回，实际 %q", got)
	}
}

// ---- 菜单种子：幂等 / 补齐缺失 / 查询失败 ----

func TestCoverSeedIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	rows := sqlmock.NewRows([]string{"id", "code"}).
		AddRow(int64(1), "patrol:list").
		AddRow(int64(2), "patrol:edit").
		AddRow(int64(3), "patrol:delete")
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(rows)

	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 失败: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSeedOnStartupInsertsMissing(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "patrol:list"))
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
}

func TestCoverSeedQueryError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))

	if err := (module{}).Seed(db); err == nil {
		t.Fatal("期望报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
