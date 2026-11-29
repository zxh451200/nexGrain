package patrol

import (
	"errors"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/gorm"
)

// 本文件补齐 patrol service 的 get 失败早返回与事务内写失败分支，以及 HTTP 层 finish 的非法 id 分支。
// 纯测试：未改动任何生产代码，复用同包既有 sqlmock + httptest 风格。

// TestExtraServiceStartGetError Start 在任务不存在 / 查询失败时直接返回错误。
func TestExtraServiceStartGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	if _, err := NewService(db).Start(ctx(), 7); err == nil {
		t.Fatal("任务不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestExtraServiceFinishGetError Finish 在任务不存在时直接返回错误。
func TestExtraServiceFinishGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	if _, err := NewService(db).Finish(ctx(), 7, FinishForm{}); err == nil {
		t.Fatal("任务不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestExtraServiceReportGetError Report 在任务不存在时直接返回错误。
func TestExtraServiceReportGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnError(gorm.ErrRecordNotFound)

	if _, err := NewService(db).Report(ctx(), 7, ItemForm{Point: "x"}); err == nil {
		t.Fatal("任务不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestExtraServiceSaveUpdateError 修改分支：UPDATE 失败时向上返回错误。
func TestExtraServiceSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Save(ctx(), 101, Form{Warehouse: "x"}); err == nil {
		t.Fatal("更新失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestExtraServiceFinishItemCreateError 事务内检查项 INSERT 失败：整体回滚并返回错误。
func TestExtraServiceFinishItemCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()

	if _, err := NewService(db).Finish(ctx(), 101, FinishForm{
		Findings: "x",
		Items:    []ItemForm{{Point: "仓房外观", Item: "仓顶无破损"}},
	}); err == nil {
		t.Fatal("检查项写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestExtraHandlerFinishBadID finish 收到非法 id 时直接 400，不进入业务层。
func TestExtraHandlerFinishBadID(t *testing.T) {
	w := postJSON(testEngine(t, nil), "/patrols/abc/finish", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}
