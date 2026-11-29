package selfcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// menuHostModules 是无同名前端页面的“菜单宿主 / 调度宿主”模块（只种菜单、托管其它页面，
// 或只启动定时调度），豁免“模块必须有同名页面”检查。scheduler 是调度宿主：无业务表、无接口、无同名页面。
var menuHostModules = map[string]bool{"monitor": true, "scheduler": true}

// repoRoot 由本文件位置反推仓库根（internal/selfcheck/ -> 根）。
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func entries(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取目录失败 %s: %v", dir, err)
	}
	return ents
}

func subDirs(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, e := range entries(t, dir) {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func filesWithExt(t *testing.T, dir, ext string) []string {
	t.Helper()
	var out []string
	for _, e := range entries(t, dir) {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// TestBusinessModuleRegistryConsistency 校验业务模块目录与 modules.go 的空导入集合双向一致。
func TestBusinessModuleRegistryConsistency(t *testing.T) {
	root := repoRoot(t)
	modDir := filepath.Join(root, "internal", "modules")
	dirs := subDirs(t, modDir)

	raw, err := os.ReadFile(filepath.Join(modDir, "modules.go"))
	if err != nil {
		t.Fatalf("读取 modules.go 失败: %v", err)
	}
	re := regexp.MustCompile(`nextgrain--git/internal/modules/([A-Za-z0-9_]+)`)
	declared := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
		declared[m[1]] = true
	}

	dirSet := map[string]bool{}
	for _, d := range dirs {
		dirSet[d] = true
		if !declared[d] {
			t.Errorf("模块目录 %q 未在 modules.go 注册（缺空导入）", d)
		}
	}
	for name := range declared {
		if !dirSet[name] {
			t.Errorf("modules.go 引用了不存在的模块目录 %q", name)
		}
	}
	if len(dirs) == 0 {
		t.Fatal("未发现任何业务模块目录")
	}
	t.Logf("业务模块目录 %d 个，全部已在 modules.go 注册", len(dirs))
}

// TestBusinessModulesRegisterAndName 校验每个业务模块目录都有 init 注册与 Name()。
func TestBusinessModulesRegisterAndName(t *testing.T) {
	root := repoRoot(t)
	modDir := filepath.Join(root, "internal", "modules")
	for _, name := range subDirs(t, modDir) {
		dir := filepath.Join(modDir, name)
		reg, nm := false, false
		for _, f := range filesWithExt(t, dir, ".go") {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatalf("读取 %s 失败: %v", f, err)
			}
			s := string(b)
			if strings.Contains(s, "core.RegisterBuiltin(") {
				reg = true
			}
			if strings.Contains(s, "Name() string") {
				nm = true
			}
		}
		if !reg {
			t.Errorf("模块 %q 未在其包的 init() 里调用 core.RegisterBuiltin", name)
		}
		if !nm {
			t.Errorf("模块 %q 缺少 Name() string", name)
		}
	}
}

// migrateNameRe 匹配业务迁移文件名 NNN_name.sql。
var migrateNameRe = regexp.MustCompile(`^(\d{3})_[a-z0-9_]+\.sql$`)

// businessEngines 是业务迁移必须齐全的引擎（dm 为暂缓存档，同样要求齐全）。
var businessEngines = []string{"mysql", "mariadb", "postgres", "dm"}

// TestBusinessMigrationsParity 校验四引擎业务迁移文件集完全一致。
func TestBusinessMigrationsParity(t *testing.T) {
	root := repoRoot(t)
	sets := map[string]map[string]bool{}
	for _, e := range businessEngines {
		dir := filepath.Join(root, "migrations", "business", e)
		set := map[string]bool{}
		for _, f := range filesWithExt(t, dir, ".sql") {
			set[f] = true
		}
		if len(set) == 0 {
			t.Fatalf("引擎 %s 无业务迁移文件（%s）", e, dir)
		}
		sets[e] = set
	}
	base := sets[businessEngines[0]]
	for _, e := range businessEngines[1:] {
		set := sets[e]
		for f := range base {
			if !set[f] {
				t.Errorf("引擎 %s 缺少迁移 %s", e, f)
			}
		}
		for f := range set {
			if !base[f] {
				t.Errorf("引擎 %s 多出迁移 %s（%s 无）", e, f, businessEngines[0])
			}
		}
	}
	t.Logf("四引擎业务迁移各 %d 份，文件集一致", len(base))
}

// TestBusinessMigrationsNumbering 校验迁移文件名规范且编号唯一、连续（001..N）。
func TestBusinessMigrationsNumbering(t *testing.T) {
	root := repoRoot(t)
	for _, e := range businessEngines {
		dir := filepath.Join(root, "migrations", "business", e)
		names := filesWithExt(t, dir, ".sql")
		seen := map[int]string{}
		for _, n := range names {
			m := migrateNameRe.FindStringSubmatch(n)
			if m == nil {
				t.Errorf("引擎 %s 迁移名不合规（应为 NNN_name.sql）: %s", e, n)
				continue
			}
			num, _ := strconv.Atoi(m[1])
			if prev, dup := seen[num]; dup {
				t.Errorf("引擎 %s 迁移编号 %03d 重复: %s 与 %s", e, num, prev, n)
			}
			seen[num] = n
		}
		for i := 1; i <= len(names); i++ {
			if _, ok := seen[i]; !ok {
				t.Errorf("引擎 %s 迁移编号不连续：缺 %03d", e, i)
			}
		}
	}
}

// dmlStmtRe 匹配以 DML 关键字开头的语句（迁移里禁止写 DML）。
var dmlStmtRe = regexp.MustCompile(`(?i)^(insert|update|delete|replace|truncate|call|merge)\b`)

// TestBusinessMigrationsHaveNoDML 校验业务迁移不含 INSERT/UPDATE/DELETE 等 DML（去掉行注释后按语句起始判定）。
func TestBusinessMigrationsHaveNoDML(t *testing.T) {
	root := repoRoot(t)
	for _, e := range businessEngines {
		dir := filepath.Join(root, "migrations", "business", e)
		for _, f := range filesWithExt(t, dir, ".sql") {
			b, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatalf("读取 %s 失败: %v", f, err)
			}
			for i, line := range strings.Split(string(b), "\n") {
				code := line
				if idx := strings.Index(code, "--"); idx >= 0 {
					code = code[:idx]
				}
				if dmlStmtRe.MatchString(strings.TrimSpace(code)) {
					t.Errorf("%s/%s:%d 迁移不应包含 DML: %s", e, f, i+1, strings.TrimSpace(line))
				}
			}
		}
	}
}

// TestFrontendPagesHaveRoute 校验每个前端页面目录都有 route.tsx（自动发现路由的前提）。
func TestFrontendPagesHaveRoute(t *testing.T) {
	root := repoRoot(t)
	pagesDir := filepath.Join(root, "web", "src", "pages")
	pages := subDirs(t, pagesDir)
	if len(pages) == 0 {
		t.Fatal("未发现任何前端页面目录")
	}
	for _, p := range pages {
		if _, err := os.Stat(filepath.Join(pagesDir, p, "route.tsx")); err != nil {
			t.Errorf("页面 %q 缺少 route.tsx（路由不会被自动发现）", p)
		}
	}
	t.Logf("前端页面 %d 个，均有 route.tsx", len(pages))
}

// TestModulesHaveFrontendPage 校验每个业务模块都有同名前端页面（菜单宿主模块豁免，见 menuHostModules）。
func TestModulesHaveFrontendPage(t *testing.T) {
	root := repoRoot(t)
	modules := subDirs(t, filepath.Join(root, "internal", "modules"))
	pages := map[string]bool{}
	for _, p := range subDirs(t, filepath.Join(root, "web", "src", "pages")) {
		pages[p] = true
	}
	for _, m := range modules {
		if menuHostModules[m] {
			continue
		}
		if !pages[m] {
			t.Errorf("业务模块 %q 没有同名前端页面 web/src/pages/%s", m, m)
		}
	}
}

// routeCallRe 匹配 r.<METHOD>("<literal>") 形式的路由注册。
// 业务模块统一注册到 /api/v1 根分组、无子分组、也不用 d.Public/d.Admin（已核实），
// 故可把「字面量路径」直接当作完整路径做跨模块唯一性校验。
var routeCallRe = regexp.MustCompile(`\.(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\("([^"]+)"`)

// TestBusinessRoutePathsUnique 校验业务模块间不存在重复的 method+path（gin 重复注册会 panic）。
// 各模块自带「路由注册门禁」只在各自 engine 内自检，本门禁补上跨模块这一维度。
func TestBusinessRoutePathsUnique(t *testing.T) {
	root := repoRoot(t)
	modDir := filepath.Join(root, "internal", "modules")
	type loc struct {
		file string
		line int
	}
	seen := map[string]loc{}
	total := 0
	for _, name := range subDirs(t, modDir) {
		dir := filepath.Join(modDir, name)
		for _, f := range filesWithExt(t, dir, ".go") {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatalf("读取 %s 失败: %v", f, err)
			}
			rel := "internal/modules/" + name + "/" + f
			for _, m := range routeCallRe.FindAllSubmatchIndex(b, -1) {
				method := string(b[m[2]:m[3]])
				route := string(b[m[4]:m[5]])
				line := 1 + bytes.Count(b[:m[0]], []byte("\n"))
				key := method + " " + route
				total++
				if prev, dup := seen[key]; dup {
					t.Errorf("路由重复注册（gin 同 method+path 会 panic）：%s，%s:%d 与 %s:%d", key, prev.file, prev.line, rel, line)
					continue
				}
				seen[key] = loc{file: rel, line: line}
			}
		}
	}
	if total == 0 {
		t.Fatal("未扫描到任何路由注册")
	}
	t.Logf("业务模块路由注册 %d 处（去重后 %d 条 method+path），无重复", total, len(seen))
}
