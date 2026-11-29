package report

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/job"
)

func TestReportExportQueryBranches(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	svc := NewService(db)
	var n int64
	if err := svc.reportExportQuery(context.Background(), " k ").Count(&n).Error; err != nil {
		t.Fatalf("带关键字: %v", err)
	}
	if err := svc.reportExportQuery(context.Background(), "  ").Count(&n).Error; err != nil {
		t.Fatalf("空关键字: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportExportJobCountError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":"k"}`}, func(int, string) {}); err == nil {
		t.Fatal("统计失败应报错")
	}
}

func TestReportHandlerListError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).WillReturnError(errors.New("boom"))
	if w := doReportReq(reportEngine(db), http.MethodGet, "/api/v1/reports", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestReportSaveCreateError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `report`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(tenantCtx(), 0, Form{Title: "x"}); err == nil {
		t.Fatal("插入失败应报错")
	}
}

func TestReportGenerateSaveError(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectReportSelect(mock, reportCols().AddRow(int64(9), now, now, int64(1), "T", "", "", "draft", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `report` SET")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Generate(tenantCtx(), 9); err == nil {
		t.Fatal("更新失败应报错")
	}
}

func TestReportCreateExportStoreError(t *testing.T) {
	db, mock := newMockDB(t)
	job.Register(jobTypeReportExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).WillReturnError(errors.New("boom"))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	if w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports/export-async", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}
