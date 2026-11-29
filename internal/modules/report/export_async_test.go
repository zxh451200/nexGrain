package report

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/job"
	"nextgrain--git/pkg/excel"
)

func TestReportWriteRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("报表台账", excel.SheetOptions{})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	now := time.Now()
	if err := writeReportRow(sh, &Report{Title: "日报", Kind: "daily", Period: "2026-10-18", Status: "generated", GeneratedAt: &now}); err != nil {
		t.Fatalf("写行(有时间)失败: %v", err)
	}
	if err := writeReportRow(sh, &Report{Title: "月报"}); err != nil {
		t.Fatalf("写行(无时间)失败: %v", err)
	}
}

func TestReportExportKeyword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	get := func(path string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, path, nil)
		return exportKeyword(c)
	}
	if got := get("/x?keyword=%20abc%20"); got != "abc" {
		t.Fatalf("GET 关键字 = %q", got)
	}
	if got := get("/x"); got != "" {
		t.Fatalf("无关键字 = %q", got)
	}
	post := func(body string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		return exportKeyword(c)
	}
	if got := post(`{"keyword":"xyz"}`); got != "xyz" {
		t.Fatalf("POST 关键字 = %q", got)
	}
	if got := post("not-json"); got != "" {
		t.Fatalf("非法体 = %q", got)
	}
}

func TestReportExportJobBadParams(t *testing.T) {
	if _, err := NewService(nil).ExportJob(context.Background(), &job.Job{Params: "not-json"}, func(int, string) {}); err == nil {
		t.Fatal("非法参数应报错")
	}
}

func TestReportCreateExportUnavailable(t *testing.T) {
	job.SetDefault(nil)
	db, _ := newMockDB(t)
	w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports/export-async", "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("导出中心未启用应 503，实际 %d (%s)", w.Code, w.Body.String())
	}
}

func TestReportCreateExportSuccess(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeReportExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)

	w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"report.export"`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportCreateExportTooMany(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeReportExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)

	w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports/export-async", "")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("并发超限应 429，实际 %d (%s)", w.Code, w.Body.String())
	}
}
