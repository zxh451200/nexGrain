package i18n

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFlattenKeys(t *testing.T) {
	v := map[string]any{
		"a": "x",
		"b": map[string]any{"c": "y", "d": map[string]any{"e": "z"}},
	}
	got := FlattenKeys(v)
	want := map[string]string{"a": "x", "b.c": "y", "b.d.e": "z"}
	if len(got) != len(want) {
		t.Fatalf("len(got)=%d want %d (%v)", len(got), len(want), got)
	}
	for k, wantVal := range want {
		if got[k] != wantVal {
			t.Errorf("key %q = %q, want %q", k, got[k], wantVal)
		}
	}
}

func TestDiffKeys(t *testing.T) {
	zh := map[string]string{"a": "1", "b": "2"}
	en := map[string]string{"a": "A", "c": "C"}
	missingInEn, missingInZh := DiffKeys(zh, en)
	if len(missingInEn) != 1 || missingInEn[0] != "b" {
		t.Errorf("missingInEn = %v, want [b]", missingInEn)
	}
	if len(missingInZh) != 1 || missingInZh[0] != "c" {
		t.Errorf("missingInZh = %v, want [c]", missingInZh)
	}
}

// TestLocaleParity 是提交前门禁：遍历全局与各页 locales，校验 zh-CN / en-US 键集合一致。
func TestLocaleParity(t *testing.T) {
	root, err := FindRepoRoot("")
	if err != nil {
		t.Fatalf("find repo root: %v", err)
	}
	dirs, err := DiscoverLocaleDirs(root)
	if err != nil {
		t.Fatalf("discover locale dirs: %v", err)
	}
	if len(dirs) == 0 {
		t.Fatalf("no locale dirs found under %s", root)
	}
	for _, d := range dirs {
		zh, err := LoadKeys(d.ZhCN)
		if err != nil {
			t.Errorf("%s: load zh-CN: %v", d.Label, err)
			continue
		}
		en, err := LoadKeys(d.EnUS)
		if err != nil {
			t.Errorf("%s: load en-US: %v", d.Label, err)
			continue
		}
		missingInEn, missingInZh := DiffKeys(zh, en)
		if len(missingInEn) > 0 || len(missingInZh) > 0 {
			t.Errorf("%s: zh 有而 en 缺 %v；en 有而 zh 缺 %v", d.Label, missingInEn, missingInZh)
		}
	}
	t.Logf("checked %d locale dirs", len(dirs))
}

func TestDiscoverLocaleDirsFromTempTree(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{
		"web/src/locales",
		"web/src/pages/alpha/locales",
		"web/src/pages/beta/locales",
		"web/src/pages/empty", // 无 locales 子目录，应被忽略
	} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p string) {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"web/src/locales", "web/src/pages/alpha/locales", "web/src/pages/beta/locales"} {
		write(d + "/zh-CN.json")
		write(d + "/en-US.json")
	}
	got, err := DiscoverLocaleDirs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len=%d want 3: %+v", len(got), got)
	}
	if got[0].Label != "web/src/locales" {
		t.Errorf("label[0]=%q", got[0].Label)
	}
}
