package graincond

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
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

func graincondCols() []string {
	return []string{"id", "tenant_id", "name", "warehouse", "metric", "value", "unit", "collected_at", "created_at", "updated_at"}
}

type seriesPointDTO struct {
	At    string  `json:"at"`
	Value float64 `json:"value"`
}

type seriesGroupDTO struct {
	Metric string           `json:"metric"`
	Unit   string           `json:"unit"`
	Points []seriesPointDTO `json:"points"`
}

type seriesResp struct {
	Code int `json:"code"`
	Data struct {
		Start  string           `json:"start"`
		End    string           `json:"end"`
		Series []seriesGroupDTO `json:"series"`
	} `json:"data"`
}

func newSeriesEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/api/v1/grainconds/series", NewHandler(NewService(db)).Series)
	return e
}

func getSeries(e *gin.Engine, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/grainconds/series"+query, nil))
	return w
}

func decodeSeries(t *testing.T, w *httptest.ResponseRecorder) seriesResp {
	t.Helper()
	var got seriesResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	return got
}

// expectSeries 声明一条期望查询：sql 用前缀匹配（LIMIT 值是占位符，由 args 断言）。
func expectSeries(t *testing.T, mock sqlmock.Sqlmock, sql string, rows *sqlmock.Rows, args ...driver.Value) {
	t.Helper()
	q := mock.ExpectQuery(regexp.QuoteMeta(sql))
	if len(args) > 0 {
		q = q.WithArgs(args...)
	}
	q.WillReturnRows(rows)
}

// TestSeriesGroupsAndOrdersByTime 正常分组：按 metric 分组、组内时间升序、单位透传、start/end 取数据跨度。
func TestSeriesGroupsAndOrdersByTime(t *testing.T) {
	db, mock := mockDB(t)
	at := func(h int) time.Time { return time.Date(2026, 10, 18, h, 0, 0, 0, time.UTC) }
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "1号仓-温度", "1号仓", "temperature", 22.5, "℃", at(8), at(8), at(8)).
			AddRow(2, 1, "1号仓-湿度", "1号仓", "humidity", 63.0, "%", at(8), at(8), at(8)).
			AddRow(3, 1, "1号仓-温度", "1号仓", "temperature", 23.1, "℃", at(9), at(9), at(9)),
		seriesDefaultLimit)

	w := getSeries(newSeriesEngine(db), "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeSeries(t, w)
	if got.Code != 0 {
		t.Fatalf("业务 code=%d, 期望 0", got.Code)
	}
	if len(got.Data.Series) != 2 {
		t.Fatalf("series 数=%d, 期望 2 (%s)", len(got.Data.Series), w.Body.String())
	}
	// 组按 metric 字典序：humidity 在前，temperature 在后。
	if got.Data.Series[0].Metric != "humidity" || got.Data.Series[1].Metric != "temperature" {
		t.Fatalf("分组顺序=%v", []string{got.Data.Series[0].Metric, got.Data.Series[1].Metric})
	}
	temp := got.Data.Series[1]
	if temp.Unit != "℃" || len(temp.Points) != 2 {
		t.Fatalf("temperature 组=%+v", temp)
	}
	if temp.Points[0].Value != 22.5 || temp.Points[1].Value != 23.1 {
		t.Fatalf("组内应时间升序: %+v", temp.Points)
	}
	if temp.Points[0].At != "2026-10-18T08:00:00Z" || temp.Points[1].At != "2026-10-18T09:00:00Z" {
		t.Fatalf("at 应为 RFC3339: %+v", temp.Points)
	}
	if got.Data.Start != "2026-10-18T08:00:00Z" || got.Data.End != "2026-10-18T09:00:00Z" {
		t.Fatalf("start/end=%q/%q", got.Data.Start, got.Data.End)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSeriesFiltersByWarehouseAndMetric 按 warehouse + metric 过滤。
func TestSeriesFiltersByWarehouseAndMetric(t *testing.T) {
	db, mock := mockDB(t)
	at := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL AND warehouse = ? AND metric = ? ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "1号仓-温度", "1号仓", "temperature", 22.5, "℃", at, at, at),
		"1号仓", "temperature", seriesDefaultLimit)

	w := getSeries(newSeriesEngine(db), "?warehouse=1号仓&metric=temperature")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeSeries(t, w)
	if len(got.Data.Series) != 1 || got.Data.Series[0].Metric != "temperature" {
		t.Fatalf("series=%+v", got.Data.Series)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSeriesTimeRange from/to 生效（闭区间）。
func TestSeriesTimeRange(t *testing.T) {
	db, mock := mockDB(t)
	at := time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL AND collected_at >= ? AND collected_at <= ? ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "1号仓-温度", "1号仓", "temperature", 23.1, "℃", at, at, at))

	w := getSeries(newSeriesEngine(db), "?from=2026-10-18T08:00:00Z&to=2026-10-18T10:00:00Z")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSeriesLimitAccepted 上限内的大 limit（2000）被接受并下推为查询参数。
func TestSeriesLimitAccepted(t *testing.T) {
	db, mock := mockDB(t)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()),
		seriesMaxLimit)

	w := getSeries(newSeriesEngine(db), "?limit=2000")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSeriesEmptyResult 空结果：series 为空数组（非 null），start/end 为空串。
func TestSeriesEmptyResult(t *testing.T) {
	db, mock := mockDB(t)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()),
		seriesDefaultLimit)

	w := getSeries(newSeriesEngine(db), "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeSeries(t, w)
	if got.Data.Series == nil {
		t.Fatal("series 不应为 null")
	}
	if len(got.Data.Series) != 0 || got.Data.Start != "" || got.Data.End != "" {
		t.Fatalf("空结果=%+v", got.Data)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSeriesBadParams 非法参数（from>to、limit 越界/非法、from 格式错）返回 400 且不查库。
func TestSeriesBadParams(t *testing.T) {
	db, _ := mockDB(t)
	e := newSeriesEngine(db)
	cases := map[string]string{
		"from 晚于 to": "?from=2026-10-18T10:00:00Z&to=2026-10-18T08:00:00Z",
		"limit 为 0":  "?limit=0",
		"limit 为负":   "?limit=-5",
		"limit 超上限":  "?limit=5000",
		"limit 非数字":  "?limit=abc",
		"from 格式非法":  "?from=not-a-time",
	}
	for name, q := range cases {
		if w := getSeries(e, q); w.Code != http.StatusBadRequest {
			t.Errorf("%s: code=%d, 期望 400 (%s)", name, w.Code, w.Body.String())
		}
	}
}
