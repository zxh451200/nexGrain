package regreport

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// update 控制是否重建 golden 文件：
//
//	go test ./internal/modules/regreport/ -update
var update = flag.Bool("update", false, "重建 golden 文件")

// fixedNow 是所有 golden 用例固定的报文时间（保证签名日期与 zhgxsj 可复现）。
var fixedNow = time.Date(2022, 2, 5, 10, 20, 30, 0, time.UTC)

// goldenPath 返回 testdata 下的 golden 路径。
func goldenPath(name string) string { return filepath.Join("testdata", name) }

// assertGolden 对比 got 与 testdata/<name>；-update 时重建（写入 got 加一个换行）。
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := goldenPath(name)
	if *update {
		if err := os.WriteFile(path, append(append([]byte(nil), got...), '\n'), 0o644); err != nil {
			t.Fatalf("重建 golden 失败: %v", err)
		}
		t.Logf("已重建 golden: %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 golden 失败（可用 -update 重建）: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(got), bytes.TrimSpace(want)) {
		t.Fatalf("与 golden 不一致\n got: %s\nwant: %s\n（确认无误后运行 -update 重建）", got, want)
	}
}

// TestBuildRecord_CzbzDefault 缺省 czbz 为 i（新增），并带上 zhgxsj。
func TestBuildRecord_CzbzDefault(t *testing.T) {
	m := &Regreport{ReportType: "monthly", Period: "2026-09"}
	m.ID = 1234567890123
	rec := BuildRecord(m, "", fixedNow)
	if rec["czbz"] != CzbzInsert {
		t.Fatalf("缺省 czbz 应为 i，实际 %v", rec["czbz"])
	}
	if rec["zhgxsj"] != fixedNow.Format(TimeLayout) {
		t.Fatalf("zhgxsj=%v", rec["zhgxsj"])
	}
	if rec["reportId"] != "1234567890123" || rec["reportType"] != "monthly" || rec["period"] != "2026-09" {
		t.Fatalf("业务字段缺失: %+v", rec)
	}
}

// TestBuildRecord_ExplicitCzbz 显式 czbz（i/u/d）应被保留。
func TestBuildRecord_ExplicitCzbz(t *testing.T) {
	m := &Regreport{}
	m.ID = 1
	for _, c := range []string{CzbzInsert, CzbzUpdate, CzbzDelete} {
		if got := BuildRecord(m, c, fixedNow)["czbz"]; got != c {
			t.Fatalf("czbz=%v 期望 %s", got, c)
		}
	}
}

// TestBuildRecord_Nil 空实体返回空记录，不 panic。
func TestBuildRecord_Nil(t *testing.T) {
	if got := BuildRecord(nil, "", fixedNow); len(got) != 0 {
		t.Fatalf("nil 实体应返回空记录，实际 %+v", got)
	}
}
