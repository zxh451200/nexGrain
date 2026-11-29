// 本文件补齐 report 中仍未覆盖的分支：
//  1. export_async.go 内层闭包（ExportJob 的循环体）：用内存 job.Store + Manager.RunOnce 真跑一次；
//  2. official_compare.go 的纯函数分支（全角空格 / 无数字表样 / 名称判等 / 无中文 / 越界取值 /
//     CSV 双引号转义 / 空单元格分类 / 归属推断 / 仅表样编号行跳过）；
//  3. CompareOfficialTemplates 的差异分组（≥2 条 NameDiff / MissingInOur 触发排序、
//     未命中内置表样的 theirs-only 分组）。
//
// 只新增测试，不改任何生产代码。
package report

import (
	"context"
	"errors"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/gorm"

	"nextgrain--git/core/job"
	"nextgrain--git/core/storage"
	"nextgrain--git/pkg/idgen"
)

// gapReportStore 是 core/job.Store 的最小内存实现，语义与 core/job.GormStore 一致，
// 只保留驱动一次任务所需的状态迁移，用于在单测里跑通真实的 worker。
type gapReportStore struct {
	mu       sync.Mutex
	j        *job.Job
	finished *job.Job
}

func (s *gapReportStore) Insert(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *j
	c.ID = idgen.ID(1)
	s.j = &c
	return nil
}

func (s *gapReportStore) Get(_ context.Context, id idgen.ID) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.ID != id {
		return nil, job.ErrNotFound
	}
	c := *s.j
	return &c, nil
}

func (s *gapReportStore) List(context.Context, job.Filter) ([]*job.Job, int64, error) {
	return nil, 0, nil
}

func (s *gapReportStore) CountActive(context.Context, idgen.ID) (int64, error) { return 0, nil }

func (s *gapReportStore) Claim(_ context.Context, _ []string, node string, now time.Time) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.j.Status != job.StatusQueued {
		return nil, nil
	}
	s.j.Status, s.j.Node, s.j.StartedAt = job.StatusRunning, node, &now
	c := *s.j
	return &c, nil
}

func (s *gapReportStore) SetProgress(context.Context, idgen.ID, int, string) error { return nil }

func (s *gapReportStore) Finish(_ context.Context, id idgen.ID, status string, res job.ResultFile, errMsg string, now time.Time) (bool, error) {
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

func (s *gapReportStore) Cancel(context.Context, idgen.ID, time.Time) (bool, error) {
	return false, nil
}
func (s *gapReportStore) Requeue(context.Context, idgen.ID) (bool, error) { return false, nil }
func (s *gapReportStore) Status(_ context.Context, id idgen.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j != nil && s.j.ID == id {
		return s.j.Status, nil
	}
	return "", nil
}
func (s *gapReportStore) ResetRunning(context.Context, string, string, time.Time) (int64, error) {
	return 0, nil
}
func (s *gapReportStore) Delete(context.Context, idgen.ID) (bool, error) { return false, nil }
func (s *gapReportStore) Expired(context.Context, time.Time, int) ([]*job.Job, error) {
	return nil, nil
}

// gapReportManager 建一个带结果存储的 job.Manager（不自启 worker，靠 RunOnce 驱动）。
func gapReportManager(t *testing.T, st job.Store) *job.Manager {
	t.Helper()
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("建本地存储失败: %v", err)
	}
	fixed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	return job.New(job.Options{Store: st, Files: files, Node: "test", Now: func() time.Time { return fixed }})
}

func gapReportRow() *sqlmock.Rows {
	now := time.Date(2026, 10, 22, 8, 0, 0, 0, time.UTC)
	return reportRows().AddRow(int64(1), now, now, int64(1), "日报", "daily", "2026-10-22", "generated", now)
}

// gapRunReportExport 提交并驱动一次 report.export 任务，返回内存 store 供断言。
func gapRunReportExport(t *testing.T, db *gorm.DB, params exportParams) *gapReportStore {
	t.Helper()
	st := &gapReportStore{}
	m := gapReportManager(t, st)
	job.Register(jobTypeReportExport, NewService(db).ExportJob)
	prev := job.Default()
	job.SetDefault(m)
	t.Cleanup(func() { job.SetDefault(prev) })

	if _, err := m.Submit(tenantCtx(), job.Submit{Type: jobTypeReportExport, Owner: 1, Params: params}); err != nil {
		t.Fatalf("Submit 出错: %v", err)
	}
	if !m.RunOnce() {
		t.Fatal("应执行到刚提交的任务")
	}
	return st
}

// TestGapReportExportJobSuccess 分页读到 1 行：写出表头 + 数据行，落结果文件，任务成功。
func TestGapReportExportJobSuccess(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `report`").WillReturnRows(gapReportRow())

	st := gapRunReportExport(t, db, exportParams{})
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

// TestGapReportExportJobBreakWhenEmpty 计数为正但查询无行：跳出循环，产出仅表头的空表，任务成功。
func TestGapReportExportJobBreakWhenEmpty(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(2)))
	mock.ExpectQuery("FROM `report`").WillReturnRows(reportRows())

	st := gapRunReportExport(t, db, exportParams{})
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("空结果也应成功: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGapReportExportJobFindError 循环内分页查询失败：任务失败。
func TestGapReportExportJobFindError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `report`").WillReturnError(errors.New("boom"))

	st := gapRunReportExport(t, db, exportParams{})
	if st.finished == nil || st.finished.Status != job.StatusFailed {
		t.Fatalf("分页查询失败应让任务失败: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestGapReportExportJobKeyword 带关键字的分页查询：Count / Find 语句含 LIKE 条件，任务仍成功。
func TestGapReportExportJobKeyword(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report` WHERE (title LIKE ? OR kind LIKE ? OR period LIKE ? OR status LIKE ?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery("FROM `report`").WillReturnRows(gapReportRow())

	st := gapRunReportExport(t, db, exportParams{Keyword: "日报"})
	if st.finished == nil || st.finished.Status != job.StatusSuccess {
		t.Fatalf("带关键字导出应成功: %+v", st.finished)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---------- official_compare.go 纯函数分支 ----------

func TestGapOfficialCompareHelpers(t *testing.T) {
	// toHalfWidth：全角空格 -> 半角空格。
	if got := toHalfWidth("a\u3000b"); got != "a b" {
		t.Fatalf("toHalfWidth 全角空格=%q", got)
	}
	// normalizeCompareTable：无 4 位数字退化为小写串；纯空白返回空。
	if got := normalizeCompareTable(" Official-ABC "); got != "official-abc" {
		t.Fatalf("normalizeCompareTable=%q", got)
	}
	if got := normalizeCompareTable("   "); got != "" {
		t.Fatalf("空白表样应返回空，实际 %q", got)
	}
	// namesEquivalent：甲方名称为空按一致；不同名称不一致。
	if !namesEquivalent("单位代码", "  ") {
		t.Fatal("甲方名称为空应视为一致")
	}
	if namesEquivalent("单位代码", "单位名称") {
		t.Fatal("不同名称不应视为一致")
	}
	// hasCJK：纯 ASCII 返回 false，含中文返回 true。
	if hasCJK("abc123") {
		t.Fatal("无中文应返回 false")
	}
	if !hasCJK("小麦") {
		t.Fatal("含中文应返回 true")
	}
	// cellAt：越界（含负下标）返回空串。
	if cellAt([]string{"a"}, -1) != "" || cellAt([]string{"a"}, 5) != "" {
		t.Fatal("越界应返回空串")
	}
	// splitCompareCSVLine："" 转义为一个双引号。
	fields := splitCompareCSVLine("a,\"b\"\"c\",d")
	if len(fields) != 3 || fields[0] != "a" || fields[1] != "b\"c" || fields[2] != "d" {
		t.Fatalf("splitCompareCSVLine=%q", fields)
	}
	// classifyCompareRow：空单元格跳过，其余按特征归类。
	row := classifyCompareRow([]string{"", "1101", "dwdm", "单位代码"})
	if row.Table != "1101" || row.Code != "dwdm" || row.Name != "单位代码" {
		t.Fatalf("classifyCompareRow=%+v", row)
	}
	// inferCompareTableKey：已给表样原样保留；多候选返回空；唯一候选返回该候选。
	if inferCompareTableKey("keep", nil) != "keep" {
		t.Fatal("已给表样应原样保留")
	}
	if inferCompareTableKey("", []string{"a", "b"}) != "" {
		t.Fatal("多候选应返回空")
	}
	if inferCompareTableKey("", []string{"x", "x"}) != "x" {
		t.Fatal("唯一候选应返回该候选")
	}
}

// TestGapParseOfficialCompareCSVSkipTableOnly 仅含表样编号（无字段标识 / 中文名称）的行应被跳过。
func TestGapParseOfficialCompareCSVSkipTableOnly(t *testing.T) {
	rows := ParseOfficialCompareCSV("1101")
	if len(rows) != 0 {
		t.Fatalf("仅表样编号的行应被跳过，实际 %+v", rows)
	}
}

// ---------- CompareOfficialTemplates 差异分组 ----------

// TestGapOfficialCompareDiffs 构造「2 条改名 + 2 条我方缺失 + 2 条我方多出 + 1 张未知表样」，
// 触发 NameDiff / MissingInOur 的排序比较器与 theirs-only 分组分支。
func TestGapOfficialCompareDiffs(t *testing.T) {
	tpl := OfficialTemplates()[0]
	var rows []OfficialCompareRow
	last := len(tpl.Columns)
	for i, c := range tpl.Columns {
		switch {
		case i < 2: // 前两列改名 -> NameDiff
			rows = append(rows, OfficialCompareRow{Table: tpl.Interface, Code: c.Key, Name: c.Title + "（甲方）"})
		case i < last-2: // 中间列完全一致 -> Matched
			rows = append(rows, OfficialCompareRow{Table: tpl.Interface, Code: c.Key, Name: c.Title})
		default: // 末尾两列不提供 -> ExtraInOurs
		}
	}
	rows = append(rows,
		OfficialCompareRow{Table: tpl.Interface, Code: "jf_a", Name: "甲方新增字段A"},
		OfficialCompareRow{Table: tpl.Interface, Code: "jf_b", Name: "甲方新增字段B"},
		OfficialCompareRow{Table: "9999", Code: "zzz", Name: "未知表样字段"},
	)

	res, err := CompareOfficialTemplates(rows)
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	g := officialCompareGroup(t, res, "1101")
	if len(g.NameDiff) != 2 {
		t.Fatalf("nameDiff 应 2 条: %+v", g.NameDiff)
	}
	if len(g.MissingInOur) != 2 {
		t.Fatalf("missingInOur 应 2 条: %+v", g.MissingInOur)
	}
	if len(g.ExtraInOurs) != 2 {
		t.Fatalf("extraInOurs 应 2 条: %+v", g.ExtraInOurs)
	}
	if len(g.Matched) != last-4 {
		t.Fatalf("matched 应 %d 条: %+v", last-4, g.Matched)
	}
	g2 := officialCompareGroup(t, res, "9999")
	if len(g2.MissingInOur) != 1 || g2.MissingInOur[0].Code != "zzz" {
		t.Fatalf("未知表样的甲方字段应落 missingInOur: %+v", g2)
	}
}
