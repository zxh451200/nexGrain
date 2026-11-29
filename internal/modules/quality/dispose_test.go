package quality

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// TestMain 初始化雪花 ID 生成器（Create 时 BeforeCreate 需要）。
func TestMain(m *testing.M) {
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// ctx 带租户上下文（写库的 BeforeCreate 钩子要求 context 里有 tenant）。
func ctx() context.Context { return tenant.With(context.Background(), 1) }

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

// expectGetQuality 声明一次「按 id 取质检记录」的查询；found=false 时返回空集（触发 ErrRecordNotFound）。
func expectGetQuality(t *testing.T, mock sqlmock.Sqlmock, id idgen.ID, found bool) {
	t.Helper()
	cols := []string{"id", "sample_no", "grain_type", "grade", "result"}
	q := regexp.QuoteMeta("SELECT * FROM `quality` WHERE id = ?")
	if !found {
		mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows(cols))
		return
	}
	mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows(cols).AddRow(int64(id), "S-2026-0001", "小麦", "一等", ""))
}

// TestDisposeDoc_Payload 留痕报文内容：字段与来源一致，且能被解析为 JSON（纯函数，无 DB）。
func TestDisposeDoc_Payload(t *testing.T) {
	m := &Quality{SampleNo: "S-2026-0001", GrainType: "小麦", Grade: "一等", Result: "rejected"}
	m.ID = idgen.ID(9001)

	b, err := disposeDoc(m)
	if err != nil {
		t.Fatalf("disposeDoc 返回错误: %v", err)
	}
	var got DispositionDoc
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("留痕报文无法解析为 JSON: %v (%s)", err, b)
	}
	if got.QualityID != "9001" || got.SampleNo != "S-2026-0001" || got.GrainType != "小麦" ||
		got.Grade != "一等" || got.Disposition != "rejected" {
		t.Fatalf("留痕报文字段与来源不一致: %+v", got)
	}
}

// TestDispose_InvalidDisposition 非法处置取值：在写库前被拒（qualified|degraded|rejected 之外一律非法）。
func TestDispose_InvalidDisposition(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(9101)
	expectGetQuality(t, mock, id, true)

	if _, _, err := NewService(db).Dispose(ctx(), id, "bogus"); err == nil {
		t.Fatal("非法处置取值应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispose_NotFound 记录不存在时返回 not found。
func TestDispose_NotFound(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(9102)
	expectGetQuality(t, mock, id, false)

	if _, _, err := NewService(db).Dispose(ctx(), id, "qualified"); err == nil {
		t.Fatal("记录不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispose_HappyPath 合法处置：写 Result + 落一条质检单摘要（哈希链首环 version=1）+ 写回状态。
func TestDispose_HappyPath(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	id := idgen.ID(9103)
	expectGetQuality(t, mock, id, true)
	// edoc.Append：先查上一版本（无记录 → 首环），再插入一条摘要。
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `quality`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, seal, err := NewService(db).Dispose(ctx(), id, "rejected")
	if err != nil {
		t.Fatalf("合法处置应成功，实际报错: %v", err)
	}
	if v == nil || v.Result != "rejected" {
		t.Fatalf("处置后 result 应为 rejected，实际 %+v", v)
	}
	if seal.Version != 1 || seal.Hash == "" {
		t.Fatalf("首环摘要应为 version=1 且 hash 非空，实际 %+v", seal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：注册不 panic。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
