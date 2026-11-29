package base

import (
	"context"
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

// baseColumns 是 base 表的列（与 Base 模型一致）。
var baseColumns = []string{"id", "created_at", "updated_at", "tenant_id", "name", "zone", "grain_type", "capacity", "status", "kqdm", "cfdm", "ajdh", "hwdm", "xzqh", "jd", "wd", "cflx", "cfzt"}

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

func baseRows() *sqlmock.Rows {
	created := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	return sqlmock.NewRows(baseColumns).
		AddRow(int64(1790000000000000001), created, created, int64(1), "一号库", "A区", "小麦", 1000.0, "enabled",
			"91110000MA0123456X001", "91110000MA0123456X0010001", "AJ01", "HW01", "110105", 116.397128, 39.916527, "平房仓", nil)
}

func strPtr(s string) *string        { return &s }
func timePtr(t time.Time) *time.Time { return &t }
func f64Ptr(f float64) *float64      { return &f }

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
		{name: "普通字符串", in: "库房", want: "%库房%"},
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
	m := &Base{}
	m.Name = "旧名"
	m.Status = "旧状态"
	f := Form{
		Name: "  一号库  ", Zone: "\tA区\n", GrainType: " 小麦 ", Capacity: 1234.5, Status: " enabled ",
		Kqdm: "  91110000MA0123456X001 ", Cfdm: " 91110000MA0123456X0010001 ", Ajdh: " AJ01 ",
		Hwdm: " HW01 ", Xzqh: " 110105 ", Jd: f64Ptr(116.397128), Wd: f64Ptr(39.916527),
		Cflx: " 平房仓 ", Cfzt: " 在用 ",
	}
	if err := f.apply(m); err != nil {
		t.Fatalf("apply 不应报错: %v", err)
	}
	if m.Name != "一号库" {
		t.Fatalf("Name 应去空白，实际 %q", m.Name)
	}
	if m.Zone != "A区" {
		t.Fatalf("Zone 应去空白，实际 %q", m.Zone)
	}
	if m.GrainType != "小麦" {
		t.Fatalf("GrainType 应去空白，实际 %q", m.GrainType)
	}
	if m.Status != "enabled" {
		t.Fatalf("Status 应去空白，实际 %q", m.Status)
	}
	if m.Capacity != 1234.5 {
		t.Fatalf("Capacity 应原样写入，实际 %v", m.Capacity)
	}
	if m.Kqdm != "91110000MA0123456X001" || m.Cfdm != "91110000MA0123456X0010001" ||
		m.Ajdh != "AJ01" || m.Hwdm != "HW01" || m.Xzqh != "110105" || m.Cflx != "平房仓" || m.Cfzt != "在用" {
		t.Fatalf("编码字段应去空白后写入，实际 %+v", m)
	}
	if m.Jd == nil || *m.Jd != 116.397128 || m.Wd == nil || *m.Wd != 39.916527 {
		t.Fatalf("经纬度应原样写入，实际 jd=%v wd=%v", m.Jd, m.Wd)
	}

	// 空表单应把字符串字段覆盖为空。
	empty := Form{}
	if err := empty.apply(m); err != nil {
		t.Fatalf("apply 空表单不应报错: %v", err)
	}
	if m.Name != "" || m.Zone != "" || m.GrainType != "" || m.Status != "" || m.Capacity != 0 ||
		m.Kqdm != "" || m.Cfdm != "" || m.Ajdh != "" || m.Hwdm != "" || m.Xzqh != "" || m.Cflx != "" || m.Cfzt != "" ||
		m.Jd != nil || m.Wd != nil {
		t.Fatalf("空表单应覆盖为空，实际 %+v", m)
	}
}

// TestSetStatusIllegal 非法状态在查库之前即被拒绝，因此 NewService(nil) 不会触发空指针。
func TestSetStatusIllegal(t *testing.T) {
	svc := NewService(nil)
	cases := []string{"", "pending", "ENABLED", " enabled", "enable", "null"}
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
			if !strings.Contains(err.Error(), "非法的库房状态") {
				t.Fatalf("错误信息应含“非法的库房状态”，实际 %q", err.Error())
			}
		})
	}
}

// TestSetStatusValid 合法状态路径：先按 id 查询，再 Save 更新，返回新状态。
func TestSetStatusValid(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000001)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE id = ?")).WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `base` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).SetStatus(context.Background(), id, "disabled")
	if err != nil {
		t.Fatalf("SetStatus 出错: %v", err)
	}
	if v == nil || v.Status != "disabled" {
		t.Fatalf("期望状态 disabled，实际 %+v", v)
	}
	if v.ID != id || v.Name != "一号库" || v.Capacity != 1000.0 {
		t.Fatalf("其余字段应回填，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGet 命中：返回映射后的 View。
func TestGet(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000001)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE id = ?")).WillReturnRows(baseRows())

	v, err := NewService(db).Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.ID != id || v.Name != "一号库" || v.GrainType != "小麦" || v.Status != "enabled" {
		t.Fatalf("Get 结果不符，实际 %+v", v)
	}
	if v.Kqdm != "91110000MA0123456X001" || v.Cfdm != "91110000MA0123456X0010001" ||
		v.Ajdh != "AJ01" || v.Hwdm != "HW01" || v.Xzqh != "110105" || v.Cflx != "平房仓" {
		t.Fatalf("编码字段映射不符，实际 %+v", v)
	}
	if v.Jd == nil || *v.Jd != 116.397128 || v.Wd == nil || *v.Wd != 39.916527 {
		t.Fatalf("经纬度映射不符，实际 jd=%v wd=%v", v.Jd, v.Wd)
	}
	// 空列（cfzt 为 NULL）应映射成空串，不报错、不臆造取值。
	if v.Cfzt != "" {
		t.Fatalf("空列应为空串，实际 %q", v.Cfzt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGetNotFound 未命中：gorm 返回 ErrRecordNotFound，被映射成 404 业务错误。
func TestGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(baseColumns))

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
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `base`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` ORDER BY id DESC")).WillReturnRows(baseRows())

	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("期望 total=1、len=1，实际 total=%d len=%d", total, len(list))
	}
	if list[0].Name != "一号库" {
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
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `base` WHERE (name LIKE ? OR zone LIKE ? OR grain_type LIKE ? OR status LIKE ?)")).
		WithArgs(likeArgVal, likeArgVal, likeArgVal, likeArgVal).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE (name LIKE ? OR zone LIKE ? OR grain_type LIKE ? OR status LIKE ?)")).
		WillReturnRows(sqlmock.NewRows(baseColumns))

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
	id := idgen.ID(1790000000000000001)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE id = ?")).WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `base` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(context.Background(), id, Form{Name: " 二号库 ", Status: " disabled "})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v == nil || v.Name != "二号库" || v.Status != "disabled" {
		t.Fatalf("Save 结果不符，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveCreate 新增记录：id 为 0 走 Create 分支（需已初始化雪花 ID）。
func TestSaveCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("初始化 idgen 失败: %v", err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `base`")).WillReturnResult(sqlmock.NewResult(123, 1))
	mock.ExpectCommit()

	ctx := tenant.With(context.Background(), idgen.ID(1))
	v, err := NewService(db).Save(ctx, 0, Form{Name: "新库", Status: "enabled"})
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v == nil || v.Name != "新库" || v.ID == 0 {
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
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `base` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveWithCodes 修改时写入新增的编码与地理字段：先查询、再 Save 更新，返回值带回新字段。
func TestSaveWithCodes(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1790000000000000001)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `base` WHERE id = ?")).WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `base` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	f := Form{
		Name: "一号库", Status: "enabled",
		Kqdm: "  91110000MA0123456X009 ", Cfdm: " 91110000MA0123456X0090007 ", Ajdh: " AJ02 ",
		Hwdm: " HW02 ", Xzqh: " 110106 ", Jd: f64Ptr(116.407526), Wd: f64Ptr(39.904030),
		Cflx: " 浅圆仓 ", Cfzt: " 空仓 ",
	}
	v, err := NewService(db).Save(context.Background(), id, f)
	if err != nil {
		t.Fatalf("Save 出错: %v", err)
	}
	if v == nil || v.Kqdm != "91110000MA0123456X009" || v.Cfdm != "91110000MA0123456X0090007" ||
		v.Ajdh != "AJ02" || v.Hwdm != "HW02" || v.Xzqh != "110106" || v.Cflx != "浅圆仓" || v.Cfzt != "空仓" {
		t.Fatalf("Save 编码字段不符，实际 %+v", v)
	}
	if v.Jd == nil || *v.Jd != 116.407526 || v.Wd == nil || *v.Wd != 39.904030 {
		t.Fatalf("Save 经纬度不符，实际 jd=%v wd=%v", v.Jd, v.Wd)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
