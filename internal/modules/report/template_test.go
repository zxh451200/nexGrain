package report

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/response"
)

// validColumns 是一份合法列定义（字段与口径是占位示例，真实表样内容待甲方提供）。
const validColumns = `[{"key":"variety","title":"品种","type":"string"},{"key":"quantity","title":"数量","type":"number","unit":"t"}]`

func templateCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "created_at", "updated_at", "tenant_id",
		"name", "code", "report_kind", "period_scope", "version",
		"columns_json", "mapping_json", "enabled", "remark",
	})
}

func reportRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "created_at", "updated_at", "tenant_id",
		"title", "kind", "period", "status", "generated_at",
	})
}

func expectTemplateSelect(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report_template` WHERE id = ?")).WillReturnRows(rows)
}

func templateEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/report-templates", h.ListTemplates)
	g.GET("/report-templates/sources", h.Sources)
	g.GET("/report-templates/sources/:name/columns", h.SourceColumns)
	g.GET("/report-templates/:id", h.GetTemplate)
	g.POST("/report-templates", h.CreateTemplate)
	g.PUT("/report-templates/:id", h.UpdateTemplate)
	g.DELETE("/report-templates/:id", h.DeleteTemplate)
	g.DELETE("/report-templates", h.DeleteTemplates)
	g.GET("/report-templates/:id/export-csv", h.ExportTemplateCSV)
	g.POST("/report-templates/:id/preview", h.PreviewTemplate)
	return e
}

// ---------- 列定义 / 映射 JSON 校验 ----------

func TestNormalizeColumnsJSON(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
		want    string
	}{
		{name: "合法数组", raw: validColumns, want: validColumns},
		{name: "字符串包裹的数组", raw: strconv.Quote(validColumns), want: validColumns},
		{name: "空值默认空数组", raw: "", want: "[]"},
		{name: "null 默认空数组", raw: "null", want: "[]"},
		{name: "非法 JSON", raw: "{bad", wantErr: true},
		{name: "字符串内非法 JSON", raw: strconv.Quote("{bad"), wantErr: true},
		{name: "对象不是数组", raw: `{"key":"a"}`, wantErr: true},
		{name: "缺 key", raw: `[{"title":"A"}]`, wantErr: true},
		{name: "type 非法", raw: `[{"key":"a","type":"bool"}]`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeColumns(json.RawMessage(tc.raw))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际 got=%q", got)
				}
				var e *response.Error
				if !errors.As(err, &e) || e.Status != http.StatusBadRequest {
					t.Fatalf("期望 400 业务错误，实际 %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("期望成功，实际 %v", err)
			}
			if got != tc.want {
				t.Fatalf("got=%q want=%q", got, tc.want)
			}
		})
	}
}

func TestNormalizeMappingJSON(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
		want    string
	}{
		{name: "合法对象", raw: `{"quantity":"stock.quantity"}`, want: `{"quantity":"stock.quantity"}`},
		{name: "字符串包裹的对象", raw: strconv.Quote(`{"quantity":"stock.quantity"}`), want: `{"quantity":"stock.quantity"}`},
		{name: "空值默认空对象", raw: "", want: "{}"},
		{name: "非法 JSON", raw: "{bad", wantErr: true},
		{name: "数组不是对象", raw: "[1,2]", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeMapping(json.RawMessage(tc.raw))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际 got=%q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("期望成功，实际 %v", err)
			}
			if got != tc.want {
				t.Fatalf("got=%q want=%q", got, tc.want)
			}
		})
	}
}

// ---------- CSV 表头（含 BOM 与列序） ----------

func TestTemplateCSVHeaderAndBOM(t *testing.T) {
	out, err := templateCSVWithRows(validColumns, nil)
	if err != nil {
		t.Fatalf("生成 CSV 失败: %v", err)
	}
	if !strings.HasPrefix(out, "\uFEFF") {
		t.Fatalf("缺少 UTF-8 BOM: %q", out)
	}
	body := strings.TrimPrefix(out, "\uFEFF")
	lines := strings.Split(body, "\r\n")
	if lines[0] != "品种,数量" {
		t.Fatalf("表头列序不符: %q", lines[0])
	}
	if strings.TrimSpace(lines[1]) != "" {
		t.Fatalf("无取数结果时只应有表头: %q", body)
	}
}

func TestTemplateCSVTitleFallbackToKey(t *testing.T) {
	out, err := templateCSVWithRows(`[{"key":"variety","title":"","type":"string"}]`, nil)
	if err != nil {
		t.Fatalf("生成 CSV 失败: %v", err)
	}
	if !strings.Contains(out, "variety\r\n") {
		t.Fatalf("title 为空应回退 key: %q", out)
	}
}

func TestTemplateCSVEmptyColumns(t *testing.T) {
	if _, err := templateCSVWithRows("[]", nil); err == nil {
		t.Fatal("空列定义应报错")
	}
}

// ---------- 列表筛选 / 编码唯一 / 预览 ----------

func TestTemplateListFilter(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report_template`")).
		WillReturnRows(templateCols())
	enabled := true
	list, total, err := NewService(db).ListTemplates(context.Background(), TemplateQuery{
		Keyword: " 月报 ", ReportKind: "monthly", Enabled: &enabled, Page: 1, PageSize: 10,
	})
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("err=%v total=%d len=%d", err, total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateSaveCodeConflict(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	_, err := NewService(db).SaveTemplate(tenantCtx(), 0, TemplateForm{Name: "月报", Code: "LS-M", ReportKind: "monthly"})
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadRequest {
		t.Fatalf("编码冲突应 400，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateSaveOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `report_template`")).WillReturnResult(sqlmock.NewResult(1, 1))
	v, err := NewService(db).SaveTemplate(tenantCtx(), 0, TemplateForm{
		Name: "粮油储藏保管台账月报", Code: "LS-M", ReportKind: "monthly",
		ColumnsJSON: json.RawMessage(validColumns), MappingJSON: json.RawMessage(`{"quantity":"stock.quantity"}`),
	})
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if v.Code != "LS-M" || v.ReportKind != "monthly" {
		t.Fatalf("返回值不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplatePreviewParses(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectTemplateSelect(mock, templateCols().AddRow(
		int64(7), now, now, int64(1), "月报", "LS-M", "monthly", "month", "2026-01",
		validColumns, `{"variety":"title","quantity":"period"}`, true, "",
	))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(
		reportRows().AddRow(int64(3), now, now, int64(1), "2026年8月粮情月报", "monthly", "2026-08", "generated", now),
	)
	p, err := NewService(db).PreviewTemplate(tenantCtx(), 7, "2026-08", 20)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if !strings.Contains(string(p.Columns), `"key":"variety"`) {
		t.Fatalf("列定义未解析: %s", p.Columns)
	}
	if !strings.Contains(string(p.Mapping), "title") {
		t.Fatalf("映射未解析: %s", p.Mapping)
	}
	if len(p.Rows) != 1 || p.Rows[0]["variety"] != "2026年8月粮情月报" || p.Count != 1 {
		t.Fatalf("取数结果不符: rows=%v count=%d", p.Rows, p.Count)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---------- HTTP handlers ----------

func TestTemplateHandlerList(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report_template`")).WillReturnRows(
		templateCols().AddRow(int64(1), time.Now(), time.Now(), int64(1), "月报", "LS-M", "monthly", "month", "2026-01", validColumns, "{}", true, ""),
	)
	w := doReportReq(templateEngine(db), http.MethodGet, "/api/v1/report-templates?keyword=月&reportKind=monthly&enabled=true", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "LS-M") {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateHandlerCreateBadColumnsJSON(t *testing.T) {
	db, _ := newMockDB(t)
	w := doReportReq(templateEngine(db), http.MethodPost, "/api/v1/report-templates",
		`{"name":"月报","code":"LS-M","report_kind":"monthly","columns_json":"{bad"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 columns_json 应 400，实际 %d body=%s", w.Code, w.Body.String())
	}
}

func TestTemplateHandlerCreateConflict(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	w := doReportReq(templateEngine(db), http.MethodPost, "/api/v1/report-templates",
		`{"name":"月报","code":"LS-M","report_kind":"monthly","columns_json":[]}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "表样编码已存在") {
		t.Fatalf("编码冲突应 400 中文提示，实际 %d body=%s", w.Code, w.Body.String())
	}
}

func TestTemplateHandlerExportCSV(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectTemplateSelect(mock, templateCols().AddRow(
		int64(7), now, now, int64(1), "月报", "LS-M", "monthly", "month", "2026-01",
		validColumns, `{"variety":"title","quantity":"period"}`, true, "",
	))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(
		reportRows().AddRow(int64(3), now, now, int64(1), "2026年8月粮情月报", "monthly", "2026-08", "generated", now),
	)
	w := doReportReq(templateEngine(db), http.MethodGet, "/api/v1/report-templates/7/export-csv?period=2026-08", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "LS-M.csv") {
		t.Fatalf("附件名不符: %q", cd)
	}
	if !strings.HasPrefix(w.Body.String(), "\uFEFF") || !strings.Contains(w.Body.String(), "品种,数量") ||
		!strings.Contains(w.Body.String(), "2026年8月粮情月报,2026-08") {
		t.Fatalf("CSV 内容不符: %q", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateHandlerPreview(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectTemplateSelect(mock, templateCols().AddRow(
		int64(7), now, now, int64(1), "月报", "LS-M", "monthly", "month", "2026-01",
		validColumns, `{"variety":"title","quantity":"period"}`, true, "",
	))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(
		reportRows().AddRow(int64(3), now, now, int64(1), "2026年8月粮情月报", "monthly", "2026-08", "generated", now),
	)
	w := doReportReq(templateEngine(db), http.MethodPost, "/api/v1/report-templates/7/preview", `{"period":"2026-08","limit":20}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"count":1`) || !strings.Contains(w.Body.String(), `"variety":"2026年8月粮情月报"`) {
		t.Fatalf("预览返回不符: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateHandlerDeleteBatch(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `report_template`")).WillReturnResult(sqlmock.NewResult(0, 2))
	if w := doReportReq(templateEngine(db), http.MethodDelete, "/api/v1/report-templates?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := newMockDB(t)
	if w := doReportReq(templateEngine(db2), http.MethodDelete, "/api/v1/report-templates", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
}

// ---------- 路由注册门禁 ----------

// TestTemplateRoutesRegister 路由注册门禁：模板路由（静态段 + :id + 子路径）注册到 gin.New 不 panic。
func TestTemplateRoutesRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

func TestTemplateMeta(t *testing.T) {
	if (ReportTemplate{}).TableName() != "report_template" {
		t.Fatal("表名应为 report_template")
	}
}

// ---------- 表样取数（内置 report 台账口径） ----------

func TestParseTemplateMapping(t *testing.T) {
	m, ds, err := parseTemplateMapping(`{"variety":"title","_source":"report"}`)
	if err != nil || ds != "report" || m["variety"] != "title" {
		t.Fatalf("err=%v ds=%q m=%v", err, ds, m)
	}
	if _, dsStock, err := parseTemplateMapping(`{"_source":"stock"}`); err != nil || dsStock != "stock" {
		t.Fatalf("内置源 stock 应可用：ds=%q err=%v", dsStock, err)
	}
	if _, _, err := parseTemplateMapping(`{"_source":"unknown"}`); err == nil {
		t.Fatal("未注册的数据源应报错")
	}
	if _, ds2, err := parseTemplateMapping(""); err != nil || ds2 != "report" {
		t.Fatalf("空映射应回落 report：ds=%q err=%v", ds2, err)
	}
}

func TestResolveCell(t *testing.T) {
	row := map[string]string{"id": "42", "title": "月报", "period": "2026-08", "status": "generated", "row_no": "1"}
	cases := []struct {
		mapping map[string]string
		key     string
		want    string
	}{
		{map[string]string{"a": "row_no"}, "a", "1"},
		{map[string]string{"a": "id"}, "a", "42"},
		{map[string]string{"a": "title"}, "a", "月报"},
		{nil, "status", "generated"},
		{nil, "unknown", ""},
		{map[string]string{"a": "missing"}, "a", ""},
	}
	for i, tc := range cases {
		if got := resolveCell(tc.mapping, tc.key, row); got != tc.want {
			t.Fatalf("case %d got=%q want=%q", i, got, tc.want)
		}
	}
}

func TestCellString(t *testing.T) {
	now := time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"x", "x"},
		{[]byte("y"), "y"},
		{true, "true"},
		{false, "false"},
		{int64(1200), "1200"},
		{now, "2026-08-01 09:30:00"},
	}
	for i, tc := range cases {
		if got := cellString(tc.in); got != tc.want {
			t.Fatalf("case %d got=%q want=%q", i, got, tc.want)
		}
	}
}

func TestPeriodRange(t *testing.T) {
	if s, e, ok := periodRange("2026-08"); !ok || s != "2026-08-01" || e != "2026-09-01" {
		t.Fatalf("月期间不符: %s %s %v", s, e, ok)
	}
	if s, e, ok := periodRange("2026-08-15"); !ok || s != "2026-08-15" || e != "2026-08-16" {
		t.Fatalf("日期间不符: %s %s %v", s, e, ok)
	}
	if _, _, ok := periodRange(""); ok {
		t.Fatal("空期间应 ok=false")
	}
	if _, _, ok := periodRange("bad"); ok {
		t.Fatal("非法期间应 ok=false")
	}
}

func TestTemplateRowSourcesRegistered(t *testing.T) {
	sources := []string{
		"report", "stock", "quantity", "graincond",
		"quality", "alarm", "device", "duty", "pesticide", "calib", "patrol",
		"door", "security", "videoai", "safety", "regreport", "control",
		"energy", "workflow",
	}
	for _, name := range sources {
		s, ok := templateRowSources[name]
		if !ok {
			t.Fatalf("内置源未注册: %s", name)
		}
		if s.Name != name {
			t.Fatalf("内置源 %s 的 Name 与键不一致: %q", name, s.Name)
		}
		if strings.TrimSpace(s.Table) == "" {
			t.Fatalf("内置源 %s 的 Table 为空", name)
		}
	}
}

func TestTemplateRowsFiltersAndValues(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(
		reportRows().AddRow(int64(3), now, now, int64(1), "月报", "monthly", "2026-08", "generated", now),
	)
	tmpl := &ReportTemplate{ReportKind: "monthly", ColumnsJSON: validColumns, MappingJSON: `{"variety":"title","quantity":"period"}`}
	rows, total, err := NewService(db).templateRows(tenantCtx(), tmpl, "2026-08", 20)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("err=%v total=%d rows=%v", err, total, rows)
	}
	if rows[0]["variety"] != "月报" || rows[0]["quantity"] != "2026-08" {
		t.Fatalf("取数结果不符: %v", rows[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateRowsNoColumns(t *testing.T) {
	db, _ := newMockDB(t)
	if _, _, err := NewService(db).templateRows(tenantCtx(), &ReportTemplate{ColumnsJSON: "[]"}, "", 10); err == nil {
		t.Fatal("无列定义应报错")
	}
}

func TestTemplateCSVWithRows(t *testing.T) {
	out, err := templateCSVWithRows(validColumns, []map[string]string{{"variety": "小麦", "quantity": "1200"}})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if !strings.HasPrefix(out, "\uFEFF") || !strings.Contains(out, "品种,数量\r\n小麦,1200\r\n") {
		t.Fatalf("CSV 不符: %q", out)
	}
}

func TestTemplateRowsGraincondSource(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `graincond`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `graincond`")).WillReturnRows(
		sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "name", "warehouse", "metric", "value", "unit", "collected_at"}).
			AddRow(int64(5), now, now, int64(1), "测温点1", "1号仓", "temperature", 22.5, "℃", now),
	)
	cols := `[{"key":"wh","title":"仓房"},{"key":"metric","title":"指标"},{"key":"val","title":"数值","type":"number"}]`
	tmpl := &ReportTemplate{ColumnsJSON: cols, MappingJSON: `{"_source":"graincond","wh":"warehouse","metric":"metric","val":"value"}`}
	rows, total, err := NewService(db).templateRows(tenantCtx(), tmpl, "2026-08", 20)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("err=%v total=%d rows=%v", err, total, rows)
	}
	if rows[0]["wh"] != "1号仓" || rows[0]["metric"] != "temperature" || rows[0]["val"] != "22.5" {
		t.Fatalf("graincond 取数不符: %v", rows[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestTemplateRowsAlarmSource(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `alarm` WHERE created_at >= ? AND created_at < ?")).
		WithArgs("2026-08-01", "2026-09-01").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `alarm` WHERE created_at >= ? AND created_at < ? ORDER BY id ASC LIMIT ?")).
		WithArgs("2026-08-01", "2026-09-01", 20).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "rule_name", "level", "metric", "threshold", "status"}).
				AddRow(int64(7), now, now, int64(1), "高温报警", "high", "temperature", 30.0, "open"),
		)
	cols := `[{"key":"rule","title":"规则"},{"key":"metric","title":"指标"},{"key":"val","title":"阈值","type":"number"}]`
	tmpl := &ReportTemplate{ColumnsJSON: cols, MappingJSON: `{"_source":"alarm","rule":"rule_name","metric":"metric","val":"threshold"}`}
	rows, total, err := NewService(db).templateRows(tenantCtx(), tmpl, "2026-08", 20)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("err=%v total=%d rows=%v", err, total, rows)
	}
	if rows[0]["rule"] != "高温报警" || rows[0]["metric"] != "temperature" || rows[0]["val"] != "30" {
		t.Fatalf("alarm 取数不符: %v", rows[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestTemplateSourcesEndpoint 校验 GET /report-templates/sources：默认源、数量、升序、每个源都能被 _source 校验接受。
func TestTemplateSourcesEndpoint(t *testing.T) {
	db, _ := newMockDB(t)
	e := templateEngine(db)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/report-templates/sources", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Code int `json:"code"`
		Data struct {
			Default string `json:"default"`
			Sources []struct {
				Name    string `json:"name"`
				Table   string `json:"table"`
				DateCol string `json:"dateCol"`
			} `json:"sources"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v body=%s", err, w.Body.String())
	}
	if got.Code != 0 {
		t.Fatalf("code = %d, 期望 0", got.Code)
	}
	if got.Data.Default != templateSourceDefault {
		t.Fatalf("default = %q, 期望 %q", got.Data.Default, templateSourceDefault)
	}
	if len(got.Data.Sources) != len(templateRowSources) {
		t.Fatalf("sources 数量 = %d, 期望 %d", len(got.Data.Sources), len(templateRowSources))
	}
	for i := 1; i < len(got.Data.Sources); i++ {
		if got.Data.Sources[i-1].Name >= got.Data.Sources[i].Name {
			t.Fatalf("sources 未按 name 升序: %q >= %q", got.Data.Sources[i-1].Name, got.Data.Sources[i].Name)
		}
	}
	for _, s := range got.Data.Sources {
		if strings.TrimSpace(s.Table) == "" {
			t.Fatalf("源 %q 的 table 为空", s.Name)
		}
		if _, _, err := parseTemplateMapping(`{"` + s.Name + `":"x"}`); err != nil {
			t.Fatalf("源 %q 未被 parseTemplateMapping 接受: %v", s.Name, err)
		}
	}
}

// TestTemplateSourceColumnsUnknown 未知数据源：400（与 _source 校验一致），且不去查库。
func TestTemplateSourceColumnsUnknown(t *testing.T) {
	db, _ := newMockDB(t)
	w := httptest.NewRecorder()
	templateEngine(db).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/report-templates/sources/nope/columns", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestTemplateSourceColumnsOK 已知源：返回该源在库中的列名 + 通用 row_no 标记，源名/表名回显。
func TestTemplateSourceColumnsOK(t *testing.T) {
	db, _ := newMockDB(t)
	svc := NewService(db).WithColumnLister(func(_ context.Context, table string) ([]string, error) {
		if table != "alarm" {
			t.Fatalf("应以注册表里的真实表名查询，实际 %q", table)
		}
		return []string{"id", "created_at", "level", "status"}, nil
	})
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(svc)
	e.GET("/api/v1/report-templates/sources/:name/columns", h.SourceColumns)

	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/report-templates/sources/alarm/columns", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var got struct {
		Code int `json:"code"`
		Data struct {
			Source  string   `json:"source"`
			Table   string   `json:"table"`
			Columns []string `json:"columns"`
			RowNo   bool     `json:"rowNo"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	if got.Code != 0 || got.Data.Source != "alarm" || got.Data.Table != "alarm" || !got.Data.RowNo {
		t.Fatalf("响应不符: %+v", got)
	}
	if len(got.Data.Columns) != 4 || got.Data.Columns[0] != "id" || got.Data.Columns[3] != "status" {
		t.Fatalf("列名不符: %v", got.Data.Columns)
	}
}

// TestTemplateSourceColumnsListerError 列名读取失败（含默认迁移器实现）统一映射为 500。
func TestTemplateSourceColumnsListerError(t *testing.T) {
	db, _ := newMockDB(t)
	svc := NewService(db).WithColumnLister(func(context.Context, string) ([]string, error) {
		return nil, errors.New("information_schema 不可用")
	})
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/api/v1/report-templates/sources/:name/columns", NewHandler(svc).SourceColumns)

	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/report-templates/sources/alarm/columns", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
}

// TestTemplateDefaultColumnListerWired 默认列名读取实现已装配（走 GORM 迁移器，跨引擎、不写死列名）。
func TestTemplateDefaultColumnListerWired(t *testing.T) {
	db, _ := newMockDB(t)
	if NewService(db).columns == nil {
		t.Fatal("NewService 应装配默认列名读取实现")
	}
	if NewService(db).WithColumnLister(nil).columns == nil {
		t.Fatal("WithColumnLister(nil) 不应清空默认实现")
	}
}
