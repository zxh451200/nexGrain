package workflow

import (
	"net/http"
	"regexp"
	"testing"
	"time"
)

func TestWorkflowTransitionSaveError(t *testing.T) {
	now := time.Now()
	db, mock := mockDB(t)
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", "draft", ""))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `workflow` SET")).WillReturnError(errQ)
	if _, err := NewService(db).Transition(tenantCtx(), 5, "submit"); err == nil {
		t.Fatal("落库失败应报错")
	}
}

func TestWorkflowSaveUpdateDBError(t *testing.T) {
	now := time.Now()
	db, mock := mockDB(t)
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", "draft", ""))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `workflow` SET")).WillReturnError(errQ)
	if _, err := NewService(db).Save(tenantCtx(), 5, Form{Title: "new"}); err == nil {
		t.Fatal("更新失败应报错")
	}
}

func TestBPMNDefSaveUpdateDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def` WHERE id = ?")).WillReturnError(errQ)
	if _, err := NewService(db).DefSave(tenantCtx(), 3, DefForm{Name: "n", Definition: testDef()}); err == nil {
		t.Fatal("读取失败应报错")
	}
}

func TestBPMNInstGetDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_inst` WHERE id = ?")).WillReturnError(errQ)
	if _, err := NewService(db).InstGet(tenantCtx(), 10); err == nil {
		t.Fatal("查询失败应报错")
	}
}

func TestBPMNDefListHandlerError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).WillReturnError(errQ)
	if w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-defs", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNInstListHandlerError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_inst`")).WillReturnError(errQ)
	if w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-insts", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNInstGetHandlerDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_inst` WHERE id = ?")).WillReturnError(errQ)
	if w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-insts/10", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}
