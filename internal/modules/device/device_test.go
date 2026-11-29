package device

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// deviceColumns 是 device 表的列（与 Device 模型一致）。
var deviceColumns = []string{"id", "created_at", "updated_at", "tenant_id", "name", "kind", "model", "protocol", "location", "status"}

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实数据库，也未挂租户 scope 插件）。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func deviceRows() *sqlmock.Rows {
	created := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	return sqlmock.NewRows(deviceColumns).
		AddRow(int64(1790000000000000002), created, created, int64(1), "测温仪-01", "sensor", "M-100", "modbus", "1 号仓", "online")
}

func strPtr(s string) *string        { return &s }
func timePtr(t time.Time) *time.Time { return &t }

// TestParseTime 覆盖各布局、空串 / nil 边界与非法格式。
func TestParseTime(t *testing.T) {
	cases := []struct {
		name    string
		in      *string
		want    *time.Time
		wantErr bool
	}{
		{name: "nil 指针返回 nil", in: nil, want: nil},
		{name: "空串返回 nil", in: strPtr(""), want: nil},
		{name: "纯空白返回 nil", in: strPtr("   "), want: nil},
		{name: "RFC3339", in: strPtr("2024-01-02T03:04:05Z"), want: timePtr(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))},
		{name: "RFC3339 带纳秒", in: strPtr("2024-01-02T03:04:05.123456789Z"), want: timePtr(time.Date(2024, 1, 2, 3, 4, 5, 123456789, time.UTC))},
		{name: "RFC3339 带时区偏移", in: strPtr("2024-01-02T03:04:05+08:00"), want: timePtr(time.Date(2024, 1, 1, 19, 4, 5, 0, time.UTC))},
		{name: "T 分隔秒", in: strPtr("2024-01-02T15:04:05"), want: timePtr(time.Date(2024, 1, 2, 15, 4, 5, 0, time.UTC))},
		{name: "空格分隔秒", in: strPtr("2024-01-02 15:04:05"), want: timePtr(time.Date(2024, 1, 2, 15, 4, 5, 0, time.UTC))},
		{name: "T 分隔分", in: strPtr("2024-01-02T15:04"), want: timePtr(time.Date(2024, 1, 2, 15, 4, 0, 0, time.UTC))},
		{name: "空格分隔分", in: strPtr("2024-01-02 15:04"), want: timePtr(time.Date(2024, 1, 2, 15, 4, 0, 0, time.UTC))},
		{name: "仅日期", in: strPtr("2024-01-02"), want: timePtr(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC))},
		{name: "首尾空白会被裁剪", in: strPtr("  2024-01-02  "), want: timePtr(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC))},
		{name: "非法-斜杠日期", in: strPtr("2024/01/02"), wantErr: true},
		{name: "非法-乱码", in: strPtr("not-a-time"), wantErr: true},
		{name: "非法-月份越界", in: strPtr("2024-13-02"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTime(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if tc.want == nil {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", *got)
				}
				return
			}
			if got == nil || !got.UTC().Equal(tc.want.UTC()) {
				t.Fatalf("期望 %v，实际 %v", tc.want, got)
			}
		})
	}
}

// TestLikeArg 覆盖 \ % _ 转义与前后包裹 %。
func TestLikeArg(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "普通字符串", in: "测温仪", want: "%测温仪%"},
		{name: "含百分号", in: "a%b", want: `%a\%b%`},
		{name: "含下划线", in: "a_b", want: `%a\_b%`},
		{name: "含反斜杠", in: `a\b`, want: `%a\\b%`},
		{name: "混合通配符", in: `a%b_c\d`, want: `%a\%b\_c\\d%`},
		{name: "空串", in: "", want: "%%"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := likeArg(tc.in); got != tc.want {
				t.Fatalf("likeArg(%q) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestFormApply 覆盖去空白与字段写入。
func TestFormApply(t *testing.T) {
	m := &Device{}
	m.Name = "旧名"
	m.Status = "旧状态"
	f := Form{
		Name:     "  测温仪-01  ",
		Kind:     " sensor ",
		Model:    "\tM-100\n",
		Protocol: " modbus ",
		Location: " 1 号仓 ",
		Status:   " online ",
	}
	if err := f.apply(m); err != nil {
		t.Fatalf("apply 不应报错: %v", err)
	}
	if m.Name != "测温仪-01" {
		t.Fatalf("Name 应去空白，实际 %q", m.Name)
	}
	if m.Kind != "sensor" {
		t.Fatalf("Kind 应去空白，实际 %q", m.Kind)
	}
	if m.Model != "M-100" {
		t.Fatalf("Model 应去空白，实际 %q", m.Model)
	}
	if m.Protocol != "modbus" {
		t.Fatalf("Protocol 应去空白，实际 %q", m.Protocol)
	}
	if m.Location != "1 号仓" {
		t.Fatalf("Location 应去空白，实际 %q", m.Location)
	}
	if m.Status != "online" {
		t.Fatalf("Status 应去空白，实际 %q", m.Status)
	}

	// 空表单应把字符串字段覆盖为空。
	empty := Form{}
	if err := empty.apply(m); err != nil {
		t.Fatalf("apply 空表单不应报错: %v", err)
	}
	if m.Name != "" || m.Kind != "" || m.Model != "" || m.Protocol != "" || m.Location != "" || m.Status != "" {
		t.Fatalf("空表单应覆盖为空，实际 %+v", m)
	}
}

// TestSetStatusIllegal 非法状态在查库之前即被拒绝，因此 NewService(nil) 不会触发空指针。
func TestSetStatusIllegal(t *testing.T) {
	svc := NewService(nil)
	cases := []string{"", "enabled", "ONLINE", " online", "offline ", "null"}
	for _, s := range cases {
		t.Run(s, func(t *testing.T) {
			v, err := svc.SetStatus(context.Background(), idgen.ID(1), s)
			if err == nil {
				t.Fatalf("状态 %q 应被拒绝", s)
			}
			if v != nil {
				t.Fatalf("非法状态应返回 nil，实际 %+v", v)
			}
			var re *response.Error
			if !errors.As(err, &re) {
				t.Fatalf("期望 *response.Error，实际 %T: %v", err, err)
			}
			if re.Status != 400 {
				t.Fatalf("期望状态码 400，实际 %d", re.Status)
			}
			if !strings.Contains(err.Error(), "非法的设备状态") {
				t.Fatalf("错误信息应含“非法的设备状态”，实际 %q", err.Error())
			}
		})
	}
}

// TestSetStatusValid 合法状态路径：先按 id 查询，再 Save 更新，返回新状态。
func TestSetStatusValid(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000002)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device` WHERE id = ?")).WillReturnRows(deviceRows())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `device` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).SetStatus(context.Background(), id, "offline")
	if err != nil {
		t.Fatalf("SetStatus 出错: %v", err)
	}
	if v == nil || v.Status != "offline" {
		t.Fatalf("期望状态 offline，实际 %+v", v)
	}
	if v.ID != id || v.Name != "测温仪-01" || v.Location != "1 号仓" {
		t.Fatalf("其余字段应回填，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGet 命中：返回映射后的 View。
func TestGet(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000002)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device` WHERE id = ?")).WillReturnRows(deviceRows())

	v, err := NewService(db).Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.ID != id || v.Name != "测温仪-01" || v.Kind != "sensor" || v.Status != "online" {
		t.Fatalf("Get 结果不符，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGetNotFound 未命中：gorm 返回 ErrRecordNotFound，被映射成 404 业务错误。
func TestGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(deviceColumns))

	v, err := NewService(db).Get(context.Background(), idgen.ID(999))
	if err == nil {
		t.Fatal("未命中应返回错误")
	}
	if v != nil {
		t.Fatalf("未命中应返回 nil，实际 %+v", v)
	}
	var re *response.Error
	if !errors.As(err, &re) || re.Status != 404 {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestList 无关键字：count + 分页查询。
func TestList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `device`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device` ORDER BY id DESC")).WillReturnRows(deviceRows())

	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("期望 total=1、len=1，实际 total=%d len=%d", total, len(list))
	}
	if list[0].Name != "测温仪-01" {
		t.Fatalf("列表结果不符，实际 %+v", list[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListKeyword 含关键字：命中 LIKE 条件，且通配符被转义后作为参数传入。
func TestListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	likeArgVal := `%50\%off%`
	cond := "(name LIKE ? OR kind LIKE ? OR model LIKE ? OR protocol LIKE ? OR location LIKE ? OR status LIKE ?)"
	args := make([]driver.Value, 6)
	for i := range args {
		args[i] = likeArgVal
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `device` WHERE " + cond)).
		WithArgs(args...).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device` WHERE " + cond)).
		WillReturnRows(sqlmock.NewRows(deviceColumns))

	_, total, err := NewService(db).List(context.Background(), ListQuery{Keyword: "50%off", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 0 {
		t.Fatalf("期望 total=0，实际 %d", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveUpdate 修改已有记录：先查询，再 Save 更新。
func TestSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000002)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device` WHERE id = ?")).WillReturnRows(deviceRows())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `device` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(context.Background(), id, Form{Name: " 测温仪-02 ", Status: " offline "})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v == nil || v.Name != "测温仪-02" || v.Status != "offline" {
		t.Fatalf("Save 结果不符，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveCreate 新增记录：id 为 0 走 Create 分支（需在 context 里带租户 + 已初始化雪花 ID）。
func TestSaveCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("初始化 idgen 失败: %v", err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `device`")).WillReturnResult(sqlmock.NewResult(124, 1))
	mock.ExpectCommit()

	ctx := tenant.With(context.Background(), idgen.ID(1))
	v, err := NewService(db).Save(ctx, 0, Form{Name: "新设备", Status: "online"})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v == nil || v.Name != "新设备" || v.ID == 0 {
		t.Fatalf("Save 结果不符，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDelete 批量删除：参数为雪花 ID 列表。
func TestDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `device` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
