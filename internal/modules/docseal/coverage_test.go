package docseal

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 docseal 尚未覆盖的分支：台账列表的 DB 错误（500）、链条查询的 DB 错误，
// 以及模块菜单种子的幂等 / 补齐缺失 / 查询失败（sqlmock）。纯测试，未改动生产代码。
// 复用同包既有 newMockDB + newTestRouter + doReq 风格。

func initDocsealIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func TestCoverDocsealListHandlerError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnError(errors.New("boom"))

	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/docseals", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("DB 失败应 500，实际 %d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDocsealChainServiceError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnError(errors.New("boom"))

	if _, err := NewService(db).Chain(context.Background(), "quality", "1"); err == nil {
		t.Fatal("DB 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDocsealChainHandlerNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(sqlmock.NewRows([]string{"id", "module", "doc_key", "version"}))

	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/docseals/chain?module=quality&docKey=1", ""); w.Code != http.StatusNotFound {
		t.Fatalf("无留痕应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDocsealSeedIdempotent(t *testing.T) {
	initDocsealIDGen(t)
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(
		sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "docseal:list"))

	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 失败: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDocsealSeedOnStartupInsertsMissing(t *testing.T) {
	initDocsealIDGen(t)
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(sqlmock.NewRows([]string{"id", "code"}))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDocsealSeedQueryError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))

	if err := (module{}).Seed(db); err == nil {
		t.Fatal("期望报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
