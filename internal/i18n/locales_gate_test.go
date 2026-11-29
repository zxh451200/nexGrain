package i18n

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadKeysErrors 覆盖 LoadKeys 的两条错误路径：文件不存在（os.ReadFile 失败）
// 与内容不是合法 JSON（json.Unmarshal 失败）。
func TestLoadKeysErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadKeys(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("读取不存在的文件应返回错误")
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{ not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadKeys(bad)
	if err == nil {
		t.Fatalf("非法 JSON 应返回错误，实际 %v", got)
	}
}

// TestFindRepoRootAboveMissing 覆盖向上查找到盘根仍无 go.mod 的分支。
func TestFindRepoRootAboveMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if root, err := FindRepoRoot(dir); err == nil {
		t.Fatalf("%s 之上不应找到 go.mod，实际 %q", dir, root)
	}
}

// TestFindRepoRootInvalidPath 覆盖 filepath.Abs 失败的分支：
// Windows 上含 NUL 的路径非法（syscall.FullPath 返回 invalid argument）。
func TestFindRepoRootInvalidPath(t *testing.T) {
	if root, err := FindRepoRoot("\x00"); err == nil {
		t.Fatalf("非法路径应返回错误，实际 %q", root)
	}
}

// TestDiscoverLocaleDirsReadDirError 覆盖 web/src/pages 不可读（目录不存在）的错误分支。
func TestDiscoverLocaleDirsReadDirError(t *testing.T) {
	if got, err := DiscoverLocaleDirs(t.TempDir()); err == nil {
		t.Fatalf("缺少 web/src/pages 应返回错误，实际 %+v", got)
	}
}

// TestLocaleParityOnTempTree 在隔离的临时目录里验证门禁行为：
// 同一目录下 zh-CN 与 en-US 键集合不对齐时能被 LoadKeys + DiffKeys 检出，
// 且只含单侧语言的目录被 DiscoverLocaleDirs 忽略。
func TestLocaleParityOnTempTree(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("web/src/locales/zh-CN.json", `{"a":"1","b":"2"}`)
	write("web/src/locales/en-US.json", `{"a":"A","c":"C"}`)
	// 只含 zh-CN 的目录应被忽略（不算一个待校验目录）。
	write("web/src/pages/half/locales/zh-CN.json", `{"x":"1"}`)

	dirs, err := DiscoverLocaleDirs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 || dirs[0].Label != "web/src/locales" {
		t.Fatalf("应只发现全局目录，实际 %+v", dirs)
	}
	zh, err := LoadKeys(dirs[0].ZhCN)
	if err != nil {
		t.Fatal(err)
	}
	en, err := LoadKeys(dirs[0].EnUS)
	if err != nil {
		t.Fatal(err)
	}
	missingInEn, missingInZh := DiffKeys(zh, en)
	if len(missingInEn) != 1 || missingInEn[0] != "b" {
		t.Fatalf("missingInEn = %v", missingInEn)
	}
	if len(missingInZh) != 1 || missingInZh[0] != "c" {
		t.Fatalf("missingInZh = %v", missingInZh)
	}
}
