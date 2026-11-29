package alarm

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// newAlarmEngine 只挂 alarm 的 CRUD / 状态 / 评分 handler（不经权限 / 审计中间件），用 sqlmock 驱动。
// 用一段中间件模拟框架的租户中间件：把租户写进请求 context（写库的 BeforeCreate 需要）。
func newAlarmEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenantCtx()); c.Next() })
	g.GET("/alarms", h.List)
	g.GET("/alarms/:id", h.Get)
	g.POST("/alarms", h.Create)
	g.PUT("/alarms/:id", h.Update)
	g.DELETE("/alarms/:id", h.Delete)
	g.DELETE("/alarms", h.DeleteBatch)
	g.POST("/alarms/:id/status", h.SetStatus)
	g.POST("/alarms/health-score", h.HealthScore)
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

type alarmAPIResp struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}

func decodeAlarmAPI(t *testing.T, w *httptest.ResponseRecorder) alarmAPIResp {
	t.Helper()
	var got alarmAPIResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	return got
}

// ---- CRUD ----

func TestHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `alarm` ORDER BY id DESC")).
		WillReturnRows(alarmRow(101, "高温报警", "high", "temperature", 30, "open"))

	w := doJSON(newAlarmEngine(db), http.MethodGet, "/api/v1/alarms?page=1&pageSize=10", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if got := decodeAlarmAPI(t, w); got.Code != 0 {
		t.Fatalf("业务 code=%d，期望 0", got.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerListDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `alarm`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `alarm` ORDER BY id DESC")).WillReturnError(errStub)
	w := doJSON(newAlarmEngine(db), http.MethodGet, "/api/v1/alarms", "")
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
		w := doJSON(newAlarmEngine(db), http.MethodGet, "/api/v1/alarms/"+id, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("id=%q code=%d，期望 400 (%s)", id, w.Code, w.Body.String())
		}
	}
}

func TestHandlerGetOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(1790000000000000001, "高温报警", "high", "temperature", 30, "open"))
	w := doJSON(newAlarmEngine(db), http.MethodGet, "/api/v1/alarms/1790000000000000001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeAlarmAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.RuleName != "高温报警" || view.Threshold != 30 {
		t.Fatalf("view=%+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(alarmCols))
	w := doJSON(newAlarmEngine(db), http.MethodGet, "/api/v1/alarms/999", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	e := newAlarmEngine(db)
	for _, body := range []string{"{not json", "{}"} {
		w := doJSON(e, http.MethodPost, "/api/v1/alarms", body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body=%q code=%d，期望 400 (%s)", body, w.Code, w.Body.String())
		}
	}
}

func TestHandlerCreateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `alarm`")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newAlarmEngine(db), http.MethodPost, "/api/v1/alarms",
		`{"ruleName":"高温报警","level":"high","metric":"temperature","threshold":30,"status":"open"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerUpdateBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newAlarmEngine(db), http.MethodPut, "/api/v1/alarms/abc", `{"ruleName":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerUpdateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(1790000000000000002, "高温报警", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newAlarmEngine(db), http.MethodPut, "/api/v1/alarms/1790000000000000002", `{"ruleName":"低温报警"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newAlarmEngine(db), http.MethodDelete, "/api/v1/alarms/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerDeleteOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `alarm` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newAlarmEngine(db), http.MethodDelete, "/api/v1/alarms/1790000000000000003", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBatchBadQuery(t *testing.T) {
	db, _ := mockDB(t)
	e := newAlarmEngine(db)
	for _, q := range []string{"", "?ids=", "?ids=1,abc"} {
		w := doJSON(e, http.MethodDelete, "/api/v1/alarms"+q, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("query=%q code=%d，期望 400 (%s)", q, w.Code, w.Body.String())
		}
	}
}

func TestHandlerDeleteBatchOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `alarm` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	w := doJSON(newAlarmEngine(db), http.MethodDelete, "/api/v1/alarms?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- SetStatus handler ----

func TestHandlerSetStatusBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newAlarmEngine(db), http.MethodPost, "/api/v1/alarms/abc/status", `{"status":"acked"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestHandlerSetStatusBadBody(t *testing.T) {
	db, _ := mockDB(t)
	e := newAlarmEngine(db)
	for _, body := range []string{"{not json", "{}"} {
		w := doJSON(e, http.MethodPost, "/api/v1/alarms/8101/status", body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body=%q code=%d，期望 400 (%s)", body, w.Code, w.Body.String())
		}
	}
}

func TestHandlerSetStatusOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(8101, "高温报警", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newAlarmEngine(db), http.MethodPost, "/api/v1/alarms/8101/status", `{"status":"acked"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeAlarmAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Status != "acked" {
		t.Fatalf("status 应为 acked: %+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerSetStatusInvalid(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newAlarmEngine(db), http.MethodPost, "/api/v1/alarms/8102/status", `{"status":"bogus"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}
