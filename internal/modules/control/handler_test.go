package control

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
)

// newControlEngine 只挂 control 的 handler（不经权限 / 审计中间件），用 sqlmock 驱动。
// 用一段中间件模拟框架的租户中间件：把租户写进请求 context（写库的 BeforeCreate 需要）。
func newControlEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenantCtx()); c.Next() })
	g.GET("/controls", h.List)
	g.GET("/controls/:id", h.Get)
	g.POST("/controls", h.Create)
	g.PUT("/controls/:id", h.Update)
	g.DELETE("/controls/:id", h.Delete)
	g.DELETE("/controls", h.DeleteBatch)
	g.POST("/controls/:id/issue", h.Issue)
	g.GET("/controls/dispatchers", h.Dispatchers)
	g.POST("/controls/tasks/:id/dispatch", h.DispatchOne)
	g.POST("/controls/tasks/:id/retry", h.RetryOne)
	return e
}

// doJSON 发一个请求；body 为空则不设 Content-Type（与前端「无请求体」一致）。
func doJSON(e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

type controlAPIResp struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}

func decodeControlAPI(t *testing.T, w *httptest.ResponseRecorder) controlAPIResp {
	t.Helper()
	var got controlAPIResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	return got
}

func TestHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control` ORDER BY id DESC")).
		WillReturnRows(controlRow(101, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))

	w := doJSON(newControlEngine(db), http.MethodGet, "/api/v1/controls?page=1&pageSize=10", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if got := decodeControlAPI(t, w); got.Code != 0 {
		t.Fatalf("业务 code=%d，期望 0", got.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerListDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `control` ORDER BY id DESC")).WillReturnError(errStub)
	w := doJSON(newControlEngine(db), http.MethodGet, "/api/v1/controls", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerGetBadID(t *testing.T) {
	db, _ := mockDB(t)
	for _, id := range []string{"abc", "0"} {
		w := doJSON(newControlEngine(db), http.MethodGet, "/api/v1/controls/"+id, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("id=%q code=%d，期望 400 (%s)", id, w.Code, w.Body.String())
		}
	}
}

func TestHandlerGetOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(1790000000000000001, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	w := doJSON(newControlEngine(db), http.MethodGet, "/api/v1/controls/1790000000000000001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeControlAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Action != "ventilate" || view.Decision != "hold" {
		t.Fatalf("view=%+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(controlCols))
	w := doJSON(newControlEngine(db), http.MethodGet, "/api/v1/controls/999", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	e := newControlEngine(db)
	for _, body := range []string{"{not json", "{}"} {
		w := doJSON(e, http.MethodPost, "/api/v1/controls", body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body=%q code=%d，期望 400 (%s)", body, w.Code, w.Body.String())
		}
	}
}

func TestHandlerCreateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `control`")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls",
		`{"name":"1号仓通风","kind":"ventilation","warehouse":"1号平房仓","action":"ventilate","status":"pending","decision":"hold"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerUpdateBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newControlEngine(db), http.MethodPut, "/api/v1/controls/abc", `{"name":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerUpdateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(1790000000000000002, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newControlEngine(db), http.MethodPut, "/api/v1/controls/1790000000000000002", `{"name":"2号仓通风"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newControlEngine(db), http.MethodDelete, "/api/v1/controls/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerDeleteOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `control` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newControlEngine(db), http.MethodDelete, "/api/v1/controls/1790000000000000003", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBatchBadQuery(t *testing.T) {
	db, _ := mockDB(t)
	e := newControlEngine(db)
	for _, q := range []string{"", "?ids=", "?ids=1,abc"} {
		w := doJSON(e, http.MethodDelete, "/api/v1/controls"+q, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("query=%q code=%d，期望 400 (%s)", q, w.Code, w.Body.String())
		}
	}
}

func TestHandlerDeleteBatchOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `control` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	w := doJSON(newControlEngine(db), http.MethodDelete, "/api/v1/controls?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerIssueBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls/abc/issue", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerIssueBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls/7101/issue", "{not json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestHandlerIssueNoBody 无请求体：缺省 gassing=false，危险动作也放行，状态流转到 issued。
func TestHandlerIssueNoBody(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(7101, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectBegin()
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(quote("INSERT INTO `control_task`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls/7101/issue", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeControlAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Status != "issued" || view.DecidedAt == nil {
		t.Fatalf("下发后应置 issued 并写 decidedAt: %+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerIssueEmptyBody 空对象请求体：同样按缺省 gassing=false 处理。
func TestHandlerIssueEmptyBody(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(7102, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectBegin()
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(quote("INSERT INTO `control_task`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls/7102/issue", "{}")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerIssueInterlocked 熏蒸期间危险动作：联锁拦截，返回 400 且不落库。
func TestHandlerIssueInterlocked(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(7103, "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls/7103/issue", `{"gassing":true}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：注册不 panic（gin 冲突注册会 panic）。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// TestHandlerDispatchersOK GET /controls/dispatchers：返回可用下发器名（P0 只有 mock）。
func TestHandlerDispatchersOK(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newControlEngine(db), http.MethodGet, "/api/v1/controls/dispatchers", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var data struct {
		Dispatchers []string `json:"dispatchers"`
	}
	if err := json.Unmarshal(decodeControlAPI(t, w).Data, &data); err != nil {
		t.Fatalf("解析 data 失败: %v", err)
	}
	if len(data.Dispatchers) != 1 || data.Dispatchers[0] != "mock" {
		t.Fatalf("dispatchers=%v", data.Dispatchers)
	}
}

// TestHandlerDispatchOneOK POST /controls/tasks/:id/dispatch：模拟下发成功，任务置 sent。
func TestHandlerDispatchOneOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	w := doJSON(newControlEngine(db), http.MethodPost, "/api/v1/controls/tasks/9/dispatch", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view TaskView
	if err := json.Unmarshal(decodeControlAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 TaskView 失败: %v", err)
	}
	if view.Status != taskSent || view.SentAt == nil {
		t.Fatalf("下发成功应置 sent: %+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
