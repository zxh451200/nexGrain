package alarm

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
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "高温报警", "high", "temperature", 30, "open"))

	v, err := NewService(db).Get(tenantCtx(), id)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.ID != id || v.RuleName != "高温报警" || v.Level != "high" || v.Threshold != 30 {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(alarmCols))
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
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).WillReturnError(errStub)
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
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `alarm` ORDER BY id DESC")).
		WillReturnRows(alarmRow(101, "高温报警", "high", "temperature", 30, "open"))

	list, total, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Status != "open" {
		t.Fatalf("list=%+v total=%d", list, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	cond := "(rule_name LIKE ? OR level LIKE ? OR metric LIKE ? OR status LIKE ?)"
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm` WHERE "+cond)).
		WithArgs("%50\\%off%", "%50\\%off%", "%50\\%off%", "%50\\%off%").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE " + cond)).
		WillReturnRows(sqlmock.NewRows(alarmCols))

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
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm` WHERE level = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE level = ? ORDER BY id DESC")).
		WillReturnRows(alarmRow(101, "高温报警", "high", "temperature", 30, "open"))

	list, _, err := NewService(db).List(tenantCtx(), ListQuery{Filters: map[string]any{"level": "high"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if len(list) != 1 || list[0].Level != "high" {
		t.Fatalf("list=%+v", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm`")).WillReturnError(errStub)
	if _, _, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `alarm` ORDER BY id DESC")).WillReturnError(errStub)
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
	mock.ExpectExec(quote("INSERT INTO `alarm`")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), 0, Form{RuleName: " 高温报警 ", Level: " high ", Metric: " temperature ", Threshold: 30, Status: " open "})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.ID == 0 || v.RuleName != "高温报警" || v.Level != "high" || v.Metric != "temperature" || v.Status != "open" {
		t.Fatalf("Save 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `alarm`")).WillReturnError(errStub)
	if _, err := NewService(db).Save(tenantCtx(), 0, Form{RuleName: "x"}); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000002)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "高温报警", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), id, Form{RuleName: "低温报警", Level: "low", Threshold: 5})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.ID != id || v.RuleName != "低温报警" || v.Threshold != 5 {
		t.Fatalf("Save 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(alarmCols))
	_, err := NewService(db).Save(tenantCtx(), idgen.ID(999), Form{RuleName: "x"})
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000003)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "高温报警", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnError(errStub)
	if _, err := NewService(db).Save(tenantCtx(), id, Form{RuleName: "低温报警"}); err == nil {
		t.Fatal("更新失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Delete ----

func TestDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `alarm` WHERE id IN")).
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
	mock.ExpectExec(quote("DELETE FROM `alarm` WHERE id IN")).WillReturnError(errStub)
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1}); err == nil {
		t.Fatal("删除失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- SetStatus（处置闭环状态流转）----

func TestSetStatusAcked(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8101)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "高温报警", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).SetStatus(tenantCtx(), id, "acked")
	if err != nil {
		t.Fatalf("SetStatus 出错: %v", err)
	}
	if v.Status != "acked" {
		t.Fatalf("状态应推进为 acked，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSetStatusResolved(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8102)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "高温报警", "high", "temperature", 30, "acked"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).SetStatus(tenantCtx(), id, "resolved")
	if err != nil {
		t.Fatalf("SetStatus 出错: %v", err)
	}
	if v.Status != "resolved" {
		t.Fatalf("状态应推进为 resolved，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSetStatusTransitionGuard 处置状态机守卫：只允许逐级推进，跳级与回退一律 400，且不触库。
func TestSetStatusTransitionGuard(t *testing.T) {
	cases := []struct {
		name string
		from string
		to   string
	}{
		{name: "跳级 open→resolved", from: "open", to: "resolved"},
		{name: "回退 acked→open", from: "acked", to: "open"},
		{name: "回退 resolved→acked", from: "resolved", to: "acked"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
				WillReturnRows(alarmRow(8201, "高温报警", "high", "temperature", 30, tc.from))
			_, err := NewService(db).SetStatus(tenantCtx(), idgen.ID(8201), tc.to)
			assertStatus(t, err, 400)
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestSetStatusSameStateIdempotent 同状态推进是幂等的（允许重复提交，写回同值）。
func TestSetStatusSameStateIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(8202, "高温报警", "high", "temperature", 30, "acked"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	v, err := NewService(db).SetStatus(tenantCtx(), idgen.ID(8202), "acked")
	if err != nil || v.Status != "acked" {
		t.Fatalf("同状态应幂等: %+v %v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCheckTransitionEmptyStatusTreatedAsOpen 历史数据状态为空时按 open 处理（open→acked 放行）。
func TestCheckTransitionEmptyStatusTreatedAsOpen(t *testing.T) {
	if err := checkTransition("", "acked"); err != nil {
		t.Fatalf("空状态应视为 open: %v", err)
	}
	if err := checkTransition("", "resolved"); err == nil {
		t.Fatal("空状态跳到 resolved 应被拒绝")
	}
}

func TestSetStatusInvalid(t *testing.T) {
	db, mock := mockDB(t)
	_, err := NewService(db).SetStatus(tenantCtx(), idgen.ID(8103), "bogus")
	assertStatus(t, err, 400)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSetStatusNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(alarmCols))
	_, err := NewService(db).SetStatus(tenantCtx(), idgen.ID(8104), "acked")
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSetStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(8105)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "高温报警", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnError(errStub)
	if _, err := NewService(db).SetStatus(tenantCtx(), id, "acked"); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
