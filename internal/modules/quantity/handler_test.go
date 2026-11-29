package quantity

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

// newQuantityEngine 只挂 quantity 的 handler（不经权限 / 审计中间件），用 sqlmock 驱动。
// 用一段中间件模拟框架的租户中间件：把租户写进请求 context（写库的 BeforeCreate 需要）。
func newQuantityEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenantCtx()); c.Next() })
	g.GET("/quantities", h.List)
	g.GET("/quantities/:id", h.Get)
	g.POST("/quantities", h.Create)
	g.PUT("/quantities/:id", h.Update)
	g.DELETE("/quantities/:id", h.Delete)
	g.DELETE("/quantities", h.DeleteBatch)
	g.POST("/quantities/:id/check", h.Check)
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

type apiResp struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}

func decodeAPI(t *testing.T, w *httptest.ResponseRecorder) apiResp {
	t.Helper()
	var got apiResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	return got
}

// TestHandlerListOK 列表成功：分页结构 + 一条数据。
func TestHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `quantity` ORDER BY id DESC")).
		WillReturnRows(quantityRow(101, "1号平房仓", 1000, 1000, 0, "normal"))

	w := doJSON(newQuantityEngine(db), http.MethodGet, "/api/v1/quantities?page=1&pageSize=10", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if got := decodeAPI(t, w); got.Code != 0 {
		t.Fatalf("业务 code=%d，期望 0", got.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerListDBError 列表查询失败：500。
func TestHandlerListDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `quantity`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `quantity` ORDER BY id DESC")).
		WillReturnError(errStub)
	w := doJSON(newQuantityEngine(db), http.MethodGet, "/api/v1/quantities", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerGetBadID 非法 id：400，且不触库。
func TestHandlerGetBadID(t *testing.T) {
	db, _ := mockDB(t)
	for _, id := range []string{"abc", "0"} {
		w := doJSON(newQuantityEngine(db), http.MethodGet, "/api/v1/quantities/"+id, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("id=%q code=%d，期望 400 (%s)", id, w.Code, w.Body.String())
		}
	}
}

// TestHandlerGetOK 详情成功。
func TestHandlerGetOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(1790000000000000001, "1号平房仓", 1000, 998, -2, "normal"))
	w := doJSON(newQuantityEngine(db), http.MethodGet, "/api/v1/quantities/1790000000000000001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Warehouse != "1号平房仓" || view.Deviation != -2 {
		t.Fatalf("view=%+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerGetNotFound 详情不存在：404。
func TestHandlerGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(quantityCols))
	w := doJSON(newQuantityEngine(db), http.MethodGet, "/api/v1/quantities/999", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerCreateBadJSON 非法请求体 / 缺必填字段：400。
func TestHandlerCreateBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	e := newQuantityEngine(db)
	for _, body := range []string{"{not json", "{}"} {
		w := doJSON(e, http.MethodPost, "/api/v1/quantities", body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body=%q code=%d，期望 400 (%s)", body, w.Code, w.Body.String())
		}
	}
}

// TestHandlerCreateOK 新增成功。
func TestHandlerCreateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("INSERT INTO `quantity`")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities",
		`{"warehouse":"1号平房仓","bookQty":1000,"measuredQty":1000,"status":"normal"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerUpdateBadID 非法 id：400。
func TestHandlerUpdateBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newQuantityEngine(db), http.MethodPut, "/api/v1/quantities/abc", `{"warehouse":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestHandlerUpdateOK 修改成功。
func TestHandlerUpdateOK(t *testing.T) {
	db, mock := mockDB(t)
	id := int64(1790000000000000002)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(id, "1号平房仓", 1000, 1000, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newQuantityEngine(db), http.MethodPut, "/api/v1/quantities/1790000000000000002", `{"warehouse":"2号平房仓"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerDeleteBadID 非法 id：400。
func TestHandlerDeleteBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newQuantityEngine(db), http.MethodDelete, "/api/v1/quantities/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestHandlerDeleteOK 删除成功。
func TestHandlerDeleteOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `quantity` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newQuantityEngine(db), http.MethodDelete, "/api/v1/quantities/1790000000000000003", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerDeleteBatchBadQuery ids 缺失 / 含非法 id：400。
func TestHandlerDeleteBatchBadQuery(t *testing.T) {
	db, _ := mockDB(t)
	e := newQuantityEngine(db)
	for _, q := range []string{"", "?ids=", "?ids=1,abc", "?ids=,"} {
		w := doJSON(e, http.MethodDelete, "/api/v1/quantities"+q, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("query=%q code=%d，期望 400 (%s)", q, w.Code, w.Body.String())
		}
	}
}

// TestHandlerDeleteBatchOK 批量删除成功。
func TestHandlerDeleteBatchOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(quote("DELETE FROM `quantity` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	w := doJSON(newQuantityEngine(db), http.MethodDelete, "/api/v1/quantities?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerCheckBadID 非法 id：400。
func TestHandlerCheckBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities/abc/check", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestHandlerCheckBadJSON 请求体非法：400。
func TestHandlerCheckBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities/9101/check", "{not json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestHandlerCheckDefaultTolerance 无请求体：用缺省 2% 容差，实测偏差超差判 abnormal。
func TestHandlerCheckDefaultTolerance(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(9101, "1号平房仓", 1000, 900, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities/9101/check", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Status != "abnormal" || view.Deviation != -100 {
		t.Fatalf("view=%+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerCheckExplicitTolerance 显式容差：正数生效（20% 容差下 10% 偏差判 normal）。
func TestHandlerCheckExplicitTolerance(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(9102, "1号平房仓", 1000, 900, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities/9102/check", `{"tolerance":0.2}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Status != "normal" {
		t.Fatalf("20%% 容差下应判 normal: %+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerCheckZeroToleranceFallsBackToDefault 容差为 0 视同缺省（回退 2%，判 abnormal）。
func TestHandlerCheckZeroToleranceFallsBackToDefault(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(quantityRow(9103, "1号平房仓", 1000, 900, 0, "normal"))
	mock.ExpectExec(quote("UPDATE `quantity` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities/9103/check", `{"tolerance":0}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var view View
	if err := json.Unmarshal(decodeAPI(t, w).Data, &view); err != nil {
		t.Fatalf("解析 View 失败: %v", err)
	}
	if view.Status != "abnormal" {
		t.Fatalf("容差 0 回退 2%%，应判 abnormal: %+v", view)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestHandlerCheckNotFound 记录不存在：404。
func TestHandlerCheckNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `quantity` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(quantityCols))
	w := doJSON(newQuantityEngine(db), http.MethodPost, "/api/v1/quantities/999/check", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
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
