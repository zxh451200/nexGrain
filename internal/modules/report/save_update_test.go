package report

import (
	"errors"
	"regexp"
	"testing"
	"time"
)

func TestReportSaveUpdateError(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectReportSelect(mock, reportCols().AddRow(int64(7), now, now, int64(1), "old", "", "", "", nil))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `report` SET")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(tenantCtx(), 7, Form{Title: "new"}); err == nil {
		t.Fatal("更新失败应报错")
	}
}
