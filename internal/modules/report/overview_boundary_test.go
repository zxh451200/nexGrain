package report

import (
	"errors"
	"net/http"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/gorm"
)

// 全部子查询失败都应整体 500，不静默零值。逐个分支覆盖。

func expectOverview500(t *testing.T, db *gorm.DB) {
	t.Helper()
	w := getOverview(t, newOverviewEngine(db))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d 期望 500 (%s)", w.Code, w.Body.String())
	}
}

func TestOverviewBaseCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `base`")).WillReturnError(errors.New("boom"))
	expectOverview500(t, db)
}

func TestOverviewDeviceCountError(t *testing.T) {
	db, mock := mockDB(t)
	expectCount(t, mock, "SELECT count(*) FROM `base`", 1)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `device`")).WillReturnError(errors.New("boom"))
	expectOverview500(t, db)
}

func TestOverviewOnlineCountError(t *testing.T) {
	db, mock := mockDB(t)
	expectCount(t, mock, "SELECT count(*) FROM `base`", 1)
	expectCount(t, mock, "SELECT count(*) FROM `device`", 2)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `device` WHERE status = ?")).WillReturnError(errors.New("boom"))
	expectOverview500(t, db)
}

func TestOverviewAlarmCountError(t *testing.T) {
	db, mock := mockDB(t)
	expectCount(t, mock, "SELECT count(*) FROM `base`", 1)
	expectCount(t, mock, "SELECT count(*) FROM `device`", 2)
	expectCount(t, mock, "SELECT count(*) FROM `device` WHERE status = ?", 1)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `alarm` WHERE created_at >= ? AND created_at < ?")).WillReturnError(errors.New("boom"))
	expectOverview500(t, db)
}

func TestOverviewLevelScanError(t *testing.T) {
	db, mock := mockDB(t)
	expectCount(t, mock, "SELECT count(*) FROM `base`", 1)
	expectCount(t, mock, "SELECT count(*) FROM `device`", 2)
	expectCount(t, mock, "SELECT count(*) FROM `device` WHERE status = ?", 1)
	expectCount(t, mock, "SELECT count(*) FROM `alarm` WHERE created_at >= ? AND created_at < ?", 0)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT level, COUNT(*) AS cnt FROM `alarm`")).WillReturnError(errors.New("boom"))
	expectOverview500(t, db)
}

func TestOverviewAvgError(t *testing.T) {
	db, mock := mockDB(t)
	expectOverviewHead(t, mock, 1, 2, 1, 0, sqlmock.NewRows([]string{"level", "cnt"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(SUM(quantity), 0) FROM `stock`")).
		WillReturnRows(sqlmock.NewRows([]string{"COALESCE(SUM(quantity), 0)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AVG(value) AS avg FROM `graincond`")).WillReturnError(errors.New("boom"))
	expectOverview500(t, db)
}

func TestOverviewLevelsMapped(t *testing.T) {
	db, mock := mockDB(t)
	levels := sqlmock.NewRows([]string{"level", "cnt"}).
		AddRow("low", 1).
		AddRow("medium", 2).
		AddRow("high", 3).
		AddRow("critical", 4)
	expectOverviewHead(t, mock, 1, 2, 1, 10, levels)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(SUM(quantity), 0) FROM `stock`")).
		WillReturnRows(sqlmock.NewRows([]string{"COALESCE(SUM(quantity), 0)"}).AddRow(500))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AVG(value) AS avg FROM `graincond`")).
		WillReturnRows(sqlmock.NewRows([]string{"avg"}).AddRow(22.5))

	w := getOverview(t, newOverviewEngine(db))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	got := decodeOverview(t, w)
	want := map[string]int64{"low": 1, "medium": 2, "high": 3, "critical": 4}
	for k, v := range want {
		if got.Data.AlarmsByLevel[k] != v {
			t.Fatalf("level %s=%d，期望 %d", k, got.Data.AlarmsByLevel[k], v)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
