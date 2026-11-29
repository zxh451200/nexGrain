package device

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

	"nextgrain--git/core"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/point"
	"nextgrain--git/pkg/idgen"
)

// pointColumns 是 device_point 表的列（与 point.Point 模型字段顺序一致）。
var pointColumns = []string{"id", "created_at", "updated_at", "tenant_id", "device_code", "zone", "warehouse", "point_type", "unit", "protocol", "address", "value_range", "sample_interval", "alarm_high", "enabled"}

func pointRows() *sqlmock.Rows {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(pointColumns).
		AddRow(int64(1790000000000000001), created, created, int64(1), "TC-01-A-01", "青岛库区", "1号仓", "temperature", "℃", "RS485", "slave=1;reg=0x0000", "-40~125", "5m", 25.0, true).
		AddRow(int64(1790000000000000002), created, created, int64(1), "GS-01-CO2", "青岛库区", "1号仓", "co2", "ppm", "ModbusTCP", "ip=192.168.1.11;reg=0x0002", "0~5000", "1m", nil, false)
}

// pointRowTC1 只造一行 device_code=TC-1 的已有点表，供导入「更新分支」断言用。
func pointRowTC1() *sqlmock.Rows {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(pointColumns).
		AddRow(int64(1790000000000000001), created, created, int64(1), "TC-1", "库区", "1号仓", "temperature", "℃", "RS485", "reg=1", "-40~125", "5m", 25.0, true)
}

// doJSON 构造 gin 测试上下文并直接调用 handler（不经过完整路由与鉴权）。
func doJSON(method, target, body string, h gin.HandlerFunc) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h(c)
	return w
}

// TestPointRoutesRegisterWithoutConflict 路由注册门禁：/devices/points* 与 /devices/:id 共存不 panic。
func TestPointRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// TestToPointView 模型 -> 视图：range / interval 列名回填成模板口径的字段名。
func TestToPointView(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m := &point.Point{DeviceCode: "TC-1", Zone: "库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "reg=1", ValueRange: "-40~125", Interval: "5m", Enabled: true, AlarmHigh: ptrFloat(25)}
	m.ID = idgen.ID(1790000000000000001)
	m.CreatedAt, m.UpdatedAt = created, created
	v := toPointView(m)
	if v.DeviceCode != "TC-1" || v.Range != "-40~125" || v.Interval != "5m" || !v.Enabled {
		t.Fatalf("视图映射不符: %+v", v)
	}
	if v.AlarmHigh == nil || *v.AlarmHigh != 25 || v.ID != m.ID || !v.CreatedAt.Equal(created) {
		t.Fatalf("标量字段映射不符: %+v", v)
	}
}

func ptrFloat(v float64) *float64 { return &v }

// TestListPoints 无筛选：count + 按 device_code 升序分页。
func TestListPoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `device_point`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(2)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` ORDER BY device_code ASC LIMIT ?")).WillReturnRows(pointRows())

	list, total, err := NewService(db).ListPoints(context.Background(), PointQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListPoints 出错: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("期望 total=2、len=2，实际 total=%d len=%d", total, len(list))
	}
	if list[0].DeviceCode != "TC-01-A-01" || list[1].AlarmHigh != nil {
		t.Fatalf("结果不符: %+v", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListPointsFilters 关键字 + 库区 / 仓房 / 协议筛选全部拼进 WHERE。
func TestListPointsFilters(t *testing.T) {
	db, mock := mockDB(t)
	where := " WHERE ((device_code LIKE ? OR warehouse LIKE ? OR address LIKE ?)) AND zone = ? AND warehouse = ? AND protocol = ?"
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `device_point`"+where)).
		WithArgs("%50\\%off%", "%50\\%off%", "%50\\%off%", "库区", "1号仓", "RS485").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point`" + where)).WillReturnRows(sqlmock.NewRows(pointColumns))

	_, total, err := NewService(db).ListPoints(context.Background(), PointQuery{
		Keyword: "50%off", Zone: "库区", Warehouse: "1号仓", Protocol: "RS485", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListPoints 出错: %v", err)
	}
	if total != 0 {
		t.Fatalf("期望 total=0，实际 %d", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestExportPoints 导出不分页，按 device_code 升序取全量。
func TestExportPoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE warehouse = ? ORDER BY device_code ASC")).
		WithArgs("1号仓").WillReturnRows(pointRows())
	rows, err := NewService(db).ExportPoints(context.Background(), PointQuery{Warehouse: "1号仓"})
	if err != nil || len(rows) != 2 {
		t.Fatalf("ExportPoints 出错: %v len=%d", err, len(rows))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestImportPointsUpdateAndCreate 已存在编码走更新、新编码走新增，同一事务提交。
func TestImportPointsUpdateAndCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("初始化 idgen 失败: %v", err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE device_code IN (?,?)")).
		WithArgs("TC-1", "NEW-1").WillReturnRows(pointRowTC1())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `device_point` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `device_point`")).WillReturnResult(sqlmock.NewResult(124, 1))
	mock.ExpectCommit()

	ctx := tenant.With(context.Background(), idgen.ID(1))
	rows := []point.Point{
		{DeviceCode: "TC-1", PointType: "temperature", Protocol: "RS485", Address: "reg=9", Enabled: true},
		{DeviceCode: "NEW-1", PointType: "co2", Protocol: "MQTT", Address: "qc/1", Enabled: true},
	}
	created, updated, err := NewService(db).ImportPoints(ctx, rows)
	if err != nil {
		t.Fatalf("ImportPoints 出错: %v", err)
	}
	if created != 1 || updated != 1 {
		t.Fatalf("期望 created=1 updated=1，实际 created=%d updated=%d", created, updated)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDeletePoints 批量删除。
func TestDeletePoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `device_point` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).DeletePoints(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("DeletePoints 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestNormalizeForms 校验必填、文件内去重、去空白与「未传 enabled 视为启用」。
func TestNormalizeForms(t *testing.T) {
	ok, err := normalizeForms([]pointForm{{DeviceCode: " TC-1 ", PointType: " temperature ", Unit: "℃"}})
	if err != nil {
		t.Fatalf("应通过校验: %v", err)
	}
	if len(ok) != 1 || ok[0].DeviceCode != "TC-1" || ok[0].PointType != "temperature" || !ok[0].Enabled {
		t.Fatalf("归一化不符: %+v", ok)
	}
	disabled := false
	if got, err := normalizeForms([]pointForm{{DeviceCode: "A", PointType: "co2", Enabled: &disabled}}); err != nil || got[0].Enabled {
		t.Fatalf("显式 enabled=false 应保留: err=%v got=%+v", err, got)
	}
	cases := []struct {
		name  string
		forms []pointForm
		want  string
	}{
		{name: "空列表", forms: nil, want: "点表为空"},
		{name: "缺 device_code", forms: []pointForm{{PointType: "co2"}}, want: "device_code 不能为空"},
		{name: "缺 point_type", forms: []pointForm{{DeviceCode: "A"}}, want: "point_type 不能为空"},
		{name: "编码重复", forms: []pointForm{{DeviceCode: "A", PointType: "co2"}, {DeviceCode: "A", PointType: "ph3"}}, want: "重复"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := normalizeForms(tc.forms)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望错误含 %q，实际 %v", tc.want, err)
			}
		})
	}
}

// TestImportPointsHandlerCSV 走 CSV 文本导入：命中更新分支并返回计数。
func TestImportPointsHandlerCSV(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE device_code IN (?)")).
		WithArgs("TC-1").WillReturnRows(pointRowTC1())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `device_point` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	csv := "device_code,point_type,unit,protocol,address,range,interval,alarm_high\nTC-1,temperature,℃,RS485,reg=9,-40~125,5m,26\n"
	body, _ := json.Marshal(gin.H{"csv": csv})
	h := NewHandler(NewService(db))
	w := doJSON(http.MethodPost, "/api/v1/devices/points/import", string(body), h.ImportPoints)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d：%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "\"updated\":1") {
		t.Fatalf("响应应含 updated:1，实际 %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestImportPointsHandlerBadCSV 非法 CSV 返回 400，且不触碰数据库。
func TestImportPointsHandlerBadCSV(t *testing.T) {
	db, mock := mockDB(t)
	body, _ := json.Marshal(gin.H{"csv": "zone,warehouse\n1号仓,1号仓\n"})
	h := NewHandler(NewService(db))
	w := doJSON(http.MethodPost, "/api/v1/devices/points/import", string(body), h.ImportPoints)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %d：%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "表头缺少必填列") {
		t.Fatalf("应回显校验原因，实际 %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestPointTemplate 模板下载：CSV 附件、含 BOM、表头与示例行齐全。
func TestPointTemplate(t *testing.T) {
	h := NewHandler(NewService(nil))
	w := doJSON(http.MethodGet, "/api/v1/devices/points/template", "", h.PointTemplate)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("Content-Type 不符: %q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "device-points-template.csv") {
		t.Fatalf("Content-Disposition 不符: %q", cd)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "\xEF\xBB\xBF") {
		t.Fatal("CSV 应带 UTF-8 BOM 便于 Excel 识别中文")
	}
	if !strings.Contains(body, strings.Join(point.CSVHeader, ",")) {
		t.Fatalf("模板应含表头，实际 %q", body)
	}
	if !strings.Contains(body, "TC-01-A-01") {
		t.Fatal("模板应含示例行")
	}
}

// TestPointExportHandler 导出：按筛选取全量并输出 CSV 附件。
func TestPointExportHandler(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` ORDER BY device_code ASC")).WillReturnRows(pointRows())
	h := NewHandler(NewService(db))
	w := doJSON(http.MethodGet, "/api/v1/devices/points/export", "", h.ExportPoints)
	if w.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d：%s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "TC-01-A-01") || !strings.Contains(body, "GS-01-CO2") {
		t.Fatalf("导出应含两行点表，实际 %q", body)
	}
	if !strings.Contains(body, "25") {
		t.Fatalf("导出应含 alarm_high 值，实际 %q", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDeletePointsHandler 缺 ids 参数返回 400。
func TestDeletePointsHandler(t *testing.T) {
	h := NewHandler(NewService(nil))
	w := doJSON(http.MethodDelete, "/api/v1/devices/points", "", h.DeletePoints)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %d", w.Code)
	}
}
