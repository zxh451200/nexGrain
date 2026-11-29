package patrol

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
)

// testEngine 挂上 patrol 的智能巡仓路由，并在请求 context 注入租户（模拟框架的租户中间件）。
func testEngine(t *testing.T, db *gorm.DB) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	})
	h := NewHandler(NewService(db))
	e.GET("/patrols", h.List)
	e.GET("/patrols/templates", h.Templates)
	e.GET("/patrols/:id", h.Get)
	e.POST("/patrols", h.Create)
	e.PUT("/patrols/:id", h.Update)
	e.DELETE("/patrols/:id", h.Delete)
	e.DELETE("/patrols", h.DeleteBatch)
	e.POST("/patrols/:id/start", h.Start)
	e.POST("/patrols/:id/finish", h.Finish)
	e.POST("/patrols/:id/report", h.Report)
	e.GET("/patrols/:id/items", h.Items)
	return e
}

func postJSON(e *gin.Engine, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func getReq(e *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func deleteReq(e *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
}

type respView struct {
	Code int  `json:"code"`
	Data View `json:"data"`
}

// TestTemplatesHandlerReturnsOK 内置模板只读返回 200。
func TestTemplatesHandlerReturnsOK(t *testing.T) {
	w := getReq(testEngine(t, nil), "/patrols/templates")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int        `json:"code"`
		Data []Template `json:"data"`
	}
	decode(t, w, &r)
	if r.Code != 0 || len(r.Data) < 8 || r.Data[0].Point == "" || len(r.Data[0].Items) == 0 {
		t.Fatalf("resp=%+v", r)
	}
}

// TestStartHandlerOK 开始巡仓返回 in_progress。
func TestStartHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := postJSON(testEngine(t, db), "/patrols/101/start", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r respView
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Status != StatusInProgress {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStartHandlerRejectsDone 非法状态流转返回 400。
func TestStartHandlerRejectsDone(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusDone))

	w := postJSON(testEngine(t, db), "/patrols/101/start", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	decode(t, w, &r)
	if r.Code != 400 || r.Message != "状态不允许该操作" {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFinishHandlerWritesItems 完成任务：写结论并落检查项。
func TestFinishHandlerWritesItems(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	body := `{"findings":"巡检完成","items":[{"point":"仓房外观","item":"仓顶无破损","result":"normal"},{"point":"消防","item":"灭火器正常","result":"normal"}]}`
	w := postJSON(testEngine(t, db), "/patrols/101/finish", body)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r respView
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Status != StatusDone || r.Data.Findings != "巡检完成" {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestReportHandlerOK 异常上报返回明细。
func TestReportHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := postJSON(testEngine(t, db), "/patrols/101/report", `{"point":"虫害","item":"发现活虫","result":"abnormal"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int      `json:"code"`
		Data ItemView `json:"data"`
	}
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Point != "虫害" {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestItemsHandlerOK 明细列表。
func TestItemsHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectQuery("SELECT \\* FROM `patrol_item`").WillReturnRows(
		sqlmock.NewRows(itemCols()).AddRow(11, 1, 101, "仓房外观", "仓顶无破损", "normal", "", "[]", testTime, testTime))

	w := getReq(testEngine(t, db), "/patrols/101/items")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int        `json:"code"`
		Data []ItemView `json:"data"`
	}
	decode(t, w, &r)
	if r.Code != 0 || len(r.Data) != 1 {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListHandlerOK 分页列表。
func TestListHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `patrol`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))

	w := getReq(testEngine(t, db), "/patrols?status=pending")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int `json:"code"`
		Data struct {
			List  []View `json:"list"`
			Total int64  `json:"total"`
		} `json:"data"`
	}
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Total != 1 || len(r.Data.List) != 1 {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCreateHandlerOK 新增任务。
func TestCreateHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := postJSON(testEngine(t, db), "/patrols", `{"warehouse":"1号平房仓","route":"东区路线","assignee":"张三"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r respView
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Status != StatusPending || r.Data.Warehouse != "1号平房仓" {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDeleteHandlerOK 删除任务。
func TestDeleteHandlerOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := deleteReq(testEngine(t, db), "/patrols/101")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
