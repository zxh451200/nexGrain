package selfcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// permCodeRe 匹配源码里的字面量权限码声明 core.Perm("模块:动作")。
var permCodeRe = regexp.MustCompile(`core\.Perm\(\s*"([^"]+)"\s*\)`)

// routeDeclRe 匹配业务路由声明（r.GET / r.POST / ...）。
var routeDeclRe = regexp.MustCompile(`\br\.(?:GET|POST|PUT|PATCH|DELETE)\(`)

// noRouteModules 是无业务路由的「菜单宿主」模块：只种菜单 / 托管纯前端页，豁免权限码检查。
var noRouteModules = map[string]bool{"monitor": true, "workbench": true}

// TestBusinessPermCodesNamespacedAndUnique 校验业务权限码「前缀 = 模块名 + 全局唯一 + 不与内置重名」。
// 对齐 AGENTS.md §3「权限 core.Perm("<模块>:<动作>")，前缀用你的模块名，不与内置权限码重名」与 docs-biz/01。
func TestBusinessPermCodesNamespacedAndUnique(t *testing.T) {
	root := repoRoot(t)
	modRoot := filepath.Join(root, "internal", "modules")

	builtin := builtinPermCodes(t, filepath.Join(root, "modules"))
	owner := map[string]string{}
	for _, mod := range subDirs(t, modRoot) {
		dir := filepath.Join(modRoot, mod)
		routes := 0
		codes := map[string]bool{}
		for _, f := range filesWithExt(t, dir, ".go") {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatalf("读取 %s 失败: %v", f, err)
			}
			s := string(b)
			routes += len(routeDeclRe.FindAllString(s, -1))
			for _, m := range permCodeRe.FindAllStringSubmatch(s, -1) {
				codes[m[1]] = true
			}
		}
		if len(codes) == 0 {
			if routes > 0 && !noRouteModules[mod] {
				t.Errorf("模块 %q 注册了 %d 条路由但没有 core.Perm 权限码声明", mod, routes)
			}
			continue
		}
		for code := range codes {
			if !strings.HasPrefix(code, mod+":") {
				t.Errorf("模块 %q 的权限码 %q 前缀不是模块名（应形如 %q）", mod, code, mod+":<动作>")
			}
			if prev, ok := owner[code]; ok {
				t.Errorf("权限码 %q 同时被模块 %q 与 %q 声明（须全局唯一）", code, prev, mod)
				continue
			}
			owner[code] = mod
			if from := builtin[code]; from != "" {
				t.Errorf("业务权限码 %q（模块 %q）与内置模块 %q 的权限码重名", code, mod, from)
			}
		}
	}
	if len(owner) == 0 {
		t.Fatal("未发现任何业务权限码")
	}
	t.Logf("业务权限码 %d 个：前缀合规、全局唯一、不与内置重名", len(owner))
}

// builtinPermCodes 扫描框架内置模块目录，返回「权限码 → 来源模块」。
// 只统计字面量声明（模板拼接的权限码扫不到），属尽力而为的额外校验，不会误报。
func builtinPermCodes(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return nil
		}
		mod := strings.Split(filepath.ToSlash(rel), "/")[0]
		for _, m := range permCodeRe.FindAllStringSubmatch(string(b), -1) {
			if out[m[1]] == "" {
				out[m[1]] = mod
			}
		}
		return nil
	})
	return out
}
