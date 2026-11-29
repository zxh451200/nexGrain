package safety

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/gorm"

	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// coverage_gaps_test.go 补齐 safety 剩余未覆盖分支：异步导出 ExportJob 的真正执行路径
// （内存 Store + Manager.RunOnce 驱动 exportx.Run：成功 / 空结果 break / 循环内查询失败 / 结果存储不可用）。
// 复用同包既有 mockDB / safetyRowSet 等辅助，不重复既有断言。

// safetyDiscardStorage 是不落盘的 Storage：把内容读掉后丢弃，用于正常导出路径。
type safetyDiscardStorage struct{}

func (safetyDiscardStorage) Put(_ context.Context, _ string, r io.Reader, _ int64, _ storage.PutOptions) error {
	_, err := io.Copy(io.Discard, r)
	return err
}
func (safetyDiscardStorage) PutStream(_ context.Context, _ string, r io.Reader, _ storage.PutOptions) error {
	_, err := io.Copy(io.Discard, r)
	return err
}
func (safetyDiscardStorage) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return nil, storage.ErrNotFound
}
func (safetyDiscardStorage) Delete(context.Context, string) error { return nil }
func (safetyDiscardStorage) Exists(context.Context, string) (bool, error) {
	return false, nil
}
func (safetyDiscardStorage) Stat(context.Context, string) (*storage.ObjectInfo, error) {
	return nil, storage.ErrNotFound
}
func (safetyDiscardStorage) PresignGet(context.Context, string, time.Duration, storage.PresignOptions) (string, error) {
	return "", storage.ErrNotSupported
}

var errSafetyStorageDown = errors.New("storage down")

// safetyFailStorage 的 PutStream 立即失败，使结果写入在流式写出时断开。
type safetyFailStorage struct{}

func (safetyFailStorage) Put(context.Context, string, io.Reader, int64, storage.PutOptions) error {
	return errSafetyStorageDown
}
func (safetyFailStorage) PutStream(context.Context, string, io.Reader, storage.PutOptions) error {
	return errSafetyStorageDown
}
func (safetyFailStorage) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return nil, errSafetyStorageDown
}
func (safetyFailStorage) Delete(context.Context, string) error { return nil }
func (safetyFailStorage) Exists(context.Context, string) (bool, error) {
	return false, errSafetyStorageDown
}
func (safetyFailStorage) Stat(context.Context, string) (*storage.ObjectInfo, error) {
	return nil, errSafetyStorageDown
}
func (safetyFailStorage) PresignGet(context.Context, string, time.Duration, storage.PresignOptions) (string, error) {
	return "", errSafetyStorageDown
}

// safetyStore 是内存 job.Store，用于在不连 sys_job 的情况下驱动 Manager.RunOnce。
type safetyStore struct {
	mu   sync.Mutex
	jobs map[idgen.ID]*job.Job
	seq  int64
}

func newSafetyStore() *safetyStore { return &safetyStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *safetyStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *safetyStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *safetyStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *safetyStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *safetyStore) CountActive(_ context.Context, owner idgen.ID) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, j := range s.jobs {
		if j.OwnerID == owner && (j.Status == job.StatusQueued || j.Status == job.StatusRunning) {
			n++
		}
	}
	return n, nil
}

func (s *safetyStore) Claim(_ context.Context, types []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *job.Job
	for _, j := range s.jobs {
		if j.Status != job.StatusQueued || !safetyContains(types, j.Type) {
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

func safetyContains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (s *safetyStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *safetyStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *safetyStore) Cancel(_ context.Context, id idgen.ID, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || (j.Status != job.StatusQueued && j.Status != job.StatusRunning) {
		return false, nil
	}
	j.Status, j.FinishedAt = job.StatusCanceled, &now
	return true, nil
}

func (s *safetyStore) Requeue(_ context.Context, id idgen.ID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.Status != job.StatusFailed {
		return false, nil
	}
	j.Status, j.Progress, j.Error, j.Node, j.StartedAt, j.FinishedAt = job.StatusQueued, 0, "", "", nil, nil
	return true, nil
}

func (s *safetyStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", job.ErrNotFound
}

func (s *safetyStore) ResetRunning(_ context.Context, node, msg string, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, j := range s.jobs {
		if j.Status == job.StatusRunning && j.Node == node {
			j.Status, j.Error, j.FinishedAt = job.StatusFailed, msg, &now
			n++
		}
	}
	return n, nil
}

func (s *safetyStore) Delete(_ context.Context, id idgen.ID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && job.IsFinal(j.Status) {
		delete(s.jobs, id)
		return true, nil
	}
	return false, nil
}

func (s *safetyStore) Expired(_ context.Context, before time.Time, limit int) ([]*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*job.Job
	for _, j := range s.jobs {
		if job.IsFinal(j.Status) && j.FinishedAt != nil && j.FinishedAt.Before(before) && len(out) < limit {
			out = append(out, s.cp(j))
		}
	}
	return out, nil
}

// runSafetyExport 用内存 Store + 给定 Storage 真正跑一遍 safety.export 处理器并返回终态。
func runSafetyExport(t *testing.T, db *gorm.DB, files storage.Storage) *job.Job {
	t.Helper()
	st := newSafetyStore()
	m := job.New(job.Options{Store: st, Files: files, Node: "test", MaxPerUser: 100})
	t.Cleanup(m.Stop)
	job.Register(jobTypeSafetyExport, NewService(db).ExportJob)
	j, err := m.Submit(tenant.With(context.Background(), 1), job.Submit{Type: jobTypeSafetyExport, Owner: 1, Params: exportParams{}})
	if err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("RunOnce 未执行任务")
	}
	got, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatalf("读取终态出错: %v", err)
	}
	return got
}

func TestGapExportJobRunsAndWrites(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `safety`").WillReturnRows(safetyRowSet())
	got := runSafetyExport(t, db, safetyDiscardStorage{})
	if got.Status != job.StatusSuccess || got.ResultName == "" {
		t.Fatalf("导出应成功并产出结果文件: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobEmptyBatchBreaks(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(5))
	mock.ExpectQuery("FROM `safety`").WillReturnRows(sqlmock.NewRows(coverSafetyColumns))
	got := runSafetyExport(t, db, safetyDiscardStorage{})
	if got.Status != job.StatusSuccess {
		t.Fatalf("空批次应正常结束: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobQueryErrorFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `safety`").WillReturnError(errors.New("boom"))
	got := runSafetyExport(t, db, safetyDiscardStorage{})
	if got.Status != job.StatusFailed {
		t.Fatalf("分批查询失败应标记失败: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGapExportJobStorageUnavailableFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `safety`").WillReturnRows(safetyRowSet())
	got := runSafetyExport(t, db, safetyFailStorage{})
	if got.Status != job.StatusFailed {
		t.Fatalf("结果存储不可用应标记失败: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
