package report

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
)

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

func newOverviewEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/api/v1/reports/overview", NewHandler(NewService(db)).Overview)
	return e
}

type overviewResp struct {
	Code int      `json:"code"`
	Data Overview `json:"data"`
}

func getOverview(t *testing.T, e *gin.Engine) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/reports/overview", nil))
	return w
}

func decodeOverview(t *testing.T, w *httptest.ResponseRecorder) overviewResp {
	t.Helper()
	var got overviewResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	return got
}

func countRows(v int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"count(*)"}).AddRow(v)
}

// expectCount 声明一条计数的期望查询（前缀匹配）。
func expectCount(t *testing.T, mock sqlmock.Sqlmock, sql string, v int64) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(sql)).WillReturnRows(countRows(v))
}

// expectOverviewHead 声明前 5 条子查询（base 计数 → device 计数 → 在线 device → 今日 alarm 计数 → 按 level 分组）。
func expectOverviewHead(t *testing.T, mock sqlmock.Sqlmock, warehouses, devices, online, alarmsToday int64, levels *sqlmock.Rows) {
	t.Helper()
	expectCount(t, mock, "SELECT count(*) FROM `base`", warehouses)
	expectCount(t, mock, "SELECT count(*) FROM `device`", devices)
	expectCount(t, mock, "SELECT count(*) FROM `device` WHERE status = ?", online)
	expectCount(t, mock, "SELECT count(*) FROM `alarm` WHERE created_at >= ? AND created_at < ?", alarmsToday)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT level, COUNT(*) AS cnt FROM `alarm` WHERE created_at >= ? AND created_at < ? GROUP BY `level`")).WillReturnRows(levels)
}

// TestOverviewZeroDB 全零库：计数为 0、无报警分组、平均粮温为 null。
func TestOverviewZeroDB(t *testing.T) {
	db, mock := mockDB(t)
	expectOverviewHead(t, mock, 0, 0, 0, 0, sqlmock.NewRows([]string{"level", "cnt"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(SUM(quantity), 0) FROM `stock`")).
		WillReturnRows(sqlmock.NewRows([]string{"COALESCE(SUM(quantity), 0)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AVG(value) AS avg FROM `graincond`")).
		WillReturnRows(sqlmock.NewRows([]string{"avg"}).AddRow(nil))

	w := getOverview(t, newOverviewEngine(db))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeOverview(t, w)
	if got.Code != 0 {
		t.Fatalf("业务 code=%d, 期望 0", got.Code)
	}
	if got.Data.Warehouses != 0 || got.Data.Devices != 0 || got.Data.OnlineDevices != 0 || got.Data.AlarmsToday != 0 || got.Data.StockTotal != 0 {
		t.Fatalf("全零库=%+v", got.Data)
	}
	if got.Data.AvgGrainTemp != nil {
		t.Fatalf("无温度命中应返回 null，实际 %v", *got.Data.AvgGrainTemp)
	}
	for _, l := range overviewLevels {
		if got.Data.AlarmsByLevel[l] != 0 {
			t.Fatalf("level %s 应 0，实际 %d", l, got.Data.AlarmsByLevel[l])
		}
	}
	if len(got.Data.AlarmsByLevel) != len(overviewLevels) {
		t.Fatalf("alarmsByLevel 应固定四档，实际 %v", got.Data.AlarmsByLevel)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestOverviewTypical 有数据典型库：计数、按 level 分组（白名单外取值不臆造映射）、库存合计、平均粮温。
func TestOverviewTypical(t *testing.T) {
	db, mock := mockDB(t)
	levels := sqlmock.NewRows([]string{"level", "cnt"}).
		AddRow("danger", 2). // 白名单外，忽略
		AddRow("high", 1)
	expectOverviewHead(t, mock, 6, 30, 26, 4, levels)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(SUM(quantity), 0) FROM `stock`")).
		WillReturnRows(sqlmock.NewRows([]string{"COALESCE(SUM(quantity), 0)"}).AddRow(26870))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AVG(value) AS avg FROM `graincond`")).
		WillReturnRows(sqlmock.NewRows([]string{"avg"}).AddRow(25.1))

	w := getOverview(t, newOverviewEngine(db))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeOverview(t, w)
	if got.Data.Warehouses != 6 || got.Data.Devices != 30 || got.Data.OnlineDevices != 26 || got.Data.AlarmsToday != 4 {
		t.Fatalf("计数=%+v", got.Data)
	}
	if got.Data.StockTotal != 26870 {
		t.Fatalf("stockTotal=%v, 期望 26870", got.Data.StockTotal)
	}
	if got.Data.AvgGrainTemp == nil || *got.Data.AvgGrainTemp != 25.1 {
		t.Fatalf("avgGrainTemp=%v, 期望 25.1", got.Data.AvgGrainTemp)
	}
	if got.Data.AlarmsByLevel["high"] != 1 || got.Data.AlarmsByLevel["low"] != 0 ||
		got.Data.AlarmsByLevel["medium"] != 0 || got.Data.AlarmsByLevel["critical"] != 0 {
		t.Fatalf("alarmsByLevel=%v", got.Data.AlarmsByLevel)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestOverviewSubqueryError 任一子查询失败整体返回 500，不静默零值。
func TestOverviewSubqueryError(t *testing.T) {
	db, mock := mockDB(t)
	expectOverviewHead(t, mock, 6, 30, 26, 4, sqlmock.NewRows([]string{"level", "cnt"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(SUM(quantity), 0) FROM `stock`")).
		WillReturnError(errors.New("boom"))

	w := getOverview(t, newOverviewEngine(db))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d, 期望 500 (%s)", w.Code, w.Body.String())
	}
	if got := decodeOverview(t, w); got.Code != http.StatusInternalServerError || got.Data.Warehouses != 0 {
		t.Fatalf("错误响应=%+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径 /reports/overview 与既有 /reports/:id
// 不冲突（gin 重复/冲突注册会在注册时 panic），提前到测试期暴露。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
