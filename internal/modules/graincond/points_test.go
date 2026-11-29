package graincond

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"nextgrain--git/internal/x/driver"
	"nextgrain--git/internal/x/point"
)

// devicePointCols 是 device_point 表的列（与 point.Point 模型一致）。
func devicePointCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "device_code", "zone", "warehouse", "point_type", "unit", "protocol", "address", "value_range", "sample_interval", "alarm_high", "enabled"}
}

// devicePointRows 造两行测点：一行 Modbus（启用）、一行 MQTT（停用）。
func devicePointRows() *sqlmock.Rows {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(devicePointCols()).
		AddRow(int64(1), created, created, int64(1), "TC-1", "库区", "1号仓", "temperature", "℃", "ModbusTCP", "ip=10.0.0.1;reg=0x0000", "-40~125", "5m", 25.0, true).
		AddRow(int64(2), created, created, int64(1), "GQ-1", "库区", "1号仓", "co2", "ppm", "MQTT", "qc/1/co2", "0~5000", "1m", nil, false)
}

// TestDriverPointsLoadsEnabled 只取启用测点，按 device_code 升序。
func TestDriverPointsLoadsEnabled(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(sqlmock.NewRows(devicePointCols()).
		AddRow(int64(1), time.Now(), time.Now(), int64(1), "TC-1", "库区", "1号仓", "temperature", "℃", "ModbusTCP", "ip=10.0.0.1;reg=0x0000", "-40~125", "5m", 25.0, true))

	rows, err := NewService(db).DriverPoints(context.Background())
	if err != nil {
		t.Fatalf("DriverPoints 出错: %v", err)
	}
	if len(rows) != 1 || rows[0].DeviceCode != "TC-1" || rows[0].ValueRange != "-40~125" {
		t.Fatalf("装载结果不符: %+v", rows)
	}
	if got := rows[0].DriverPoint(); got.Code != "TC-1" || got.Metric != "temperature" || got.Addr != "ip=10.0.0.1;reg=0x0000" {
		t.Fatalf("驱动寻址映射不符: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDriverPointCounts 按驱动聚合可用测点数（GB28181/空协议不计数）。
func TestDriverPointCounts(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(devicePointRows())

	counts, err := NewService(db).DriverPointCounts(context.Background())
	if err != nil {
		t.Fatalf("DriverPointCounts 出错: %v", err)
	}
	if counts["modbus"] != 1 {
		t.Fatalf("期望 modbus=1，实际 %+v", counts)
	}
	if _, ok := counts["mqtt"]; ok {
		t.Fatalf("停用的 MQTT 测点不应计数: %+v", counts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestPickCollectorSimulator 缺省与显式 simulator 都不查库（NewService(nil) 不会空指针）。
func TestPickCollectorSimulator(t *testing.T) {
	h := NewHandler(NewService(nil))
	for _, name := range []string{"", "  ", "simulator"} {
		col, err := h.pickCollector(context.Background(), strings.TrimSpace(name))
		if err != nil {
			t.Fatalf("name=%q 不应报错: %v", name, err)
		}
		if col.Name() != "simulator" {
			t.Fatalf("name=%q 应返回模拟器，实际 %q", name, col.Name())
		}
	}
}

// TestPickCollectorNoPoints 无可用测点时返回 400（中文提示引导去设备点表导入）。
func TestPickCollectorNoPoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(sqlmock.NewRows(devicePointCols()))

	_, err := NewHandler(NewService(db)).pickCollector(context.Background(), "modbus")
	if err == nil {
		t.Fatal("无测点应报错")
	}
	if !strings.Contains(err.Error(), "没有可用测点") || !strings.Contains(err.Error(), "设备点表") {
		t.Fatalf("错误信息应引导导入点表，实际 %q", err.Error())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestPickCollectorWithPoints 有归属测点时返回带测点的驱动采集器（协议不匹配的测点被剔除）。
func TestPickCollectorWithPoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(devicePointRows())

	col, err := NewHandler(NewService(db)).pickCollector(context.Background(), "modbus")
	if err != nil {
		t.Fatalf("应选出 modbus 采集器: %v", err)
	}
	if col.Name() != "modbus" {
		t.Fatalf("采集器名不符: %q", col.Name())
	}
	dc, ok := col.(DriverCollector)
	if !ok {
		t.Fatalf("应返回 DriverCollector，实际 %T", col)
	}
	if len(dc.points) != 1 || dc.points[0].Code != "TC-1" {
		t.Fatalf("应只装载归属 modbus 的启用测点，实际 %+v", dc.points)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestNewCollectorWithPointsRegistered 携带点表的构造器对已注册驱动生效、未知驱动报错。
func TestNewCollectorWithPointsRegistered(t *testing.T) {
	name := driver.Names()[0]
	pts := []driver.Point{{Code: "P1", Metric: "temperature", Addr: "x"}}
	col, err := NewCollectorWithPoints(name, pts)
	if err != nil {
		t.Fatalf("NewCollectorWithPoints 出错: %v", err)
	}
	if dc, ok := col.(DriverCollector); !ok || len(dc.points) != 1 {
		t.Fatalf("应携带测点，实际 %T %+v", col, col)
	}
	if _, err := NewCollectorWithPoints("nope", pts); err == nil {
		t.Fatal("未知采集器应报错")
	}
	if _, err := NewCollectorWithPoints("", pts); err != nil {
		t.Fatalf("空名字应回落模拟器: %v", err)
	}
}

// TestCollectorsEndpoint 枚举接口新增 pointCounts（来自设备点表）。
func TestCollectorsEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(devicePointRows())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grainconds/collectors", nil)
	NewHandler(NewService(db)).Collectors(c)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d：%s", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Collectors  []string       `json:"collectors"`
			PointCounts map[string]int `json:"pointCounts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v（%s）", err, w.Body.String())
	}
	if len(body.Data.Collectors) == 0 || body.Data.Collectors[0] != "simulator" {
		t.Fatalf("collectors 应以 simulator 打头，实际 %+v", body.Data.Collectors)
	}
	if body.Data.PointCounts["modbus"] != 1 {
		t.Fatalf("pointCounts 不符: %+v", body.Data.PointCounts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestPointTableNameKeepsDeviceOwnership 表名归属 device_point（点表由 device 模块持久化）。
func TestPointTableNameKeepsDeviceOwnership(t *testing.T) {
	if (point.Point{}).TableName() != "device_point" {
		t.Fatal("点表应落在 device_point")
	}
}
