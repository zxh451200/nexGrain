package edoc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 edoc 尚未覆盖的落库路径：SealRow.TableName、Append（首版 / 串接上一版 / 查询失败 /
// 写入失败）与 Verify / VerifyChain 的版本不连续分支。纯测试，未改动生产代码。

var edocT0 = time.Date(2026, 10, 18, 10, 0, 0, 0, time.UTC)

func newEdocMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("打开 gorm 失败: %v", err)
	}
	return db, mock
}

func initEdocIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func edocCtx() context.Context { return tenant.With(context.Background(), 1) }

func sealRowCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "module", "doc_key", "version", "content_hash", "prev_hash"}
}

func TestCoverSealRowTableName(t *testing.T) {
	if got := (SealRow{}).TableName(); got != "biz_doc_seal" {
		t.Fatalf("表名=%q，期望 biz_doc_seal", got)
	}
}

func TestCoverNextCustomHasher(t *testing.T) {
	h := func(data []byte) string { return "H:" + string(data) }
	first := Next(nil, []byte("v1"), h)
	if first.Hash != "H:v1" || first.Version != 1 || first.Prev != "" {
		t.Fatalf("首版异常: %+v", first)
	}
	second := Next(&first, []byte("v2"), h)
	if second.Version != 2 || second.Prev != "H:v1" {
		t.Fatalf("次版异常: %+v", second)
	}
}

func TestCoverVerifyVersionGap(t *testing.T) {
	seals := []Seal{{Hash: "a", Prev: "", Version: 1}, {Hash: "b", Prev: "a", Version: 3}}
	if Verify(seals) {
		t.Fatal("版本不连续应判不通过")
	}
	if VerifyChain(seals, [][]byte{[]byte("a"), []byte("b")}, nil) {
		t.Fatal("版本不连续应判不通过（VerifyChain）")
	}
}

func TestCoverAppendFirstVersion(t *testing.T) {
	initEdocIDGen(t)
	db, mock := newEdocMockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `biz_doc_seal`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `biz_doc_seal`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	s, err := Append(edocCtx(), db, "quality", "1", []byte("v1"), nil)
	if err != nil {
		t.Fatalf("Append 出错: %v", err)
	}
	if s.Version != 1 || s.Prev != "" || s.Hash == "" {
		t.Fatalf("首版 Seal 异常: %+v", s)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverAppendChainsPrev(t *testing.T) {
	initEdocIDGen(t)
	db, mock := newEdocMockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `biz_doc_seal`").WillReturnRows(
		sqlmock.NewRows(sealRowCols()).AddRow(int64(9), edocT0, edocT0, int64(1), "quality", "1", 3, "prevhash", "p0"))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `biz_doc_seal`").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectCommit()

	s, err := Append(edocCtx(), db, "quality", "1", []byte("v4"), nil)
	if err != nil {
		t.Fatalf("Append 出错: %v", err)
	}
	if s.Version != 4 || s.Prev != "prevhash" {
		t.Fatalf("串接异常: %+v", s)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverAppendQueryError(t *testing.T) {
	db, mock := newEdocMockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `biz_doc_seal`").WillReturnError(errors.New("boom"))

	if _, err := Append(edocCtx(), db, "quality", "1", []byte("v1"), nil); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverAppendCreateError(t *testing.T) {
	initEdocIDGen(t)
	db, mock := newEdocMockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `biz_doc_seal`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `biz_doc_seal`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := Append(edocCtx(), db, "quality", "1", []byte("v1"), nil); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
