package quantity

import (
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

func quote(s string) string { return regexp.QuoteMeta(s) }

// ---- get / Get ----

// TestGetFound 命中：按 id 取一条并映射成 View。
func TestGetFound(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000001)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(int64(id), "1号平房仓", 1000, 998, -2, "normal"))

	v, err := NewService(db).Get(tenantCtx(), id)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.ID != id || v.Warehouse != "1号平房仓" || v.BookQty != 1000 || v.Deviation != -2 {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGetNotFound 未命中：ErrRecordNotFound 映射成 404 业务错误。
func TestGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(quantityCols))

	v, err := NewService(db).Get(tenantCtx(), idgen.ID(999))
	if v != nil {
		t.Fatalf("未命中应返回 nil，实际 %+v", v)
	}
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGetDBError 查询本身报错：原样返回错误。
func TestGetDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).WillReturnError(errors.New("boom"))

	if _, err := NewService(db).Get(tenantCtx(), idgen.ID(1)); err == nil {
		t.Fatal("查询报错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- List ----

// TestListNoFilter 无关键字无筛选：count + 分页查询。
func TestListNoFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `quantity` ORDER BY id DESC")).
		WillReturnRows(quantityRow(101, "1号平房仓", 1000, 1000, 0, "normal"))

	list, total, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Warehouse != "1号平房仓" {
		t.Fatalf("list=%+v total=%d", list, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListKeyword 关键字：LIKE 条件且通配符被转义后作为参数传入。
func TestListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	cond := "(warehouse LIKE ? OR status LIKE ?)"
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity` WHERE "+cond)).
		WithArgs("%50\\%off%", "%50\\%off%").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE " + cond)).
		WillReturnRows(sqlmock.NewRows(quantityCols))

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

// TestListFilter 固定列筛选：逐列追加 WHERE 条件。
func TestListFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity` WHERE status = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE status = ? ORDER BY id DESC")).
		WillReturnRows(quantityRow(101, "1号平房仓", 1000, 1000, 0, "abnormal"))

	list, _, err := NewService(db).List(tenantCtx(), ListQuery{Filters: map[string]any{"status": "abnormal"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if len(list) != 1 || list[0].Status != "abnormal" {
		t.Fatalf("list=%+v", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListCountError 计数失败：不静默零值。
func TestListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListFindError 明细查询失败：返回错误。
func TestListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `quantity` ORDER BY id DESC")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("明细查询失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Save ----

// TestSaveCreate 新增：id 为 0 走 Create，字段去空白，雪花 ID 非零。
func TestSaveCreate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `quantity`")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), 0, Form{Warehouse: " 1号平房仓 ", BookQty: 1000, MeasuredQty: 999, Status: " normal "})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.ID == 0 || v.Warehouse != "1号平房仓" || v.Status != "normal" {
		t.Fatalf("Save 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveCreateError 新增落库失败：返回错误。
func TestSaveCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `quantity`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(tenantCtx(), 0, Form{Warehouse: "1号平房仓"}); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveUpdate 修改：先取再存。
func TestSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000002)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(int64(id), "1号平房仓", 1000, 1000, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Save(tenantCtx(), id, Form{Warehouse: "2号平房仓", BookQty: 2000, MeasuredQty: 1998, Status: " abnormal "})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v.ID != id || v.Warehouse != "2号平房仓" || v.BookQty != 2000 || v.Status != "abnormal" {
		t.Fatalf("Save 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveUpdateNotFound 修改不存在的记录：404，且不再落库。
func TestSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(quantityCols))
	_, err := NewService(db).Save(tenantCtx(), idgen.ID(999), Form{Warehouse: "x"})
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveUpdateError 更新落库失败：返回错误。
func TestSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000003)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(int64(id), "1号平房仓", 1000, 1000, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(tenantCtx(), id, Form{Warehouse: "2号平房仓"}); err == nil {
		t.Fatal("更新失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Delete ----

// TestDelete 批量删除：参数为转换后的 int64 列表。
func TestDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `quantity` WHERE id IN")).
		WithArgs(int64(1), int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDeleteError 删除失败：返回错误。
func TestDeleteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `quantity` WHERE id IN")).WillReturnError(errors.New("boom"))
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1}); err == nil {
		t.Fatal("删除失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Check（账实比对回写）----

// TestCheckAbnormal 实测明显少于账面：偏差为负、状态置 abnormal。
func TestCheckAbnormal(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(9101)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(int64(id), "1号平房仓", 1000, 900, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Check(tenantCtx(), id, 0.02)
	if err != nil {
		t.Fatalf("Check 出错: %v", err)
	}
	if v.Deviation != -100 || v.Status != "abnormal" {
		t.Fatalf("疑似擅自动用应判 abnormal: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCheckNormal 偏差在容差内：状态置 normal。
func TestCheckNormal(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(9102)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(int64(id), "1号平房仓", 1000, 1005, 9, "abnormal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Check(tenantCtx(), id, 0.02)
	if err != nil {
		t.Fatalf("Check 出错: %v", err)
	}
	if v.Deviation != 5 || v.Status != "normal" {
		t.Fatalf("容差内应判 normal: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCheckNotFound 记录不存在：404，且不落库。
func TestCheckNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(quantityCols))
	_, err := NewService(db).Check(tenantCtx(), idgen.ID(9103), 0.02)
	assertStatus(t, err, 404)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCheckSaveError 回写失败：返回错误。
func TestCheckSaveError(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(9104)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(int64(id), "1号平房仓", 1000, 900, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Check(tenantCtx(), id, 0.02); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// assertStatus 断言错误是 *response.Error 且状态码匹配。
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
