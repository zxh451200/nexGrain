package control

import (
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

func quote(s string) string { return regexp.QuoteMeta(s) }

func assertStatus(t *testing.T, err error, status int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望 %d 错误，实际 nil", status)
	}
	var re *response.Error
	if !errors.As(err, &re) || re.Status != status {
		t.Fatalf("err=%v, 期望状态码 %d", err, status)
	}
}

// ---- get / Get ----

func TestGetFound(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000001)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))

	v, err := NewService(db).Get(tenantCtx(), id)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.ID != id || v.Action != "ventilate" || v.Status != "pending" || v.DecidedAt != nil {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(controlCols))
	v, err := NewService(db).Get(tenantCtx(), idgen.ID(999))
	if v != nil {
		t.Fatalf("未命中应返回 nil，实际 %+v", v)
	}
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).WillReturnError(errStub)
	if _, err := NewService(db).Get(tenantCtx(), idgen.ID(1)); err == nil {
		t.Fatal("查询报错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- List ----

func TestListNoFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control` ORDER BY id DESC")).
		WillReturnRows(controlRow(101, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "issued", "hold", timePtr(testTime)))

	list, total, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Status != "issued" || list[0].DecidedAt == nil {
		t.Fatalf("list=%+v total=%d", list, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	cond := "(name LIKE ? OR kind LIKE ? OR warehouse LIKE ? OR action LIKE ? OR status LIKE ? OR decision LIKE ?)"
	mock.ExpectQuery(quote("SELECT count(*) FROM `control` WHERE "+cond)).
		WithArgs("%50\\%off%", "%50\\%off%", "%50\\%off%", "%50\\%off%", "%50\\%off%", "%50\\%off%").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE " + cond)).
		WillReturnRows(sqlmock.NewRows(controlCols))

	_, total, err := NewService(db).List(tenantCtx(), ListQuery{Keyword: "50%off", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 0 {
		t.Fatalf("total=%d, 期望 0", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control` WHERE action = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE action = ? ORDER BY id DESC")).
		WillReturnRows(controlRow(101, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))

	list, _, err := NewService(db).List(tenantCtx(), ListQuery{Filters: map[string]any{"action": "ventilate"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if len(list) != 1 || list[0].Action != "ventilate" {
		t.Fatalf("list=%+v", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control`")).WillReturnError(errStub)
	if _, _, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control` ORDER BY id DESC")).WillReturnError(errStub)
	if _, _, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("明细查询失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Save ----

func TestSaveCreate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `control`")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), 0, Form{Name: " 1号仓通风 ", Kind: " ventilation ", Warehouse: " 1号平房仓 ", Action: " ventilate ", Status: " pending ", Decision: " hold "})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.ID == 0 || v.Name != "1号仓通风" || v.Action != "ventilate" || v.Status != "pending" || v.Decision != "hold" {
		t.Fatalf("Save 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveCreateWithDecidedAt(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `control`")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), 0, Form{Name: "1号仓通风", DecidedAt: strPtr(" 2026-05-01 08:00:00 ")})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.DecidedAt == nil || !v.DecidedAt.UTC().Equal(testTime) {
		t.Fatalf("decidedAt 应解析为 %v，实际 %v", testTime, v.DecidedAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveInvalidDecidedAt(t *testing.T) {
	db, mock := mockDB(t)
	_, err := NewService(db).Save(tenantCtx(), 0, Form{Name: "1号仓通风", DecidedAt: strPtr("2026/05/01")})
	assertStatus(t, err, 400)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `control`")).WillReturnError(errStub)
	if _, err := NewService(db).Save(tenantCtx(), 0, Form{Name: "x"}); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000002)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), id, Form{Name: "2号仓通风", Action: "aerate"})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.ID != id || v.Name != "2号仓通风" || v.Action != "aerate" {
		t.Fatalf("Save 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(controlCols))
	_, err := NewService(db).Save(tenantCtx(), idgen.ID(999), Form{Name: "x"})
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000003)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnError(errStub)
	if _, err := NewService(db).Save(tenantCtx(), id, Form{Name: "2号仓通风"}); err == nil {
		t.Fatal("更新失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Delete ----

func TestDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `control` WHERE id IN")).
		WithArgs(int64(1), int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestDeleteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `control` WHERE id IN")).WillReturnError(errStub)
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1}); err == nil {
		t.Fatal("删除失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Issue（下发：P0/P1 仅登记，状态流转到 issued）----

func TestIssueOK(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(7101)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectBegin()
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(quote("INSERT INTO `control_task`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Issue(tenantCtx(), id, false)
	if err != nil {
		t.Fatalf("Issue 出错: %v", err)
	}
	if v.Status != "issued" || v.DecidedAt == nil {
		t.Fatalf("下发后应置 issued 并写 decided_at: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestIssueGassingSafeAction(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(7102)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "熏蒸", "fumigation", "1号平房仓", "hold", "pending", "hold", nil))
	mock.ExpectBegin()
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(quote("INSERT INTO `control_task`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Issue(tenantCtx(), id, true)
	if err != nil {
		t.Fatalf("熏蒸期间非危险动作应放行: %v", err)
	}
	if v.Status != "issued" {
		t.Fatalf("应置 issued: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestIssueInterlocked(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(7103)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))

	_, err := NewService(db).Issue(tenantCtx(), id, true)
	assertStatus(t, err, 400)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestIssueNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(controlCols))
	_, err := NewService(db).Issue(tenantCtx(), idgen.ID(7104), false)
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestIssueSaveError(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(7105)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectBegin()
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnError(errStub)
	mock.ExpectRollback()
	if _, err := NewService(db).Issue(tenantCtx(), id, false); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
