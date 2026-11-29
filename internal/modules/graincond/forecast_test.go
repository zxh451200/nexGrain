package graincond

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func newForecastEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/grainconds/forecast", NewHandler(NewService(db)).Forecast)
	return e
}

func getForecast(e *gin.Engine, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/grainconds/forecast"+query, nil))
	return w
}

// TestForecastServiceTrendRisksAndCondensation 服务层：升温 / 增湿 / 升 CO2 序列应给出上升趋势、
// 预测期末霉变风险与结露风险，并生成处置建议。
func TestForecastServiceTrendRisksAndCondensation(t *testing.T) {
	db, mock := mockDB(t)
	at := func(h int) time.Time { return time.Date(2026, 10, 18, h, 0, 0, 0, time.UTC) }
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "t", "1号仓", "temperature", 22.0, "℃", at(8), at(8), at(8)).
			AddRow(2, 1, "t", "1号仓", "temperature", 23.0, "℃", at(9), at(9), at(9)).
			AddRow(3, 1, "t", "1号仓", "temperature", 24.0, "℃", at(10), at(10), at(10)).
			AddRow(4, 1, "h", "1号仓", "humidity", 88.0, "%", at(8), at(8), at(8)).
			AddRow(5, 1, "h", "1号仓", "humidity", 90.0, "%", at(9), at(9), at(9)).
			AddRow(6, 1, "h", "1号仓", "humidity", 92.0, "%", at(10), at(10), at(10)).
			AddRow(7, 1, "m", "1号仓", "moisture", 13.5, "%", at(8), at(8), at(8)).
			AddRow(8, 1, "m", "1号仓", "moisture", 13.8, "%", at(9), at(9), at(9)).
			AddRow(9, 1, "m", "1号仓", "moisture", 14.1, "%", at(10), at(10), at(10)).
			AddRow(10, 1, "c", "1号仓", "co2", 900.0, "ppm", at(8), at(8), at(8)).
			AddRow(11, 1, "c", "1号仓", "co2", 1000.0, "ppm", at(9), at(9), at(9)).
			AddRow(12, 1, "c", "1号仓", "co2", 1100.0, "ppm", at(10), at(10), at(10)),
		seriesMaxLimit)

	resp, err := NewService(db).Forecast(context.Background(), ForecastQuery{Horizon: 2, Step: time.Hour})
	if err != nil {
		t.Fatalf("Forecast: %v", err)
	}
	if resp.Horizon != 2 || resp.Step != "1h0m0s" {
		t.Fatalf("horizon/step: %d/%s", resp.Horizon, resp.Step)
	}
	if len(resp.Series) != 4 {
		t.Fatalf("series 数=%d 期望 4", len(resp.Series))
	}
	var tempSeries *ForecastSeries
	for i := range resp.Series {
		if resp.Series[i].Metric == "temperature" {
			tempSeries = &resp.Series[i]
		}
	}
	if tempSeries == nil || tempSeries.Trend != "rising" || len(tempSeries.Predicted) != 2 {
		t.Fatalf("temperature 预测: %+v", tempSeries)
	}
	if tempSeries.Predicted[0].Value != 25 || tempSeries.Predicted[1].Value != 26 {
		t.Fatalf("temperature 预测值: %+v", tempSeries.Predicted)
	}
	if resp.Risks.Mold.Level == "" || resp.Risks.Pest.Level == "" {
		t.Fatalf("霉变/虫害风险应被打分: %+v", resp.Risks)
	}
	if resp.Condensation == nil {
		t.Fatal("同时有粮温与仓湿时应给出结露预测")
	}
	if len(resp.Advice) == 0 {
		t.Fatal("应给出处置建议")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestForecastServiceNoData 无数据：series 为空数组、无结露、仍有兜底建议。
func TestForecastServiceNoData(t *testing.T) {
	db, mock := mockDB(t)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()),
		seriesMaxLimit)

	resp, err := NewService(db).Forecast(context.Background(), ForecastQuery{Horizon: 3, Step: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Series == nil || len(resp.Series) != 0 {
		t.Fatalf("空结果 series 不应为 null 且应为空: %+v", resp.Series)
	}
	if resp.Condensation != nil {
		t.Fatal("无数据不应给出结露预测")
	}
	if len(resp.Advice) != 1 {
		t.Fatalf("兜底建议: %+v", resp.Advice)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestForecastHandlerDefaults 缺省参数（horizon=6 / step=1h / days=0）取到数据返回 200。
func TestForecastHandlerDefaults(t *testing.T) {
	db, mock := mockDB(t)
	at := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "t", "1号仓", "temperature", 22.0, "℃", at, at, at),
		seriesMaxLimit)

	w := getForecast(newForecastEngine(db), "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d 期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestForecastHandlerFiltersAndStep 显式 warehouse+metric+step 生效（下推为查询条件）。
func TestForecastHandlerFiltersAndStep(t *testing.T) {
	db, mock := mockDB(t)
	at := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL AND warehouse = ? AND metric = ? ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "t", "1号仓", "temperature", 22.0, "℃", at, at, at),
		"1号仓", "temperature", seriesMaxLimit)

	w := getForecast(newForecastEngine(db), "?warehouse=1号仓&metric=temperature&horizon=12&step=30m&days=120")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d 期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestForecastHandlerBadParams 非法参数返回 400 且不查库（未声明任何 sqlmock 期望）。
func TestForecastHandlerBadParams(t *testing.T) {
	db, _ := mockDB(t)
	e := newForecastEngine(db)
	cases := map[string]string{
		"horizon 为 0": "?horizon=0",
		"horizon 超上限": "?horizon=99",
		"horizon 非数字": "?horizon=abc",
		"step 为 0":    "?step=0s",
		"step 超上限":    "?step=25h",
		"step 非法":     "?step=5x",
		"days 为负":     "?days=-1",
		"days 非数字":    "?days=abc",
		"days 超上限":    "?days=99999",
	}
	for name, q := range cases {
		if w := getForecast(e, q); w.Code != http.StatusBadRequest {
			t.Errorf("%s: code=%d 期望 400 (%s)", name, w.Code, w.Body.String())
		}
	}
}
