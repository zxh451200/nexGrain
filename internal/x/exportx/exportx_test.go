package exportx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// fixedNow 让结果文件对象键可确定复现（ObjectKey 用 Manager.Now() 生成日期段）。
var fixedNow = time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

// memStore 是作业 Store 的最小内存实现，语义与 core/job 的 GormStore 一致（带旧状态命中的迁移）。
type memStore struct {
	mu   sync.Mutex
	jobs map[idgen.ID]*job.Job
	seq  int64
}

func newMemStore() *memStore { return &memStore{jobs: map[idgen.ID]*job.Job{}} }

func (s *memStore) cp(j *job.Job) *job.Job { c := *j; return &c }

func (s *memStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	j.ID = idgen.ID(s.seq)
	s.jobs[j.ID] = s.cp(j)
	return nil
}

func (s *memStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		return s.cp(j), nil
	}
	return nil, job.ErrNotFound
}

func (s *memStore) List(_ context.Context, _ job.Filter) ([]*job.Job, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, s.cp(j))
	}
	return out, int64(len(out)), nil
}

func (s *memStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *memStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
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

func (s *memStore) SetProgress(_ context.Context, id idgen.ID, p int, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.Status == job.StatusRunning {
		j.Progress, j.Message = p, msg
	}
	return nil
}

func (s *memStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *memStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) { return false, nil }
func (s *memStore) Requeue(context.Context, idgen.ID) (bool, error)           { return false, nil }
func (s *memStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.Status, nil
	}
	return "", nil
}
func (s *memStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *memStore) Delete(context.Context, idgen.ID) (bool, error)              { return false, nil }
func (s *memStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) { return nil, nil }

func tctx() context.Context { return tenant.With(context.Background(), 1) }

func newManager(t *testing.T) (*job.Manager, *memStore, storage.Storage) {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st := newMemStore()
	m := job.New(job.Options{Store: st, Files: files, Node: "test", Now: func() time.Time { return fixedNow }})
	return m, st, files
}

func expectKey(j *job.Job) string {
	return storage.ObjectKey(j.TenantID.String(), j.ID.String(), ".xlsx", fixedNow)
}

func readSheet(t *testing.T, files storage.Storage, key, sheet string) [][]string {
	t.Helper()
	obj, err := files.Get(context.Background(), key, nil)
	if err != nil {
		t.Fatalf("读取结果文件失败: %v", err)
	}
	defer func() { _ = obj.Body.Close() }()
	raw, err := io.ReadAll(obj.Body)
	if err != nil {
		t.Fatal(err)
	}
	rd, err := excel.Open(bytes.NewReader(raw), int64(len(raw)), excel.ReadOptions{Sheet: sheet})
	if err != nil {
		t.Fatalf("打开 xlsx 失败: %v", err)
	}
	var rows [][]string
	if err := rd.ReadRows(func(_ int, cells []excel.Cell) error {
		line := make([]string, len(cells))
		for i, c := range cells {
			line[i] = c.String()
		}
		rows = append(rows, line)
		return nil
	}); err != nil {
		t.Fatalf("读取行失败: %v", err)
	}
	return rows
}

// TestRunSuccess 端到端：exportx.Run 用 pkg/excel 写出表头 + 数据行，交给 job.WriteResult 落存储。
func TestRunSuccess(t *testing.T) {
	m, st, files := newManager(t)
	const typ = "exportx_test.success"
	job.Register(typ, func(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
		return Run(ctx, j, report, "台账.xlsx", "数据", []string{"名称", "数量"}, func(sh *excel.Sheet) error {
			report(50, "写入中")
			if err := sh.WriteRow("甲", 1); err != nil {
				return err
			}
			return sh.WriteRow("乙", 2)
		})
	})

	j, err := m.Submit(tctx(), job.Submit{Type: typ, Owner: 1})
	if err != nil {
		t.Fatalf("Submit 错误: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	g, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Status != job.StatusSuccess {
		t.Fatalf("状态=%s error=%s", g.Status, g.Error)
	}
	if g.ResultFile == "" || g.ResultName != "台账.xlsx" || g.ResultSize <= 0 {
		t.Fatalf("结果文件元数据异常: %+v", g)
	}

	rows := readSheet(t, files, g.ResultFile, "数据")
	want := [][]string{{"名称", "数量"}, {"甲", "1"}, {"乙", "2"}}
	if len(rows) != len(want) {
		t.Fatalf("行数=%d，期望 %d (%v)", len(rows), len(want), rows)
	}
	for i := range want {
		if strings.Join(rows[i], ",") != strings.Join(want[i], ",") {
			t.Fatalf("第 %d 行=%v，期望 %v", i, rows[i], want[i])
		}
	}
}

// TestRunWriteError writeRows 返回错误时任务失败，且不留孤儿文件。
func TestRunWriteError(t *testing.T) {
	m, st, files := newManager(t)
	const typ = "exportx_test.fail"
	job.Register(typ, func(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
		return Run(ctx, j, report, "x.xlsx", "s", []string{"h"}, func(sh *excel.Sheet) error {
			if err := sh.WriteRow("row"); err != nil {
				return err
			}
			return errors.New("boom")
		})
	})

	j, err := m.Submit(tctx(), job.Submit{Type: typ, Owner: 1})
	if err != nil {
		t.Fatalf("Submit 错误: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	g, err := st.Get(context.Background(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Status != job.StatusFailed || g.ResultFile != "" {
		t.Fatalf("失败任务=%+v", g)
	}
	if ok, _ := files.Exists(context.Background(), expectKey(j)); ok {
		t.Fatal("失败任务不应留下结果文件")
	}
}

// TestRunNoManager ctx 里没有 job.Manager 时（如导出中心未启用）直接报错，不调用 writeRows。
func TestRunNoManager(t *testing.T) {
	_, err := Run(context.Background(), &job.Job{}, nil, "a.xlsx", "s", []string{"h"}, func(*excel.Sheet) error {
		t.Fatal("存储不可用时不应写数据行")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "result storage unavailable") {
		t.Fatalf("期望存储不可用错误，实际 %v", err)
	}
}

// TestXlsxContentType 常量与官方 xlsx MIME 一致。
func TestXlsxContentType(t *testing.T) {
	const want = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if XlsxContentType != want {
		t.Fatalf("XlsxContentType=%q", XlsxContentType)
	}
}
