// 本文件追加 masterdata 的覆盖率测试：补齐现有测试未覆盖的错误分支与端到端导出路径。
// 复用同包 masterdata_test.go 的 newMockDB / newTestRouter / doReq / stubStore；
// 风格对齐 internal/modules/report/export_async_test.go 的异步导出端到端跑法。
package masterdata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
	"nextgrain--git/pkg/idgen"
)

// ---- 菜单种子 ----

// TestCoverSeedMenus 覆盖 module.Seed / SeedOnStartup / seedMenus：菜单已齐全时只有一次查询、零写入。
func TestCoverSeedMenus(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "masterdata:list").
			AddRow(int64(2), "masterdata:edit").
			AddRow(int64(3), "masterdata:delete"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 报错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverSeedOnStartupError 覆盖 seedMenus 的查询失败分支。
func TestCoverSeedOnStartupError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
	if err := (module{}).SeedOnStartup(db); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler 层错误分支 ----

// TestCoverHandlerListError 覆盖 List handler 的服务层报错分支。
func TestCoverHandlerListError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(errors.New("boom"))
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodGet, "/masterdatas?page=1&pageSize=10", ""); w.Code < 400 {
		t.Fatalf("查询失败应返回错误状态，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverHandlerUpdate 覆盖 Update handler：非法 id 400 与合法更新 200。
func TestCoverHandlerUpdate(t *testing.T) {
	if w := doReq(newTestRouter(NewHandler(NewService(nil))), http.MethodPut, "/masterdatas/abc", `{"kind":"k"}`); w.Code != 400 {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "status"}).AddRow(int64(7), "old", "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodPut, "/masterdatas/7", `{"kind":"warehouse"}`); w.Code != 200 {
		t.Fatalf("更新应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverHandlerDeleteBatchOK 覆盖 parseIDs 成功路径与 DeleteBatch 的落库分支。
func TestCoverHandlerDeleteBatchOK(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `masterdata`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	if w := doReq(r, http.MethodDelete, "/masterdatas?ids=1,2", ""); w.Code != 200 {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 状态机 Handler ----

// TestCoverHandlerReject 覆盖 Reject handler 的成功路径（草稿 → 已驳回）。
func TestCoverHandlerReject(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodPost, "/masterdatas/7/reject", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "rejected") {
		t.Fatalf("驳回应 200 且 rejected，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverHandlerApply 覆盖 Apply handler 的成功路径（已审批 → 已生效）。
func TestCoverHandlerApply(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(8), "approved"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	r := newTestRouter(NewHandler(NewService(db)))
	w := doReq(r, http.MethodPost, "/masterdatas/8/apply", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "applied") {
		t.Fatalf("生效应 200 且 applied，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverHandlerApproveActionsBadID 覆盖 Approve / Reject / Apply 的非法 id 早退分支。
func TestCoverHandlerApproveActionsBadID(t *testing.T) {
	r := newTestRouter(NewHandler(NewService(nil)))
	for _, p := range []string{"/masterdatas/abc/approve", "/masterdatas/abc/reject", "/masterdatas/abc/apply"} {
		if w := doReq(r, http.MethodPost, p, ""); w.Code != 400 {
			t.Fatalf("%s 应 400，实际 %d", p, w.Code)
		}
	}
}

// claimsContext 构造一个已注入令牌载荷的 request context（与 auth.SetClaims 的注入方式一致）。
func claimsContext(t *testing.T, uid idgen.ID, name string) context.Context {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	auth.SetClaims(c, &auth.Claims{UserID: uid, Username: name})
	return c.Request.Context()
}

// TestCoverAdvanceRecordsOperator 覆盖 advance 里「从 context 取当前用户写入操作人」的分支。
func TestCoverAdvanceRecordsOperator(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Approve(claimsContext(t, 5, "张三"), 7)
	if err != nil {
		t.Fatalf("审批应成功: %v", err)
	}
	if v.Operator != "张三" {
		t.Fatalf("Operator=%q，期望 张三", v.Operator)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverAdvanceSaveError 覆盖 advance 落库失败分支。
func TestCoverAdvanceSaveError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Approve(context.Background(), 7); err == nil {
		t.Fatal("落库失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 服务层错误分支 ----

// TestCoverSaveGetError 覆盖 Save(修改) 取记录失败的早退分支。
func TestCoverSaveGetError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Save(context.Background(), 7, Form{Kind: "k"}); err == nil {
		t.Fatal("记录不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverSaveCreateError 覆盖 Save(新增) 落库失败分支。
func TestCoverSaveCreateError(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `masterdata`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(tenant.With(context.Background(), 1), 0, Form{Kind: "k"}); err == nil {
		t.Fatal("新增失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverSaveUpdateSaveError 覆盖 Save(修改) 落库失败分支。
func TestCoverSaveUpdateSaveError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(int64(7), "draft"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `masterdata`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(context.Background(), 7, Form{Kind: "k"}); err == nil {
		t.Fatal("更新失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 异步导出端到端 ----

// runStore 是 job.Store 的内存实现：让 core/job 的 worker 管线在本进程内跑通导出处理器。
type runStore struct {
	mu   sync.Mutex
	jobs map[idgen.ID]*job.Job
	seq  int64
}

func newRunStore() *runStore { return &runStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *runStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *runStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *runStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *runStore) List(context.Context, job.Filter) ([]*job.Job, int64, error) { return nil, 0, nil }

func (s *runStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *runStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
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

func (s *runStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *runStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *runStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *runStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }

func (s *runStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", job.ErrNotFound
}

func (s *runStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *runStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *runStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

// runExport 通过 core/job 的 worker 管线执行一次 masterdata.export，返回任务的最终态。
func runExport(t *testing.T, db *gorm.DB, keyword string) *job.Job {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}
	st := newRunStore()
	m := job.New(job.Options{Store: st, Files: files, Node: "test"})
	job.Register(jobTypeMasterdataExport, NewService(db).ExportJob)

	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{
		Type: jobTypeMasterdataExport, Owner: 1, Params: exportParams{Keyword: keyword},
	})
	if err != nil {
		t.Fatalf("提交任务: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	g, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatalf("取任务: %v", err)
	}
	return g
}

// TestCoverExportJobFullRun 覆盖导出处理器主路径：关键字查询、分批读取、写中文标签行。
func TestCoverExportJobFullRun(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(
		sqlmock.NewRows([]string{"id", "kind", "code", "name", "old_value", "new_value", "reason", "status", "operator"}).
			AddRow(int64(1), "warehouse", "c1", "一号仓", "", "", "", "draft", "张三").
			AddRow(int64(2), "grain_type", "c2", "玉米", "", "", "", "approved", "李四"))
	g := runExport(t, db, "仓")
	if g.Status != job.StatusSuccess {
		t.Fatalf("任务应成功，实际 %s (%s)", g.Status, g.Error)
	}
	if g.ResultFile == "" || g.ResultSize <= 0 {
		t.Fatalf("应产出结果文件，实际 %+v", g)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverExportJobEmptyBatch 覆盖「本批读取 0 行即结束」的分支。
func TestCoverExportJobEmptyBatch(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind"}))
	g := runExport(t, db, "")
	if g.Status != job.StatusSuccess {
		t.Fatalf("任务应成功，实际 %s (%s)", g.Status, g.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverExportJobFindError 覆盖分批读取失败时任务置为失败。
func TestCoverExportJobFindError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `masterdata`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `masterdata`").WillReturnError(errors.New("boom"))
	g := runExport(t, db, "")
	if g.Status != job.StatusFailed {
		t.Fatalf("读取失败应 failed，实际 %s", g.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverCreateExportActor 覆盖 CreateExport 从 gin context 取操作者并写入任务 Owner。
func TestCoverCreateExportActor(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	st := &stubStore{}
	job.SetDefault(job.New(job.Options{Store: st, Node: "test"}))
	job.Register(jobTypeMasterdataExport, NewService(nil).ExportJob)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		auth.SetClaims(c, &auth.Claims{UserID: 42, Username: "张三"})
		c.Next()
	})
	r.POST("/masterdatas/export-async", NewHandler(NewService(nil)).CreateExport)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/masterdatas/export-async", nil))
	if w.Code != 200 {
		t.Fatalf("应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if st.stored == nil || st.stored.OwnerID != 42 {
		t.Fatalf("应记录操作者 42，实际 %+v", st.stored)
	}
}

// TestCoverCreateExportSubmitError 覆盖 CreateExport 提交失败的兜底分支。
func TestCoverCreateExportSubmitError(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(job.New(job.Options{Store: &stubStore{insertErr: errors.New("boom")}, Node: "test"}))
	job.Register(jobTypeMasterdataExport, NewService(nil).ExportJob)

	r := newTestRouter(NewHandler(NewService(nil)))
	req := httptest.NewRequest(http.MethodPost, "/masterdatas/export-async", nil)
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code < 400 {
		t.Fatalf("提交失败应返回错误状态，实际 %d %s", w.Code, w.Body.String())
	}
}
