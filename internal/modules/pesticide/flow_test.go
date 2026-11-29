package pesticide

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/auth"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实数据库，也未挂租户 scope 插件）。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

// expectGetPesticide 声明一次「按 id 取药剂」的查询；found=false 时返回空集（触发 ErrRecordNotFound）。
func expectGetPesticide(t *testing.T, mock sqlmock.Sqlmock, id idgen.ID, action string, found bool) {
	t.Helper()
	cols := []string{"id", "name", "action"}
	q := regexp.QuoteMeta("SELECT * FROM `pesticide` WHERE id = ?")
	if !found {
		mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows(cols))
		return
	}
	mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows(cols).AddRow(int64(id), "磷化铝", action))
}

// TestNext_StateMachine 药剂全生命周期状态机（纯函数，P0 国家强制项）：
// in_stock --issue--> issued；issued --return--> in_stock；issued --scrap--> scrapped；其余组合一律非法。
func TestNext_StateMachine(t *testing.T) {
	cases := []struct {
		name    string
		cur     string
		action  string
		want    string
		wantErr bool
	}{
		{"空状态按在库处理-issue", "", "issue", "issued", false},
		{"在库-issue", "in_stock", "issue", "issued", false},
		{"在库-return非法", "in_stock", "return", "", true},
		{"在库-scrap非法", "in_stock", "scrap", "", true},
		{"已领用-return", "issued", "return", "in_stock", false},
		{"已领用-scrap", "issued", "scrap", "scrapped", false},
		{"已领用-issue非法", "issued", "issue", "", true},
		{"已废弃-任何动作非法", "scrapped", "issue", "", true},
		{"未知动作非法", "in_stock", "bogus", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Next(tc.cur, tc.action)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Next(%q,%q) 期望报错，实际返回 %q", tc.cur, tc.action, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Next(%q,%q) 意外报错: %v", tc.cur, tc.action, err)
			}
			if got != tc.want {
				t.Fatalf("Next(%q,%q)=%q，期望 %q", tc.cur, tc.action, got, tc.want)
			}
		})
	}
}

// TestFlow_InvalidAction 非法流转动作：状态机拒绝，不写库。
func TestFlow_InvalidAction(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1001)
	expectGetPesticide(t, mock, id, "in_stock", true)

	if _, err := NewService(db).Flow(context.Background(), id, "bogus", "", false); err == nil {
		t.Fatal("非法动作应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFlow_ReviewRejected 关键环节双人复核：无登录态（提交人为空）+ 提供复核人 → 必须拒绝，且不写库。
func TestFlow_ReviewRejected(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1002)
	expectGetPesticide(t, mock, id, "in_stock", true)

	if _, err := NewService(db).Flow(context.Background(), id, "issue", "bob", true); err == nil {
		t.Fatal("双人复核未通过（提交人为空）应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFlow_NotFound 记录不存在时返回 not found。
func TestFlow_NotFound(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1003)
	expectGetPesticide(t, mock, id, "", false)

	if _, err := NewService(db).Flow(context.Background(), id, "issue", "", false); err == nil {
		t.Fatal("记录不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFlow_HappyPath_WithClaims 带登录态的双人复核通过路径：in_stock --issue--> issued，
// 提交人（alice，来自 Claims）与复核人（bob）不同且通过，状态推进并写库。
func TestFlow_HappyPath_WithClaims(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(1004)
	expectGetPesticide(t, mock, id, "in_stock", true)
	expectSealAppend(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `pesticide`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	svc := NewService(db)
	gin.SetMode(gin.TestMode)
	e := gin.New()
	var got *View
	var ferr error
	e.POST("/t", func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{Username: "alice"})
		got, ferr = svc.Flow(tenant.With(c.Request.Context(), 1), id, "issue", "bob", true)
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/t", nil))

	if ferr != nil {
		t.Fatalf("双人复核通过应成功，实际报错: %v", ferr)
	}
	if got == nil || got.Action != "issued" {
		t.Fatalf("流转后状态应为 issued，实际 %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态/带参路径注册不 panic（重复/冲突注册会在注册时 panic）。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// expectSealAppend 期望 Flow 事务内的三次写入：edoc 留痕（先查上一版本 → 首环，再插入摘要），
// 随后插入一条 pesticide_ledger 台账；调用方再补 UPDATE pesticide 与 ExpectCommit/ExpectRollback。
// pesticide.Flow 成功流转时会同时落 edoc 防篡改哈希链（197 号留痕）与可查询的流转台账。
func expectSealAppend(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `pesticide_ledger`")).WillReturnResult(sqlmock.NewResult(2, 1))
}
