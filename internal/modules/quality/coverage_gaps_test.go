// 本文件补齐 quality 的 export_async.go 内层闭包（ExportJob 的循环体）未覆盖分支：
// 用内存 job.Store + Manager.RunOnce 真实驱动一次 quality.export 任务，
// 覆盖「成功分页写出 / 结果为空跳出 / 循环内查询失败」等路径。
// 只新增测试，不改任何生产代码。
package quality

import (
	"context"
	"errors"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/pkg/idgen"
)

// gapQualityStore 是 core/job.Store 的最小内存实现，语义与 core/job.GormStore 一致，
// 只保留驱动一次任务所需的状态迁移，用于在单测里跑通真实的 worker。
type gapQualityStore struct {
	mu       sync.Mutex
	j        *job.Job
	finished *job.Job
}

func (s *gapQualityStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *j
	c.ID = idgen.ID(1)
	s.j = &c
	return nil
}

func (s *gapQualityStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.ID != id {
		return nil, job.ErrNotFound
	}
	c := *s.j
	return &c, nil
}

func (s *gapQualityStore) List(context.Context, job.Filter) ([]*job.Job, int64, error) {
	return nil, 0, nil
}

func (s *gapQualityStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *gapQualityStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.Status != job.StatusQueued {
		return nil, nil
	}
	s.j.Status, s.j.Node, s.j.StartedAt = job.StatusRunning, node, &now
	c := *s.j
	return &c, nil
}

func (s *gapQualityStore) SetProgress(context.Context, idgen.ID, int, string) error { return nil }

func (s *gapQualityStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.ID != id {
		return false, nil
	}
	s.j.Status, s.j.Error, s.j.FinishedAt = status, errMsg, &now
	if status == job.StatusSuccess {
		s.j.ResultFile, s.j.ResultName, s.j.ResultSize = res.Key, res.Name, res.Size
	}
	c := *s.j
	s.finished = &c
	return true, nil
}

func (s *gapQualityStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) {
	return false, nil
}
func (s *gapQualityStore) Requeue(context.Context, idgen.ID) (bool, error) { return false, nil }
func (s *gapQualityStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j != nil && s.j.ID == id {
		return s.j.Status, nil
	}
	return "", nil
}
func (s *gapQualityStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *gapQualityStore) Delete(context.Context, idgen.ID) (bool, error) { return false, nil }
func (s *gapQualityStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) {
	return nil, nil
}

// gapQualityManager 建一个带结果存储的 job.Manager（不自启 worker，靠 RunOnce 驱动）。
func gapQualityManager(t *testing.T, st job.Store) *job.Manager {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("建本地存储失败: %v", err)
	}
	fixed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	return job.New(job.Options{Store: st, Files: files, Node: "test", Now: func() time.Time { return fixed }})
}

// TestGapQualityExportJobSuccess 分页读到 1 行：写出表头 + 数据行，落结果文件，任务成功。
func TestGapQualityExportJobSuccess(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `quality`").WillReturnRows(qualityRowSet())

	st := &gapQualityStore{}
	m := gapQualityManager(t, st)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, m)

	if _, err := m.Submit(ctx(), job.Submit{Type: jobTypeQualityExport, Owner: 1}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("任务应成功: %+v", st.finished)
	}
	if st.finished.ResultFile == "" || st.finished.ResultName == "" || st.finished.ResultSize <= 0 {
		t.Fatalf("结果文件元数据异常: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGapQualityExportJobBreakWhenEmpty 计数为正但查询无行：跳出循环，产出仅表头的空表，任务成功。
func TestGapQualityExportJobBreakWhenEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(2)))
	mock.ExpectQuery("FROM `quality`").WillReturnRows(sqlmock.NewRows(coverQualityColumns))

	st := &gapQualityStore{}
	m := gapQualityManager(t, st)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, m)

	if _, err := m.Submit(ctx(), job.Submit{Type: jobTypeQualityExport, Owner: 1}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("空结果也应成功: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGapQualityExportJobFindError 循环内分页查询失败：任务失败。
func TestGapQualityExportJobFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `quality`").WillReturnError(errors.New("boom"))

	st := &gapQualityStore{}
	m := gapQualityManager(t, st)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, m)

	if _, err := m.Submit(ctx(), job.Submit{Type: jobTypeQualityExport, Owner: 1}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusFailed {
		t.Fatalf("分页查询失败应让任务失败: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGapQualityExportJobKeyword 带关键字的分页查询：Find 语句含 LIKE 条件，任务仍成功。
func TestGapQualityExportJobKeyword(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `quality` WHERE (sample_no LIKE ? OR grain_type LIKE ? OR grade LIKE ? OR result LIKE ?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `quality`").WillReturnRows(qualityRowSet())

	st := &gapQualityStore{}
	m := gapQualityManager(t, st)
	job.Register(jobTypeQualityExport, NewService(db).ExportJob)
	setJobDefault(t, m)

	if _, err := m.Submit(ctx(), job.Submit{Type: jobTypeQualityExport, Owner: 1, Params: exportParams{Keyword: "S-2"}}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("带关键字导出应成功: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
