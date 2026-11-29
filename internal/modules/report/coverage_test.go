package report

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
)

// covTemplateEngine 注册覆盖测试所需的全量表样路由（含官方表样与导出，及异步导出入口）。
func covTemplateEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/report-templates", h.ListTemplates)
	g.GET("/report-templates/official", h.OfficialTemplates)
	g.GET("/report-templates/official/export-csv", h.ExportOfficialTemplatesCSV)
	g.GET("/report-templates/:id", h.GetTemplate)
	g.POST("/report-templates", h.CreateTemplate)
	g.PUT("/report-templates/:id", h.UpdateTemplate)
	g.DELETE("/report-templates/:id", h.DeleteTemplate)
	g.GET("/report-templates/:id/export-csv", h.ExportTemplateCSV)
	g.POST("/report-templates/:id/preview", h.PreviewTemplate)
	g.POST("/reports/export-async", h.CreateExport)
	return e
}

func covExpectTemplateCount(mock sqlmock.Sqlmock, n int64) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(n))
}

func covTemplateRow(id int64) *sqlmock.Rows {
	now := time.Now()
	return templateCols().AddRow(
		id, now, now, int64(1), "月报", "LS-M", "monthly", "month", "2026-01",
		validColumns, `{"variety":"title","quantity":"period"}`, true, "",
	)
}

// ---------- 纯函数分支 ----------

func TestCoverParseBoolQuery(t *testing.T) {
	cases := []struct {
		in   string
		want *bool
	}{
		{"1", boolPtr(true)},
		{" TRUE ", boolPtr(true)},
		{"0", boolPtr(false)},
		{"false", boolPtr(false)},
		{"2", nil},
		{"", nil},
	}
	for _, tc := range cases {
		got := parseBoolQuery(tc.in)
		if tc.want == nil {
			if got != nil {
				t.Fatalf("parseBoolQuery(%q) 期望 nil，得到 %v", tc.in, *got)
			}
			continue
		}
		if got == nil || *got != *tc.want {
			t.Fatalf("parseBoolQuery(%q) 期望 %v，得到 %v", tc.in, *tc.want, got)
		}
	}
}

func boolPtr(v bool) *bool { return &v }

func TestCoverJSONTextValueAndTemplateJSONOr(t *testing.T) {
	if _, err := jsonTextValue(json.RawMessage(`"abc`), "[]"); err == nil {
		t.Fatal("未闭合 JSON 字符串应报错")
	}
	if v, err := jsonTextValue(json.RawMessage(`"   "`), "[]"); err != nil || v != "[]" {
		t.Fatalf("空 JSON 字符串应回退默认值，得到 %q err=%v", v, err)
	}
	if got := string(templateJSONOr("not-json", "{}")); got != "{}" {
		t.Fatalf("非法文本应回退默认，得到 %q", got)
	}
	if got := string(templateJSONOr("   ", "{}")); got != "{}" {
		t.Fatalf("空白应回退默认，得到 %q", got)
	}
	if got := string(templateJSONOr(`[1]`, "[]")); got != "[1]" {
		t.Fatalf("合法文本应原样返回，得到 %q", got)
	}
}

func TestCoverIsDuplicateTemplateCode(t *testing.T) {
	if isDuplicateTemplateCode(nil) {
		t.Fatal("nil 不应判定为重复")
	}
	if !isDuplicateTemplateCode(errors.New("Error 1062: Duplicate entry")) {
		t.Fatal("duplicate 关键字应判为重复")
	}
	if !isDuplicateTemplateCode(errors.New("uk_report_template_code")) {
		t.Fatal("唯一索引名应判为重复")
	}
	if isDuplicateTemplateCode(errors.New("boom")) {
		t.Fatal("普通错误不应判为重复")
	}
}

// ---------- service：migratorColumns / SourceColumns ----------

func TestCoverMigratorColumnsDefaultLister(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT DATABASE\(\)`).
		WillReturnRows(sqlmock.NewRows([]string{"DATABASE()"}).AddRow("testdb"))
	mock.ExpectQuery("Information_schema.SCHEMATA").
		WithArgs("testdb%", "testdb").
		WillReturnRows(sqlmock.NewRows([]string{"SCHEMA_NAME"}).AddRow("testdb"))
	mock.ExpectQuery("SELECT \\* FROM `report` LIMIT \\?").
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}))
	mock.ExpectQuery("FROM information_schema.columns").
		WithArgs("testdb", "report").
		WillReturnRows(sqlmock.NewRows([]string{
			"column_name", "column_default", "is_nullable", "data_type",
			"character_maximum_length", "column_type", "column_key", "extra",
			"column_comment", "numeric_precision", "numeric_scale", "datetime_precision",
		}).
			AddRow("id", nil, true, "bigint", nil, "bigint", "PRI", "", "", 20, 0, nil).
			AddRow("title", nil, false, "varchar", 255, "varchar(255)", "", "", "", nil, nil, nil))

	svc := &Service{db: db} // columns 为 nil，走默认 migratorColumns
	cols, err := svc.SourceColumns(tenantCtx(), "report")
	if err != nil {
		t.Fatalf("SourceColumns 失败: %v", err)
	}
	if len(cols) != 2 || cols[0] != "id" || cols[1] != "title" {
		t.Fatalf("列名不符: %v", cols)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---------- service：GetTemplate / ensureTemplateCodeUnique / ListTemplates ----------

func TestCoverGetTemplateBranches(t *testing.T) {
	db, mock := newMockDB(t)
	expectTemplateSelect(mock, covTemplateRow(7))
	v, err := NewService(db).GetTemplate(tenantCtx(), 7)
	if err != nil || v.ID != 7 || v.Code != "LS-M" {
		t.Fatalf("命中详情失败: v=%+v err=%v", v, err)
	}

	db2, mock2 := newMockDB(t)
	expectTemplateSelect(mock2, templateCols())
	if _, err := NewService(db2).GetTemplate(tenantCtx(), 7); err == nil {
		t.Fatal("不存在应返回 NotFound")
	}
}

func TestCoverEnsureTemplateCodeUniqueBranches(t *testing.T) {
	db, mock := newMockDB(t)
	covExpectTemplateCount(mock, 0)
	if err := NewService(db).ensureTemplateCodeUnique(tenantCtx(), 7, "LS-M"); err != nil {
		t.Fatalf("id!=0 唯一校验应通过: %v", err)
	}

	db2, mock2 := newMockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).WillReturnError(errors.New("boom"))
	if err := NewService(db2).ensureTemplateCodeUnique(tenantCtx(), 0, "x"); err == nil {
		t.Fatal("统计失败应报错")
	}
}

func TestCoverListTemplatesServiceErrors(t *testing.T) {
	t.Run("count 失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).ListTemplates(tenantCtx(), TemplateQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("期望报错")
		}
	})
	t.Run("find 失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		covExpectTemplateCount(mock, 0)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report_template`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).ListTemplates(tenantCtx(), TemplateQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("期望报错")
		}
	})
}

// ---------- service：SaveTemplate ----------

func TestCoverSaveTemplateValidation(t *testing.T) {
	db, _ := newMockDB(t)
	svc := NewService(db)
	if _, err := svc.SaveTemplate(tenantCtx(), 0, TemplateForm{Code: "c", ReportKind: "k"}); err == nil {
		t.Fatal("缺名称应报错")
	}
	if _, err := svc.SaveTemplate(tenantCtx(), 0, TemplateForm{Name: "n", Code: "c", ReportKind: "k", MappingJSON: json.RawMessage("{bad")}); err == nil {
		t.Fatal("非法 mapping_json 应报错")
	}
}

func TestCoverSaveTemplateCreateEnabled(t *testing.T) {
	db, mock := newMockDB(t)
	covExpectTemplateCount(mock, 0)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `report_template`")).WillReturnResult(sqlmock.NewResult(1, 1))
	enabled := false
	v, err := NewService(db).SaveTemplate(tenantCtx(), 0, TemplateForm{
		Name: "月报", Code: "LS-M", ReportKind: "monthly", Enabled: &enabled,
		ColumnsJSON: json.RawMessage(validColumns),
	})
	if err != nil || v.Enabled {
		t.Fatalf("显式 enabled=false 应保留：v=%+v err=%v", v, err)
	}
}

func TestCoverSaveTemplateCreateErrors(t *testing.T) {
	t.Run("唯一冲突", func(t *testing.T) {
		db, mock := newMockDB(t)
		covExpectTemplateCount(mock, 0)
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `report_template`")).
			WillReturnError(errors.New("Error 1062: Duplicate entry for key uk_report_template_code"))
		_, err := NewService(db).SaveTemplate(tenantCtx(), 0, TemplateForm{Name: "n", Code: "c", ReportKind: "k"})
		if err == nil || !strings.Contains(err.Error(), "表样编码已存在") {
			t.Fatalf("唯一冲突应给出可读错误，得到 %v", err)
		}
	})
	t.Run("其它错误", func(t *testing.T) {
		db, mock := newMockDB(t)
		covExpectTemplateCount(mock, 0)
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `report_template`")).WillReturnError(errors.New("boom"))
		if _, err := NewService(db).SaveTemplate(tenantCtx(), 0, TemplateForm{Name: "n", Code: "c", ReportKind: "k"}); err == nil {
			t.Fatal("插入失败应报错")
		}
	})
}

func TestCoverSaveTemplateUpdateBranches(t *testing.T) {
	t.Run("更新成功", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, covTemplateRow(7))
		covExpectTemplateCount(mock, 0)
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `report_template` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
		if _, err := NewService(db).SaveTemplate(tenantCtx(), 7, TemplateForm{Name: "新", Code: "LS-N", ReportKind: "monthly"}); err != nil {
			t.Fatalf("更新应成功: %v", err)
		}
	})
	t.Run("更新唯一冲突", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, covTemplateRow(7))
		covExpectTemplateCount(mock, 0)
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `report_template` SET")).
			WillReturnError(errors.New("Error 1062: Duplicate entry for key uk_report_template_code"))
		_, err := NewService(db).SaveTemplate(tenantCtx(), 7, TemplateForm{Name: "新", Code: "LS-N", ReportKind: "monthly"})
		if err == nil || !strings.Contains(err.Error(), "表样编码已存在") {
			t.Fatalf("更新唯一冲突应给出可读错误，得到 %v", err)
		}
	})
	t.Run("更新其它错误", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, covTemplateRow(7))
		covExpectTemplateCount(mock, 0)
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `report_template` SET")).WillReturnError(errors.New("boom"))
		if _, err := NewService(db).SaveTemplate(tenantCtx(), 7, TemplateForm{Name: "新", Code: "LS-N", ReportKind: "monthly"}); err == nil {
			t.Fatal("更新失败应报错")
		}
	})
	t.Run("目标不存在", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, templateCols())
		if _, err := NewService(db).SaveTemplate(tenantCtx(), 7, TemplateForm{Name: "新", Code: "LS-N", ReportKind: "monthly"}); err == nil {
			t.Fatal("目标不存在应报错")
		}
	})
}

// ---------- service：PreviewTemplate / TemplateCSV ----------

func TestCoverPreviewTemplateBranches(t *testing.T) {
	t.Run("模板不存在", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, templateCols())
		if _, err := NewService(db).PreviewTemplate(tenantCtx(), 7, "2026-08", 20); err == nil {
			t.Fatal("模板不存在应报错")
		}
	})
	t.Run("limit 缺省", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, covTemplateRow(7))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(reportRows())
		if _, err := NewService(db).PreviewTemplate(tenantCtx(), 7, "", 0); err != nil {
			t.Fatalf("limit 缺省应成功: %v", err)
		}
	})
	t.Run("limit 超上限", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, covTemplateRow(7))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(reportRows())
		if _, err := NewService(db).PreviewTemplate(tenantCtx(), 7, "", 9999); err != nil {
			t.Fatalf("limit 超上限应截断并成功: %v", err)
		}
	})
	t.Run("取数失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, covTemplateRow(7))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).WillReturnError(errors.New("boom"))
		if _, err := NewService(db).PreviewTemplate(tenantCtx(), 7, "", 20); err == nil {
			t.Fatal("取数失败应报错")
		}
	})
}

func TestCoverTemplateCSVBranches(t *testing.T) {
	t.Run("模板不存在", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, templateCols())
		if _, _, err := NewService(db).TemplateCSV(tenantCtx(), 7, ""); err == nil {
			t.Fatal("模板不存在应报错")
		}
	})
	t.Run("无列定义", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, templateCols().AddRow(
			int64(7), time.Now(), time.Now(), int64(1), "月报", "LS-M", "monthly", "month", "2026-01",
			"[]", "{}", true, "",
		))
		if _, _, err := NewService(db).TemplateCSV(tenantCtx(), 7, ""); err == nil {
			t.Fatal("无列定义应报错")
		}
	})
}

// ---------- template_data.go 分支 ----------

func TestCoverParseTemplateMappingBranches(t *testing.T) {
	if _, _, err := parseTemplateMapping(`{"_source":123}`); err == nil {
		t.Fatal("_source 非字符串应报错")
	}
	if _, _, err := parseTemplateMapping(`{"_source":""}`); err == nil {
		t.Fatal("_source 为空应报错")
	}
	m, ds, err := parseTemplateMapping(`{"col":123,"keep":"title"}`)
	if err != nil || ds != "report" || m["keep"] != "title" {
		t.Fatalf("非字符串值应被忽略：m=%v ds=%q err=%v", m, ds, err)
	}
	if _, ok := m["col"]; ok {
		t.Fatalf("非字符串来源应被忽略: %v", m)
	}
}

func TestCoverResolveCellEmptyKey(t *testing.T) {
	if got := resolveCell(nil, "", map[string]string{"x": "1"}); got != "" {
		t.Fatalf("空 key 应返回空串，得到 %q", got)
	}
}

func TestCoverTemplateRowsErrorBranches(t *testing.T) {
	t.Run("mapping 非法", func(t *testing.T) {
		db, _ := newMockDB(t)
		tmpl := &ReportTemplate{ColumnsJSON: validColumns, MappingJSON: `{"_source":"unknown"}`}
		if _, _, err := NewService(db).templateRows(tenantCtx(), tmpl, "", 10); err == nil {
			t.Fatal("未注册数据源应报错")
		}
	})
	t.Run("count 失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).WillReturnError(errors.New("boom"))
		tmpl := &ReportTemplate{ColumnsJSON: validColumns, MappingJSON: "{}"}
		if _, _, err := NewService(db).templateRows(tenantCtx(), tmpl, "", 10); err == nil {
			t.Fatal("统计失败应报错")
		}
	})
	t.Run("find 失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnError(errors.New("boom"))
		tmpl := &ReportTemplate{ColumnsJSON: validColumns, MappingJSON: "{}"}
		if _, _, err := NewService(db).templateRows(tenantCtx(), tmpl, "", 10); err == nil {
			t.Fatal("取数失败应报错")
		}
	})
}

// ---------- handlers ----------

func TestCoverOfficialTemplateHandlers(t *testing.T) {
	db, _ := newMockDB(t)
	e := covTemplateEngine(db)

	w := doReportReq(e, http.MethodGet, "/api/v1/report-templates/official", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "official-1101") {
		t.Fatalf("官方表样列表不符: code=%d body=%s", w.Code, w.Body.String())
	}

	w2 := doReportReq(e, http.MethodGet, "/api/v1/report-templates/official/export-csv", "")
	if w2.Code != http.StatusOK {
		t.Fatalf("官方表样导出 code=%d body=%s", w2.Code, w2.Body.String())
	}
	if cd := w2.Header().Get("Content-Disposition"); !strings.Contains(cd, "official-templates.csv") {
		t.Fatalf("附件名不符: %q", cd)
	}
	if !strings.HasPrefix(w2.Body.String(), "\uFEFF") {
		t.Fatal("官方表样 CSV 缺少 BOM")
	}
}

func TestCoverListTemplatesHandlerError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report_template`")).WillReturnError(errors.New("boom"))
	if w := doReportReq(covTemplateEngine(db), http.MethodGet, "/api/v1/report-templates", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestCoverGetTemplateHandlerOK(t *testing.T) {
	db, mock := newMockDB(t)
	expectTemplateSelect(mock, covTemplateRow(7))
	if w := doReportReq(covTemplateEngine(db), http.MethodGet, "/api/v1/report-templates/7", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "LS-M") {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestCoverSaveTemplateHandlerBadJSON(t *testing.T) {
	db, _ := newMockDB(t)
	if w := doReportReq(covTemplateEngine(db), http.MethodPost, "/api/v1/report-templates", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
}

func TestCoverUpdateTemplateHandler(t *testing.T) {
	db, mock := newMockDB(t)
	expectTemplateSelect(mock, covTemplateRow(7))
	covExpectTemplateCount(mock, 0)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `report_template` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	body := `{"name":"新","code":"LS-N","report_kind":"monthly","columns_json":` + validColumns + `}`
	if w := doReportReq(covTemplateEngine(db), http.MethodPut, "/api/v1/report-templates/7", body); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestCoverDeleteTemplateHandler(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `report_template`")).WillReturnResult(sqlmock.NewResult(0, 1))
	if w := doReportReq(covTemplateEngine(db), http.MethodDelete, "/api/v1/report-templates/7", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestCoverExportTemplateCSVHandlerBranches(t *testing.T) {
	t.Run("非法 id", func(t *testing.T) {
		db, _ := newMockDB(t)
		if w := doReportReq(covTemplateEngine(db), http.MethodGet, "/api/v1/report-templates/abc/export-csv", ""); w.Code != http.StatusBadRequest {
			t.Fatalf("非法 id 应 400，实际 %d", w.Code)
		}
	})
	t.Run("无列定义", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTemplateSelect(mock, templateCols().AddRow(
			int64(7), time.Now(), time.Now(), int64(1), "月报", "LS-M", "monthly", "month", "2026-01",
			"[]", "{}", true, "",
		))
		if w := doReportReq(covTemplateEngine(db), http.MethodGet, "/api/v1/report-templates/7/export-csv", ""); w.Code == http.StatusOK {
			t.Fatalf("无列定义不应 200: %s", w.Body.String())
		}
	})
}

func TestCoverPreviewTemplateHandlerBadID(t *testing.T) {
	db, _ := newMockDB(t)
	if w := doReportReq(covTemplateEngine(db), http.MethodPost, "/api/v1/report-templates/abc/preview", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

// ---------- 异步导出 ----------

func TestCoverCreateExportWithClaims(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeReportExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)

	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	e.POST("/api/v1/reports/export-async", func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: 42})
		h.CreateExport(c)
	})
	w := doReportReq(e, http.MethodPost, "/api/v1/reports/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"report.export"`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

var _ = context.Background

func TestCoverMigratorColumnsError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT DATABASE\(\)`).
		WillReturnRows(sqlmock.NewRows([]string{"DATABASE()"}).AddRow("testdb"))
	mock.ExpectQuery("Information_schema.SCHEMATA").
		WithArgs("testdb%", "testdb").
		WillReturnRows(sqlmock.NewRows([]string{"SCHEMA_NAME"}).AddRow("testdb"))
	mock.ExpectQuery("SELECT \\* FROM `report` LIMIT \\?").
		WithArgs(1).
		WillReturnError(errors.New("boom"))

	svc := &Service{db: db}
	if _, err := svc.SourceColumns(tenantCtx(), "report"); err == nil {
		t.Fatal("列名读取失败应报错")
	}
}

func TestCoverExportJobDirect(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	// 直接调用处理器：无 job 结果存储时应报错，但已覆盖统计/汇报/文件命名等前置分支。
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{}`}, func(int, string) {}); err == nil {
		t.Fatal("无结果存储应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
