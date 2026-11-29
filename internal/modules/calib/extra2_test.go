package calib

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
)

// 结果存储提前失败：写行时底层管道报错，任务失败（覆盖 writeCalibRow 的错误返回分支）。

// failPutStorage 只在 PutStream 上报错：让写结果文件的管道提前失败。
type failPutStorage struct{ storage.Storage }

func (failPutStorage) PutStream(context.Context, string, io.Reader, storage.PutOptions) error {
	return errors.New("storage down")
}

// bigCalibRows 造 n 行、每行备注较长，保证超过 excel 的缓冲阈值（32KB）触发写管道。
func bigCalibRows(n int) *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rows := sqlmock.NewRows(calibCols())
	remark := strings.Repeat("备注", 100)
	for i := 0; i < n; i++ {
		rows.AddRow(int64(i+1), at, at, int64(1), "温度计", "温度仪表", "TC", at, at, "合格", remark)
	}
	return rows
}

func TestExportJobWriteRowError(t *testing.T) {
	const rows = 1000
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(rows))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(bigCalibRows(rows))

	st := newMemJobStore()
	m := job.New(job.Options{Store: st, Files: failPutStorage{}, Node: "test"})
	const typ = "calib.export.test.writeerr"
	job.Register(typ, NewService(db).ExportJob)

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: typ, Owner: 1, Params: exportParams{}})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	m.RunOnce()
	g, _ := st.Get(context.Background(), j.ID)
	if g.Status != job.StatusFailed {
		t.Fatalf("结果存储失败应使任务失败: 状态=%s", g.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
