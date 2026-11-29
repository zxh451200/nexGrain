package workflow

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/bpmn"
)

var errQ = errors.New("boom")

func defCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "def_key", "name", "status", "version", "definition"})
}

func instCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "def_id", "def_key", "title", "biz_type", "business_key", "status", "state_json"})
}

// testDef 两级审批：a1 或签（可升级到 a2），a2 会签（u2、u3 都同意）。
func testDef() bpmn.Definition {
	return bpmn.Definition{
		Key: "d1", Name: "两级审批", Start: "start",
		Nodes: []bpmn.Node{
			{Key: "start", Name: "开始", Kind: bpmn.KindStart},
			{Key: "a1", Name: "初审", Kind: bpmn.KindApproval, Approvers: []string{"u1"}, Mode: bpmn.ModeAny, EscalateTo: "a2"},
			{Key: "a2", Name: "复核", Kind: bpmn.KindApproval, Approvers: []string{"u2", "u3"}, Mode: bpmn.ModeAll},
			{Key: "end", Name: "结束", Kind: bpmn.KindEnd},
		},
		Edges: []bpmn.Edge{{From: "start", To: "a1"}, {From: "a1", To: "a2"}, {From: "a2", To: "end"}},
	}
}

func defJSONOf(def bpmn.Definition) string {
	b, _ := json.Marshal(def)
	return string(b)
}

func instJSONOf(inst *bpmn.Instance) string {
	b, _ := json.Marshal(inst)
	return string(b)
}

func defRow(id int64, def bpmn.Definition, status string) *sqlmock.Rows {
	return defCols().AddRow(id, time.Now(), time.Now(), int64(1), def.Key, def.Name, status, 1, defJSONOf(def))
}

func rawDefRow(id int64, definition string) *sqlmock.Rows {
	return defCols().AddRow(id, time.Now(), time.Now(), int64(1), "d1", "n", "published", 1, definition)
}

func instRow(id, defID int64, def bpmn.Definition, inst *bpmn.Instance) *sqlmock.Rows {
	return instCols().AddRow(id, time.Now(), time.Now(), int64(1), defID, def.Key, "标题", "biz", "bk", inst.Status, instJSONOf(inst))
}

func runningInst(t *testing.T, def bpmn.Definition) *bpmn.Instance {
	t.Helper()
	inst, err := bpmn.Start(def, map[string]string{"amount": "1"}, "u1", time.Now())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return inst
}

// expectAction 声明一次审批动作读取实例与定义的两条查询。
func expectAction(mock sqlmock.Sqlmock, instID, defID int64, def bpmn.Definition, inst *bpmn.Instance) {
	expectFirst(mock, "biz_wf_inst", instRow(instID, defID, def, inst))
	expectFirst(mock, "biz_wf_def", defRow(defID, def, "published"))
}

// ---------- 流程定义 service ----------

func TestBPMNDefGet(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, testDef(), "published"))
	v, err := NewService(db).DefGet(tenantCtx(), 3)
	if err != nil || v.Key != "d1" || v.Definition.Start != "start" || v.Version != 1 {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNDefGetEmptyDefinition(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", rawDefRow(3, "  "))
	if _, err := NewService(db).DefGet(tenantCtx(), 3); err != nil {
		t.Fatalf("空定义应可读: %v", err)
	}
}

func TestBPMNDefGetErrors(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defCols())
	if _, err := NewService(db).DefGet(tenantCtx(), 3); err == nil {
		t.Fatal("不存在应报错")
	}

	db2, mock2 := mockDB(t)
	expectFirst(mock2, "biz_wf_def", rawDefRow(3, "not-json"))
	if _, err := NewService(db2).DefGet(tenantCtx(), 3); err == nil {
		t.Fatal("定义损坏应报错")
	}

	db3, mock3 := mockDB(t)
	mock3.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def` WHERE id = ?")).WillReturnError(errQ)
	if _, err := NewService(db3).DefGet(tenantCtx(), 3); err == nil {
		t.Fatal("查询失败应报错")
	}
}

func TestBPMNDefList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def`")).WillReturnRows(
		defRow(2, testDef(), "published").AddRow(int64(1), time.Now(), time.Now(), int64(1), "d0", "空定义", "draft", 1, ""),
	)
	list, total, err := NewService(db).DefList(tenantCtx(), ListQuery{Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(list) != 2 || list[0].Key != "d1" {
		t.Fatalf("err=%v total=%d list=%+v", err, total, list)
	}
}

func TestBPMNDefListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def`")).WillReturnRows(defCols())
	if _, _, err := NewService(db).DefList(tenantCtx(), ListQuery{Keyword: " 审 ", Filters: map[string]any{"status": "published"}, Page: 1, PageSize: 10}); err != nil {
		t.Fatalf("带条件列表: %v", err)
	}
}

func TestBPMNDefListErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).WillReturnError(errQ)
	if _, _, err := NewService(db).DefList(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 失败应报错")
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def`")).WillReturnError(errQ)
	if _, _, err := NewService(db2).DefList(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 失败应报错")
	}

	db3, mock3 := mockDB(t)
	mock3.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock3.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def`")).WillReturnRows(rawDefRow(1, "not-json"))
	if _, _, err := NewService(db3).DefList(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("行定义损坏应报错")
	}
}

func TestBPMNDefSaveCreate(t *testing.T) {
	db, mock := mockDB(t)
	expectInsert(mock, "biz_wf_def")
	v, err := NewService(db).DefSave(tenantCtx(), 0, DefForm{Name: " 两级审批 ", Definition: testDef()})
	if err != nil || v.Version != 1 || v.Key != "d1" || v.Status != "draft" {
		t.Fatalf("v=%+v err=%v", v, err)
	}

	db2, mock2 := mockDB(t)
	expectInsert(mock2, "biz_wf_def")
	v2, err := NewService(db2).DefSave(tenantCtx(), 0, DefForm{Key: "k1", Name: "n", Status: "published", Definition: testDef()})
	if err != nil || v2.Key != "k1" || v2.Status != "published" {
		t.Fatalf("v2=%+v err=%v", v2, err)
	}
}

func TestBPMNDefSaveInvalidDefinition(t *testing.T) {
	db, _ := mockDB(t)
	bad := bpmn.Definition{Key: "bad", Start: "s", Nodes: []bpmn.Node{{Key: "s", Kind: bpmn.KindStart}, {Key: "a", Kind: bpmn.KindApproval}}, Edges: []bpmn.Edge{{From: "s", To: "a"}}}
	if _, err := NewService(db).DefSave(tenantCtx(), 0, DefForm{Name: "n", Definition: bad}); err == nil {
		t.Fatal("非法定义应报错")
	}
}

func TestBPMNDefSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, testDef(), "draft"))
	expectUpdate(mock, "biz_wf_def")
	v, err := NewService(db).DefSave(tenantCtx(), 3, DefForm{Name: "改名", Status: "published", Definition: testDef()})
	if err != nil || v.Name != "改名" || v.Status != "published" || v.Version != 2 {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNDefSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defCols())
	if _, err := NewService(db).DefSave(tenantCtx(), 3, DefForm{Name: "n", Definition: testDef()}); err == nil {
		t.Fatal("不存在应报错")
	}
}

func TestBPMNDefDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `biz_wf_def`")).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := NewService(db).DefDelete(tenantCtx(), 3); err != nil {
		t.Fatalf("DefDelete: %v", err)
	}
}

// ---------- 流程实例 service ----------

func TestBPMNInstGet(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_inst", instRow(10, 3, def, inst))
	v, err := NewService(db).InstGet(tenantCtx(), 10)
	if err != nil || v.Status != bpmn.StatusRunning || len(v.Current) != 1 || v.Current[0] != "a1" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
	if v.Vars["amount"] != "1" || len(v.History) == 0 {
		t.Fatalf("变量/历史缺失: %+v", v)
	}
}

func TestBPMNInstGetErrors(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_inst", instCols())
	if _, err := NewService(db).InstGet(tenantCtx(), 10); err == nil {
		t.Fatal("不存在应报错")
	}

	db2, mock2 := mockDB(t)
	expectFirst(mock2, "biz_wf_inst", instCols().AddRow(int64(10), time.Now(), time.Now(), int64(1), int64(3), "d1", "t", "", "", "running", "not-json"))
	if _, err := NewService(db2).InstGet(tenantCtx(), 10); err == nil {
		t.Fatal("状态损坏应报错")
	}
}

func TestBPMNInstList(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_inst`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_inst`")).WillReturnRows(
		instRow(10, 3, def, inst).AddRow(int64(9), time.Now(), time.Now(), int64(1), int64(3), "d1", "坏快照", "", "", "running", "not-json"),
	)
	list, total, err := NewService(db).InstList(tenantCtx(), ListQuery{Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("err=%v total=%d", err, total)
	}
	if len(list[1].Current) != 0 || list[1].Vars == nil {
		t.Fatalf("坏快照行应返回空集合: %+v", list[1])
	}
}

func TestBPMNInstListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_inst`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_inst`")).WillReturnRows(instCols())
	if _, _, err := NewService(db).InstList(tenantCtx(), ListQuery{Keyword: " 标题 ", Filters: map[string]any{"status": "running"}, Page: 1, PageSize: 10}); err != nil {
		t.Fatalf("带条件列表: %v", err)
	}
}

func TestBPMNInstListErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_inst`")).WillReturnError(errQ)
	if _, _, err := NewService(db).InstList(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 失败应报错")
	}
	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_inst`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_inst`")).WillReturnError(errQ)
	if _, _, err := NewService(db2).InstList(tenantCtx(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 失败应报错")
	}
}

func TestBPMNInstStart(t *testing.T) {
	def := testDef()
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, def, "published"))
	expectInsert(mock, "biz_wf_inst")
	v, err := NewService(db).InstStart(tenantCtx(), InstForm{DefID: "3", Title: " 领用 ", BizType: "biz", BusinessKey: "bk"}, "u1")
	if err != nil || v.Status != bpmn.StatusRunning || v.Current[0] != "a1" || v.Title != "领用" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNInstStartBadInput(t *testing.T) {
	db, _ := mockDB(t)
	if _, err := NewService(db).InstStart(tenantCtx(), InstForm{DefID: "abc"}, "u1"); err == nil {
		t.Fatal("非法 defId 应报错")
	}
	db2, _ := mockDB(t)
	if _, err := NewService(db2).InstStart(tenantCtx(), InstForm{DefID: "0"}, "u1"); err == nil {
		t.Fatal("零 defId 应报错")
	}
}

func TestBPMNInstStartDefErrors(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defCols())
	if _, err := NewService(db).InstStart(tenantCtx(), InstForm{DefID: "3"}, "u1"); err == nil {
		t.Fatal("定义不存在应报错")
	}

	db2, mock2 := mockDB(t)
	expectFirst(mock2, "biz_wf_def", rawDefRow(3, "not-json"))
	if _, err := NewService(db2).InstStart(tenantCtx(), InstForm{DefID: "3"}, "u1"); err == nil {
		t.Fatal("定义损坏应报错")
	}

	bad := bpmn.Definition{Key: "bad", Start: "s", Nodes: []bpmn.Node{{Key: "s", Kind: bpmn.KindStart}, {Key: "a", Kind: bpmn.KindApproval}}, Edges: []bpmn.Edge{{From: "s", To: "a"}}}
	db3, mock3 := mockDB(t)
	expectFirst(mock3, "biz_wf_def", rawDefRow(3, defJSONOf(bad)))
	if _, err := NewService(db3).InstStart(tenantCtx(), InstForm{DefID: "3"}, "u1"); err == nil {
		t.Fatal("非法定义应报错")
	}
}

func TestBPMNInstStartCreateError(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, testDef(), "published"))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_wf_inst`")).WillReturnError(errQ)
	if _, err := NewService(db).InstStart(tenantCtx(), InstForm{DefID: "3", Title: "T"}, "u1"); err == nil {
		t.Fatal("落库失败应报错")
	}
}

func TestBPMNInstApprove(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	v, err := NewService(db).InstApprove(tenantCtx(), 10, "u1", "同意")
	if err != nil || len(v.Current) != 1 || v.Current[0] != "a2" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNInstApproveNotApprover(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	if _, err := NewService(db).InstApprove(tenantCtx(), 10, "stranger", ""); err == nil {
		t.Fatal("非审批人应报错")
	}
}

func TestBPMNInstReject(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	v, err := NewService(db).InstReject(tenantCtx(), 10, "u1", "不合格")
	if err != nil || v.Status != bpmn.StatusRejected {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNInstCountersign(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	v, err := NewService(db).InstCountersign(tenantCtx(), 10, "u1", "u4", "请加签")
	if err != nil || v.Status != bpmn.StatusRunning {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNInstCountersignEmptyApprover(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	if _, err := NewService(db).InstCountersign(tenantCtx(), 10, "u1", "  ", ""); err == nil {
		t.Fatal("空加签人应报错")
	}
}

func TestBPMNInstRollback(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	if err := bpmn.Approve(def, inst, "u1", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	v, err := NewService(db).InstRollback(tenantCtx(), 10, "u2", "a1", "退回")
	if err != nil || len(v.Current) != 1 || v.Current[0] != "a1" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNInstRollbackBadTarget(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	if _, err := NewService(db).InstRollback(tenantCtx(), 10, "u2", "ghost", ""); err == nil {
		t.Fatal("非法回退目标应报错")
	}
}

func TestBPMNInstEscalate(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	v, err := NewService(db).InstEscalate(tenantCtx(), 10, "system", "超时")
	if err != nil || len(v.Current) != 1 || v.Current[0] != "a2" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestBPMNInstEscalateNoTarget(t *testing.T) {
	def := testDef()
	def.Nodes[1].EscalateTo = ""
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	if _, err := NewService(db).InstEscalate(tenantCtx(), 10, "system", ""); err == nil {
		t.Fatal("无升级目标应报错")
	}
}

func TestBPMNInstActionInstErrors(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_inst", instCols())
	if _, err := NewService(db).InstApprove(tenantCtx(), 10, "u1", ""); err == nil {
		t.Fatal("实例不存在应报错")
	}

	def := testDef()
	inst := runningInst(t, def)
	db2, mock2 := mockDB(t)
	expectFirst(mock2, "biz_wf_inst", instRow(10, 3, def, inst))
	expectFirst(mock2, "biz_wf_def", defCols())
	if _, err := NewService(db2).InstApprove(tenantCtx(), 10, "u1", ""); err == nil {
		t.Fatal("定义不存在应报错")
	}

	db3, mock3 := mockDB(t)
	expectFirst(mock3, "biz_wf_inst", instRow(10, 3, def, inst))
	expectFirst(mock3, "biz_wf_def", rawDefRow(3, "not-json"))
	if _, err := NewService(db3).InstApprove(tenantCtx(), 10, "u1", ""); err == nil {
		t.Fatal("定义损坏应报错")
	}
}

func TestBPMNInstActionSaveError(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `biz_wf_inst` SET")).WillReturnError(errQ)
	if _, err := NewService(db).InstApprove(tenantCtx(), 10, "u1", ""); err == nil {
		t.Fatal("落库失败应报错")
	}
}

// ---------- handler ----------

func bpmnEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		if u := c.GetHeader("X-Test-User"); u != "" {
			auth.SetClaims(c, &auth.Claims{UserID: 1, Username: u})
		}
		c.Next()
	})
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/wf-defs", h.DefList)
	g.GET("/wf-defs/:id", h.DefGet)
	g.POST("/wf-defs", h.DefCreate)
	g.PUT("/wf-defs/:id", h.DefUpdate)
	g.DELETE("/wf-defs/:id", h.DefDelete)
	g.POST("/wf-defs/validate", h.DefValidate)
	g.GET("/wf-templates", h.DefTemplates)
	g.GET("/wf-insts", h.InstList)
	g.GET("/wf-insts/:id", h.InstGet)
	g.POST("/wf-insts", h.InstStart)
	g.POST("/wf-insts/:id/approve", h.InstApprove)
	g.POST("/wf-insts/:id/reject", h.InstReject)
	g.POST("/wf-insts/:id/countersign", h.InstCountersign)
	g.POST("/wf-insts/:id/rollback", h.InstRollback)
	g.POST("/wf-insts/:id/escalate", h.InstEscalate)
	return e
}

func TestActorOf(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if actorOf(c) != "system" {
		t.Fatalf("无登录应为 system，实际 %q", actorOf(c))
	}
	auth.SetClaims(c, &auth.Claims{UserID: 5})
	if actorOf(c) != "5" {
		t.Fatalf("无用户名应用 ID，实际 %q", actorOf(c))
	}
	auth.SetClaims(c, &auth.Claims{UserID: 5, Username: "alice"})
	if actorOf(c) != "alice" {
		t.Fatalf("应取用户名，实际 %q", actorOf(c))
	}
}

func TestBPMNDefTemplatesHandler(t *testing.T) {
	db, _ := mockDB(t)
	w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-templates", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "pesticide_requisition") {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestBPMNDefListHandler(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_def`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_def`")).WillReturnRows(defRow(3, testDef(), "published"))
	w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-defs", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestBPMNDefGetHandler(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, testDef(), "published"))
	if w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-defs/3", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(bpmnEngine(db2), http.MethodGet, "/api/v1/wf-defs/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
	db3, mock3 := mockDB(t)
	expectFirst(mock3, "biz_wf_def", defCols())
	if w := doReq(bpmnEngine(db3), http.MethodGet, "/api/v1/wf-defs/3", ""); w.Code != http.StatusNotFound {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNDefCreateHandler(t *testing.T) {
	def := testDef()
	db, mock := mockDB(t)
	expectInsert(mock, "biz_wf_def")
	if w := doReq(bpmnEngine(db), http.MethodPost, "/api/v1/wf-defs", mustJSON(t, DefForm{Name: "n", Definition: def})); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	db2, _ := mockDB(t)
	if w := doReq(bpmnEngine(db2), http.MethodPost, "/api/v1/wf-defs", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
	bad := bpmn.Definition{Key: "bad", Start: "s", Nodes: []bpmn.Node{{Key: "s", Kind: bpmn.KindStart}, {Key: "a", Kind: bpmn.KindApproval}}, Edges: []bpmn.Edge{{From: "s", To: "a"}}}
	db3, _ := mockDB(t)
	if w := doReq(bpmnEngine(db3), http.MethodPost, "/api/v1/wf-defs", mustJSON(t, DefForm{Name: "n", Definition: bad})); w.Code != http.StatusBadRequest {
		t.Fatalf("非法定义应 400，实际 %d", w.Code)
	}
}

func TestBPMNDefUpdateHandler(t *testing.T) {
	def := testDef()
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, def, "draft"))
	expectUpdate(mock, "biz_wf_def")
	if w := doReq(bpmnEngine(db), http.MethodPut, "/api/v1/wf-defs/3", mustJSON(t, DefForm{Name: "改名", Definition: def})); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	db2, _ := mockDB(t)
	if w := doReq(bpmnEngine(db2), http.MethodPut, "/api/v1/wf-defs/abc", mustJSON(t, DefForm{Name: "n", Definition: def})); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNDefDeleteHandler(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `biz_wf_def`")).WillReturnResult(sqlmock.NewResult(0, 1))
	if w := doReq(bpmnEngine(db), http.MethodDelete, "/api/v1/wf-defs/3", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(bpmnEngine(db2), http.MethodDelete, "/api/v1/wf-defs/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNInstListHandler(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `biz_wf_inst`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `biz_wf_inst`")).WillReturnRows(instRow(10, 3, def, inst))
	if w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-insts?status=running", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestBPMNInstGetHandler(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_inst", instRow(10, 3, def, inst))
	if w := doReq(bpmnEngine(db), http.MethodGet, "/api/v1/wf-insts/10", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(bpmnEngine(db2), http.MethodGet, "/api/v1/wf-insts/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNInstStartHandler(t *testing.T) {
	def := testDef()
	db, mock := mockDB(t)
	expectFirst(mock, "biz_wf_def", defRow(3, def, "published"))
	expectInsert(mock, "biz_wf_inst")
	body := mustJSON(t, InstForm{DefID: "3", Title: "T", Vars: map[string]string{"amount": "1"}})
	if w := doReq(bpmnEngine(db), http.MethodPost, "/api/v1/wf-insts", body); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	db2, _ := mockDB(t)
	if w := doReq(bpmnEngine(db2), http.MethodPost, "/api/v1/wf-insts", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNInstActionsHandler(t *testing.T) {
	def := testDef()
	cases := []struct {
		action string
		path   string
		body   string
	}{
		{"approve", "/api/v1/wf-insts/10/approve", `{"comment":"同意"}`},
		{"countersign", "/api/v1/wf-insts/10/countersign", `{"approver":"u4","comment":"加签"}`},
		{"escalate", "/api/v1/wf-insts/10/escalate", `{"comment":"超时"}`},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			inst := runningInst(t, def)
			db, mock := mockDB(t)
			expectAction(mock, 10, 3, def, inst)
			expectUpdate(mock, "biz_wf_inst")
			if w := doReqAs(bpmnEngine(db), http.MethodPost, tc.path, tc.body, "u1"); w.Code != http.StatusOK {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestBPMNInstRejectRollbackHandler(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	if w := doReqAs(bpmnEngine(db), http.MethodPost, "/api/v1/wf-insts/10/reject", `{"comment":"驳回"}`, "u1"); w.Code != http.StatusOK {
		t.Fatalf("reject code=%d body=%s", w.Code, w.Body.String())
	}

	inst2 := runningInst(t, def)
	if err := bpmn.Approve(def, inst2, "u1", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	db2, mock2 := mockDB(t)
	expectAction(mock2, 10, 3, def, inst2)
	expectUpdate(mock2, "biz_wf_inst")
	if w := doReqAs(bpmnEngine(db2), http.MethodPost, "/api/v1/wf-insts/10/rollback", `{"toNode":"a1"}`, "u1"); w.Code != http.StatusOK {
		t.Fatalf("rollback code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestBPMNInstActionHandlerBadID(t *testing.T) {
	db, _ := mockDB(t)
	if w := doReq(bpmnEngine(db), http.MethodPost, "/api/v1/wf-insts/abc/approve", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestBPMNInstActionHandlerNoBody(t *testing.T) {
	def := testDef()
	inst := runningInst(t, def)
	db, mock := mockDB(t)
	expectAction(mock, 10, 3, def, inst)
	expectUpdate(mock, "biz_wf_inst")
	if w := doReqAs(bpmnEngine(db), http.MethodPost, "/api/v1/wf-insts/10/approve", "", "u1"); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

// doReqAs 与 doReq 类似，额外通过请求头注入操作者（bpmnEngine 的中间件会放入 claims）。
func doReqAs(e *gin.Engine, method, path, body, actor string) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	if actor != "" {
		req.Header.Set("X-Test-User", actor)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}
