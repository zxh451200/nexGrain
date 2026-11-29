// Package safety 的隐患排查台账单测：列表 / 登记 / 状态机（含幂等与非法流转）、
// 三个 handler 用例与路由注册门禁。沿用同包既有 sqlmock（mockDB）与租户中间件（tenantMW）。
package safety

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// coverHazardColumns 是 safety_hazard 表全部列（与 Hazard 模型一致）。
var coverHazardColumns = []string{"id", "created_at", "updated_at", "tenant_id", "safety_id", "title", "hazard_type", "level", "location", "description", "measure", "owner", "due_at", "status", "found_at"}

func hazardRowSet(status string) *sqlmock.Rows {
	created := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(coverHazardColumns).
		AddRow(int64(9201), created, created, int64(1), int64(7001), "粉尘未清理", "粉尘防爆", "high", "1号筒仓", "粉尘堆积", "立即清扫", "alice", created, status, created)
}

func newHazardEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/safeties/:id/hazards", h.HazardList)
	g.POST("/safeties/:id/hazards", h.HazardCreate)
	g.POST("/safeties/:id/hazards/:hid/status", h.HazardStatus)
	return e
}

// ---- service：ListHazards ----

func TestListHazards(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE safety_id = ?")).
		WillReturnRows(hazardRowSet(hazardOpen))
	rows, err := NewService(db).ListHazards(context.Background(), idgen.ID(7001))
	if err != nil {
		t.Fatalf("ListHazards 出错: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("ListHazards 行数=%d，期望 1", len(rows))
	}
	got := rows[0]
	if got.SafetyID != idgen.ID(7001) || got.Title != "粉尘未清理" || got.HazardType != "粉尘防爆" || got.Status != hazardOpen {
		t.Fatalf("ListHazards 结果不符: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListHazardsEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE safety_id = ?")).
		WillReturnRows(sqlmock.NewRows(coverHazardColumns))
	rows, err := NewService(db).ListHazards(context.Background(), idgen.ID(7009))
	if err != nil {
		t.Fatalf("ListHazards 出错: %v", err)
	}
	if rows == nil || len(rows) != 0 {
		t.Fatalf("期望空非 nil 切片，实际 %#v", rows)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListHazardsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE safety_id = ?")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ListHazards(context.Background(), idgen.ID(7001)); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- service：CreateHazard ----

func TestCreateHazard(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety_hazard`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	v, err := NewService(db).CreateHazard(tenant.With(context.Background(), 1), idgen.ID(7001),
		HazardForm{Title: " 粉尘未清理 ", HazardType: " 粉尘防爆 ", Owner: " alice "})
	if err != nil {
		t.Fatalf("CreateHazard 出错: %v", err)
	}
	if v == nil || v.Title != "粉尘未清理" || v.HazardType != "粉尘防爆" || v.Owner != "alice" ||
		v.Status != hazardOpen || v.SafetyID != idgen.ID(7001) || v.ID == 0 {
		t.Fatalf("CreateHazard 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCreateHazardMissingTitle(t *testing.T) {
	db, _ := mockDB(t)
	if _, err := NewService(db).CreateHazard(context.Background(), idgen.ID(7001), HazardForm{Title: "   "}); err == nil {
		t.Fatal("缺 title 应报错")
	}
}

func TestCreateHazardBadDueAt(t *testing.T) {
	db, _ := mockDB(t)
	bad := "2026/10/18"
	if _, err := NewService(db).CreateHazard(context.Background(), idgen.ID(7001), HazardForm{Title: "隐患", DueAt: &bad}); err == nil {
		t.Fatal("整改期限格式非法应报错")
	}
}

// ---- service：SetHazardStatus ----

func TestSetHazardStatusRectify(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).
		WillReturnRows(hazardRowSet(hazardOpen))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety_hazard`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).SetHazardStatus(context.Background(), idgen.ID(7001), idgen.ID(9201), hazardRectified)
	if err != nil {
		t.Fatalf("SetHazardStatus 出错: %v", err)
	}
	if v == nil || v.Status != hazardRectified {
		t.Fatalf("状态不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSetHazardStatusIllegal(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).
		WillReturnRows(hazardRowSet(hazardOpen))
	_, err := NewService(db).SetHazardStatus(context.Background(), idgen.ID(7001), idgen.ID(9201), hazardVerified)
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSetHazardStatusIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).
		WillReturnRows(hazardRowSet(hazardRectified))
	v, err := NewService(db).SetHazardStatus(context.Background(), idgen.ID(7001), idgen.ID(9201), hazardRectified)
	if err != nil {
		t.Fatalf("同状态应幂等成功: %v", err)
	}
	if v == nil || v.Status != hazardRectified {
		t.Fatalf("状态不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- handler ----

func TestHandlerHazardList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE safety_id = ?")).
		WillReturnRows(hazardRowSet(hazardOpen))
	w := doJSON(t, newHazardEngine(db), http.MethodGet, "/api/v1/safeties/7001/hazards", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Items []HazardView `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || len(body.Data.Items) != 1 || body.Data.Items[0].Title != "粉尘未清理" {
		t.Fatalf("响应不符: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerHazardListBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newHazardEngine(db), http.MethodGet, "/api/v1/safeties/abc/hazards", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestHandlerHazardCreate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety_hazard`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/7001/hazards",
		`{"title":"粉尘未清理","hazardType":"粉尘防爆","level":"high","location":"1号筒仓","owner":"alice"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerHazardCreateMissingTitle(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/7001/hazards", `{"hazardType":"粉尘防爆"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerHazardStatus(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).
		WillReturnRows(hazardRowSet(hazardOpen))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety_hazard`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/7001/hazards/9201/status", `{"status":"rectified"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerHazardStatusBadHid(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/7001/hazards/abc/status", `{"status":"rectified"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

// ---- 路由注册门禁 ----

func TestHazardRoutesRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{}) // 不 panic 即通过
	found := map[string]bool{}
	for _, r := range e.Routes() {
		found[r.Method+" "+r.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/safeties/:id/hazards",
		"POST /api/v1/safeties/:id/hazards",
		"POST /api/v1/safeties/:id/hazards/:hid/status",
	} {
		if !found[want] {
			t.Fatalf("路由未注册: %s", want)
		}
	}
}
