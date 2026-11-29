package pesticide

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

	"nextgrain--git/core"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// coverLedgerColumns 是 pesticide_ledger 表全部列（与 Ledger 模型一致）。
var coverLedgerColumns = []string{"id", "created_at", "updated_at", "tenant_id", "pesticide_id", "name", "batch_no", "from_state", "to_state", "action", "submitter", "reviewer", "approved", "occurred_at"}

func ledgerRowSet() *sqlmock.Rows {
	created := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(coverLedgerColumns).
		AddRow(int64(9101), created, created, int64(1), int64(8001), "磷化铝", "B-001", "in_stock", "issued", "issue", "alice", "bob", true, created)
}

// TestListLedger 正常查询：按 occurred_at/id 升序返回台账，字段映射正确。
func TestListLedger(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide_ledger` WHERE pesticide_id = ? ORDER BY occurred_at ASC, id ASC")).
		WillReturnRows(ledgerRowSet())
	rows, err := NewService(db).ListLedger(tenant.With(context.Background(), 1), idgen.ID(8001))
	if err != nil {
		t.Fatalf("ListLedger 出错: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("ListLedger 行数=%d，期望 1", len(rows))
	}
	got := rows[0]
	if got.PesticideID != idgen.ID(8001) || got.FromState != "in_stock" || got.ToState != "issued" || got.Action != "issue" || !got.Approved {
		t.Fatalf("ListLedger 结果不符: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListLedgerEmpty 无记录：返回空切片（非 nil），保证接口输出 []。
func TestListLedgerEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide_ledger` WHERE pesticide_id = ?")).WillReturnRows(sqlmock.NewRows(coverLedgerColumns))
	rows, err := NewService(db).ListLedger(tenant.With(context.Background(), 1), idgen.ID(8009))
	if err != nil {
		t.Fatalf("ListLedger 出错: %v", err)
	}
	if rows == nil || len(rows) != 0 {
		t.Fatalf("期望空非 nil 切片，实际 %#v", rows)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListLedgerError 查询出错时向外返回错误。
func TestListLedgerError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide_ledger` WHERE pesticide_id = ?")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ListLedger(tenant.With(context.Background(), 1), idgen.ID(8001)); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerLedger GET /pesticides/:id/ledger：只读，返回 {"items":[...]}。
func TestHandlerLedger(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `pesticide_ledger` WHERE pesticide_id = ?")).WillReturnRows(ledgerRowSet())
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides/8001/ledger", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Items []LedgerView `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || len(body.Data.Items) != 1 || body.Data.Items[0].Action != "issue" || body.Data.Items[0].ToState != "issued" {
		t.Fatalf("响应不符: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerLedgerBadID 非法 ID：400，不查库。
func TestHandlerLedgerBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newPesticideEngine(db), http.MethodGet, "/api/v1/pesticides/abc/ledger", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

// TestLedgerRouteRegistered 路由注册门禁：module.Register 后台账只读路由存在且不 panic。
func TestLedgerRouteRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
	found := false
	for _, r := range e.Routes() {
		if r.Method == http.MethodGet && r.Path == "/api/v1/pesticides/:id/ledger" {
			found = true
		}
	}
	if !found {
		t.Fatal("GET /api/v1/pesticides/:id/ledger 未注册")
	}
}
