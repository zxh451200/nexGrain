package device

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/point"
	"nextgrain--git/pkg/idgen"
)

// 本文件只补 device 包剩余未覆盖的分支：util 的 jsonText/rawJSON、点表库 handler、
// 各层 DB 报错分支、异步导出 Job 的真实执行路径（含 xlsx 落存储）。
// 复用既有 device_test.go / coverage_test.go / points_test.go 的 mockDB、deviceRows、
// pointRows、deviceRouter、doDeviceReq、doJSON 等辅助，不重复造轮子。

func devErr() error { return errors.New("boom") }

func countRows(n int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"count(*)"}).AddRow(n)
}

// ---- util.go：jsonText / rawJSON ----

func TestMoreJSONText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "[]"},
		{"null", "[]"},
		{"   ", "[]"},
		{"[1,2]", "[1,2]"},
		{"{\"a\":1}", "[]"},
		{"[1,", "[]"},
		{" [ \"x\" ] ", "[ \"x\" ]"},
	}
	for _, tc := range cases {
		if got := jsonText(json.RawMessage(tc.in)); got != tc.want {
			t.Fatalf("jsonText(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestMoreRawJSON(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "[]"},
		{"   ", "[]"},
		{"[1,2]", "[1,2]"},
		{"not json", "[]"},
		{"{\"a\":1}", "{\"a\":1}"},
	}
	for _, tc := range cases {
		if got := string(rawJSON(tc.in)); got != tc.want {
			t.Fatalf("rawJSON(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// ---- points.go：标准点表库 handler ----

func TestMorePointLibrary(t *testing.T) {
	h := NewHandler(NewService(nil))
	w := doJSON(http.MethodGet, "/api/v1/devices/points/library", "", h.PointLibrary)
	if w.Code != http.StatusOK {
		t.Fatalf("标准点表库应 200，实际 %d：%s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "\"templates\"") || !strings.Contains(body, "\"total\"") {
		t.Fatalf("响应应含 templates/total，实际 %s", body)
	}
}

func TestMorePointLibraryCSV(t *testing.T) {
	h := NewHandler(NewService(nil))
	w := doJSON(http.MethodGet, "/api/v1/devices/points/library/export", "", h.PointLibraryCSV)
	if w.Code != http.StatusOK {
		t.Fatalf("标准点表库下载应 200，实际 %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("Content-Type 不符: %q", ct)
	}
	if !strings.HasPrefix(w.Body.String(), "\xEF\xBB\xBF") {
		t.Fatal("CSV 应带 UTF-8 BOM 便于 Excel 识别中文")
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "device-points-library.csv") {
		t.Fatalf("Content-Disposition 不符: %q", cd)
	}
}

// ---- points.go：ListPoints / ExistingPoints / ImportPoints 的 DB 报错分支 ----

func TestMoreListPointsCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	if _, _, err := NewService(db).ListPoints(context.Background(), PointQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreListPointsFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnRows(countRows(1))
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	if _, _, err := NewService(db).ListPoints(context.Background(), PointQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreExistingPointsEmpty(t *testing.T) {
	got, err := NewService(nil).ExistingPoints(context.Background(), nil)
	if got != nil || err != nil {
		t.Fatalf("空编码应返回 (nil,nil)，实际 %v %v", got, err)
	}
}

func TestMoreExistingPointsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	if _, err := NewService(db).ExistingPoints(context.Background(), []string{"A"}); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreImportPointsExistingError(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	_, _, err := NewService(db).ImportPoints(context.Background(), []point.Point{{DeviceCode: "A", PointType: "t"}})
	if err == nil {
		t.Fatal("已有点表查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreImportPointsUpdateError(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnRows(pointRowTC1())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `device_point` SET").WillReturnError(devErr())
	mock.ExpectRollback()
	_, _, err := NewService(db).ImportPoints(context.Background(),
		[]point.Point{{DeviceCode: "TC-1", PointType: "temperature", Enabled: true}})
	if err == nil {
		t.Fatal("更新出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreImportPointsCreateError(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnRows(sqlmock.NewRows(pointColumns))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `device_point`").WillReturnError(devErr())
	mock.ExpectRollback()
	ctx := tenant.With(context.Background(), idgen.ID(1))
	_, _, err := NewService(db).ImportPoints(ctx,
		[]point.Point{{DeviceCode: "NEW-1", PointType: "temperature", Enabled: true}})
	if err == nil {
		t.Fatal("新增出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- points.go：handler 的 DB 报错分支 ----

func TestMoreHandlerListPointsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodGet, "/devices/points", ""); w.Code == http.StatusOK {
		t.Fatalf("查询出错不应 200：%d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreHandlerImportPointsServiceError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	e := deviceRouter(NewHandler(NewService(db)))
	body := "{\"points\":[{\"deviceCode\":\"A\",\"pointType\":\"temperature\"}]}"
	if w := doDeviceReq(e, http.MethodPost, "/devices/points/import", body); w.Code == http.StatusOK {
		t.Fatalf("导入写库出错不应 200：%d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreHandlerExportPointsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnError(devErr())
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodGet, "/devices/points/export", ""); w.Code == http.StatusOK {
		t.Fatalf("导出查询出错不应 200：%d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- service.go：List 的 Filters 与 Save / status.go 的 DB 报错分支 ----

func TestMoreListWithFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(countRows(1))
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	list, total, err := NewService(db).List(context.Background(),
		ListQuery{Filters: map[string]any{"status": "online"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("期望 total=1、len=1，实际 total=%d len=%d", total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(sqlmock.NewRows(deviceColumns))
	if _, err := NewService(db).Save(context.Background(), idgen.ID(999), Form{Name: "x"}); err == nil {
		t.Fatal("目标不存在应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreSaveCreateError(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `device`").WillReturnError(devErr())
	mock.ExpectRollback()
	ctx := tenant.With(context.Background(), idgen.ID(1))
	if _, err := NewService(db).Save(ctx, 0, Form{Name: "新设备"}); err == nil {
		t.Fatal("新增出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `device` SET").WillReturnError(devErr())
	mock.ExpectRollback()
	if _, err := NewService(db).Save(context.Background(), idgen.ID(999), Form{Name: "改名"}); err == nil {
		t.Fatal("更新出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreSetStatusNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(sqlmock.NewRows(deviceColumns))
	if _, err := NewService(db).SetStatus(context.Background(), idgen.ID(999), "online"); err == nil {
		t.Fatal("目标不存在应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreSetStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `device` SET").WillReturnError(devErr())
	mock.ExpectRollback()
	if _, err := NewService(db).SetStatus(context.Background(), idgen.ID(999), "offline"); err == nil {
		t.Fatal("更新出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- export_async.go：CreateExport 的 claims / 通用错误分支 ----

func TestMoreCreateExportGenericError(t *testing.T) {
	job.Register(jobTypeDeviceExport, NewService(nil).ExportJob)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).WillReturnError(devErr())
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPost, "/devices/export-async", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("提交失败应 500，实际 %d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreCreateExportWithClaims(t *testing.T) {
	job.Register(jobTypeDeviceExport, NewService(nil).ExportJob)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).WillReturnRows(countRows(0))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	h := NewHandler(NewService(db))
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/devices/export-async", func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: idgen.ID(7), TenantID: idgen.ID(1)})
		h.CreateExport(c)
	})
	if w := doDeviceReq(e, http.MethodPost, "/devices/export-async", ""); w.Code != http.StatusOK {
		t.Fatalf("带登录态创建导出应 200，实际 %d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- export_async.go：deviceExportQuery / ExportJob 真实执行路径 ----

func TestMoreDeviceExportQueryKeyword(t *testing.T) {
	db, _ := mockDB(t)
	if q := NewService(db).deviceExportQuery(context.Background(), "50%off"); q == nil {
		t.Fatal("应返回查询")
	}
}

func TestMoreExportJobCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnError(devErr())
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{}"}, func(int, string) {}); err == nil {
		t.Fatal("count 出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// devJobStore 是 job.Store 的最小内存实现，用于让 worker 注入结果存储上下文，
// 从而走到 exportx.Run / job.WriteResult 的真实分支（envKey 不导出，只能经 worker）。
type devJobStore struct {
	mu   sync.Mutex
	jobs map[idgen.ID]*job.Job
	seq  int64
}

func newDevJobStore() *devJobStore { return &devJobStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *devJobStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *devJobStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *devJobStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *devJobStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *devJobStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *devJobStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *job.Job
	for _, j := range s.jobs {
		if j.Status != job.StatusQueued {
			continue
		}
		if best == nil || j.ID < best.ID {
			best = j
		}
	}
	if best == nil {
		return nil, nil
	}
	best.Status, best.Node, best.StartedAt = job.StatusRunning, node, &now
	return s.cp(best), nil
}

func (s *devJobStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *devJobStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.Status != job.StatusRunning {
		return false, nil
	}
	j.Status, j.FinishedAt, j.Error = status, &now, errMsg
	if status == job.StatusSuccess {
		j.Progress, j.ResultFile, j.ResultName, j.ResultSize = 100, res.Key, res.Name, res.Size
	}
	return true, nil
}

func (s *devJobStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *devJobStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }

func (s *devJobStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", nil
}

func (s *devJobStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *devJobStore) Delete(context.Context, idgen.ID) (bool, error) { return false, nil }
func (s *devJobStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) {
	return nil, nil
}

// runOneExport 用 worker 完整跑一遍 device.export：注入结果存储上下文，执行 ExportJob。
func runOneExport(t *testing.T, db *gorm.DB, params any) *job.Job {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	st := newDevJobStore()
	m := job.New(job.Options{Store: st, Files: files, Node: "test"})
	job.Register(jobTypeDeviceExport, NewService(db).ExportJob)
	ctx := tenant.With(context.Background(), idgen.ID(1))
	j, err := m.Submit(ctx, job.Submit{Type: jobTypeDeviceExport, Owner: 1, Params: params})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("RunOnce 应执行到刚提交的任务")
	}
	got, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return got
}

func TestMoreExportJobSuccess(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(countRows(1))
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	got := runOneExport(t, db, exportParams{Keyword: ""})
	if got.Status != job.StatusSuccess {
		t.Fatalf("状态应为 success，实际 %s (%s)", got.Status, got.Error)
	}
	if got.ResultFile == "" || got.ResultName == "" || got.ResultSize <= 0 {
		t.Fatalf("结果文件元数据异常: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreExportJobEmptyBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(countRows(5))
	mock.ExpectQuery("FROM `device`").WillReturnRows(sqlmock.NewRows(deviceColumns))
	got := runOneExport(t, db, exportParams{Keyword: "kw"})
	if got.Status != job.StatusSuccess {
		t.Fatalf("空批应正常结束，实际 %s (%s)", got.Status, got.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreExportJobFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(countRows(1))
	mock.ExpectQuery("FROM `device`").WillReturnError(devErr())
	got := runOneExport(t, db, exportParams{})
	if got.Status != job.StatusFailed {
		t.Fatalf("分批读取出错应失败，实际 %s", got.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(countRows(1))
	mock.ExpectQuery("FROM `device`").WillReturnError(devErr())
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestMoreHandlerImportPointsBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPost, "/devices/points/import", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
}
