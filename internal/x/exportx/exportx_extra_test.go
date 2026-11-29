package exportx

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"nextgrain--git/core/job"
	"nextgrain--git/pkg/excel"
)

// oversizedHeader 构造一个必然让 pkg/excel 建表失败的巨大表头：
// sharedStrings 表默认上限 64MB（MaxStringBytes），
// 单个单元格文本上限 MaxCellRunes=32767 个字符，
// 因此用 2048 个互不相同、各 32767 字符的表头列即可在 NewSheet 内
// （写入表头单元格、登记 sharedStrings 时）确定性触发 ErrTooLarge。
func oversizedHeader() []string {
	const (
		cellRunes  = 32767 // 与 pkg/excel.MaxCellRunes 一致
		cellCount  = 2048  // 2048*(32767+16) > 64<<20
		uniqueTail = 6
	)
	h := make([]string, cellCount)
	for i := range h {
		h[i] = strings.Repeat("h", cellRunes-uniqueTail) + fmt.Sprintf("%06d", i)
	}
	return h
}

// TestRunNewSheetError NewSheet 失败时（表头超出 excel 资源限制），
// writeRows 不应被调用，任务标记失败且不产生结果文件。
func TestRunNewSheetError(t *testing.T) {
	m, st, _ := newManager(t)
	const typ = "exportx_test.sheet_error"
	header := oversizedHeader()
	job.Register(typ, func(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
		return Run(ctx, j, report, "x.xlsx", "s", header, func(*excel.Sheet) error {
			t.Error("NewSheet 失败时不应调用 writeRows")
			return nil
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
	if g.Status != job.StatusFailed {
		t.Fatalf("NewSheet 失败应让任务失败，实际 status=%s error=%s", g.Status, g.Error)
	}
	if g.ResultFile != "" {
		t.Fatalf("失败任务不应有结果文件: %q", g.ResultFile)
	}
}
