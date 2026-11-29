package modules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// permRef 记录一次 core.Perm("...") 字面量调用在源码中的位置与归属。
type permRef struct {
	code  string // 权限码（已 Unquote）
	file  string // 相对仓库根的路径，统一用正斜杠
	line  int    // 行号
	zone  string // 分区：internal / framework / other
	owner string // 归属单元（所在目录相对路径），用于判断“同一模块内重复是否算冲突”
}

// loc 返回 “相对路径:行号”，用于失败提示。
func (r permRef) loc() string { return r.file + ":" + strconv.Itoa(r.line) }

// findRepoRoot 从测试运行目录用 os.Getwd() 逐级向上查找含 go.mod 的仓库根。
func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("获取工作目录失败: %v", err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("向上查找未找到 go.mod，起点: %s", dir)
		}
		dir = parent
	}
}

// scanSkipDir 判断遍历时应跳过的目录名：依赖、版本库、前端、数据、业务文档。
func scanSkipDir(name string) bool {
	switch name {
	case "node_modules", ".git", "web", "data", "docs-biz":
		return true
	}
	return false
}

// zoneOf 按仓库根相对路径给文件分区：internal 为业务区；core/modules 为框架区；其余为 other。
func zoneOf(rel string) string {
	switch {
	case rel == "internal" || strings.HasPrefix(rel, "internal/"):
		return "internal"
	case rel == "core" || strings.HasPrefix(rel, "core/"),
		rel == "modules" || strings.HasPrefix(rel, "modules/"):
		return "framework"
	default:
		return "other"
	}
}

// collectPerms 用 go/parser 解析各根目录下所有 .go 文件（跳过 _test.go），
// 用 ast.Inspect 提取 X.Perm("字面量") 形式的权限码；纯静态分析，不做类型检查。
func collectPerms(t *testing.T, repoRoot string, roots []string) []permRef {
	t.Helper()
	fset := token.NewFileSet()
	var refs []permRef

	for _, name := range roots {
		base := filepath.Join(repoRoot, name)
		walkErr := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if scanSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			f, perr := parser.ParseFile(fset, p, nil, 0)
			if perr != nil {
				// 单个文件解析失败只提示，不影响其余文件；本仓库正常应为可解析。
				t.Logf("跳过无法解析的文件 %s: %v", p, perr)
				return nil
			}
			rel, rerr := filepath.Rel(repoRoot, p)
			if rerr != nil {
				rel = p
			}
			rel = filepath.ToSlash(rel)
			zone := zoneOf(rel)
			owner := path.Dir(rel)
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel == nil || sel.Sel.Name != "Perm" || len(call.Args) == 0 {
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				code, uerr := strconv.Unquote(lit.Value)
				if uerr != nil {
					return true
				}
				refs = append(refs, permRef{
					code:  code,
					file:  rel,
					line:  fset.Position(call.Pos()).Line,
					zone:  zone,
					owner: owner,
				})
				return true
			})
			return nil
		})
		if walkErr != nil {
			t.Fatalf("遍历 %s 失败: %v", base, walkErr)
		}
	}
	return refs
}

// groupByCode 把引用按权限码聚合，便于后续断言。
func groupByCode(refs []permRef) map[string][]permRef {
	m := make(map[string][]permRef)
	for _, r := range refs {
		m[r.code] = append(m[r.code], r)
	}
	return m
}

// ownersOf 返回一个权限码出现过的全部归属单元（去重、排序）。
func ownersOf(list []permRef) []string {
	set := make(map[string]struct{})
	for _, r := range list {
		set[r.owner] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for o := range set {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}

// locsOf 返回全部出现的 “相对路径:行号”（排序）。
func locsOf(list []permRef) []string {
	out := make([]string, 0, len(list))
	for _, r := range list {
		out = append(out, r.loc())
	}
	sort.Strings(out)
	return out
}

// codesOf 返回 map 中的全部权限码（排序）。
func codesOf(m map[string][]permRef) []string {
	out := make([]string, 0, len(m))
	for code := range m {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

// TestPermCodesGloballyUnique 权限码全局唯一门禁（纯静态分析）：
//
//	(a) internal/ 业务区的权限码不得跨模块重复（同一模块内为多条路由复用同一码属正常）；
//	(b) internal/ 业务区的权限码不得与框架区(core/、modules/)已有权限码冲突。
//
// 框架区内部自重复仅用 t.Logf 提示，不算失败（历史遗留）。
func TestPermCodesGloballyUnique(t *testing.T) {
	repoRoot := findRepoRoot(t)
	refs := collectPerms(t, repoRoot, []string{"core", "modules", "internal", "plugins"})

	var internalRefs, frameworkRefs, otherRefs []permRef
	for _, r := range refs {
		switch r.zone {
		case "internal":
			internalRefs = append(internalRefs, r)
		case "framework":
			frameworkRefs = append(frameworkRefs, r)
		default:
			otherRefs = append(otherRefs, r)
		}
	}
	internalByCode := groupByCode(internalRefs)
	frameworkByCode := groupByCode(frameworkRefs)

	// (a) internal 区跨模块重复：同一权限码被两个及以上归属单元定义。
	for _, code := range codesOf(internalByCode) {
		list := internalByCode[code]
		if owners := ownersOf(list); len(owners) > 1 {
			t.Errorf("internal 区权限码重复: %q 被多个模块定义 (%s)，位置: %s",
				code, strings.Join(owners, ", "), strings.Join(locsOf(list), ", "))
		}
	}

	// (b) internal 与框架区冲突。
	for _, code := range codesOf(internalByCode) {
		if len(frameworkByCode[code]) == 0 {
			continue
		}
		locs := append(locsOf(internalByCode[code]), locsOf(frameworkByCode[code])...)
		sort.Strings(locs)
		t.Errorf("internal 区权限码与框架区冲突: %q，位置: %s", code, strings.Join(locs, ", "))
	}

	// 框架区内部重复：仅提示。
	for _, code := range codesOf(frameworkByCode) {
		list := frameworkByCode[code]
		if owners := ownersOf(list); len(owners) > 1 {
			t.Logf("框架区权限码自重复(忽略): %q 被多个模块定义 (%s)，位置: %s",
				code, strings.Join(owners, ", "), strings.Join(locsOf(list), ", "))
		}
	}

	t.Logf("扫描权限码调用: 共 %d 处 (internal=%d, framework=%d, other=%d)，去重后 internal=%d, framework=%d",
		len(refs), len(internalRefs), len(frameworkRefs), len(otherRefs), len(internalByCode), len(frameworkByCode))
}

// codeLitRef 记录一次“权限码字面量”的出现，来源有三：
//  1. core.Perm("...") 调用；
//  2. 结构体字面量里的 `Perm: "..."`（菜单 / 按钮权限种子）；
//  3. 名为 Perm* 的常量 / 变量声明（如 monitor 的 `const PermScreen = "monitor:screen"`）。
//
// 注意：菜单业务键 `Code:`（如 `menu:workbench`、内置 `menu:jobs`）是无权限菜单的标识，不是权限码，故不参与前缀校验。
type codeLitRef struct {
	code  string
	file  string
	line  int
	owner string // 模块目录名：internal/modules/<owner>
}

// permScanRoots 是权限码扫描的仓库根目录（业务区 + 框架区）。
var permScanRoots = []string{"core", "modules", "internal", "plugins"}

// collectPermLiterals 扫描上述根目录下的非测试 Go 文件，提取三类权限码字面量：
// core.Perm / auth.RegisterPerm 调用、`Perm:` 字段、`Perm*` 常量声明。
// owner 仅对 internal/modules/<名> 下的字面量赋值，用于“前缀=模块名”门禁。
func collectPermLiterals(t *testing.T, repoRoot string) []codeLitRef {
	t.Helper()
	fset := token.NewFileSet()
	var out []codeLitRef
	for _, rootName := range permScanRoots {
		base := filepath.Join(repoRoot, rootName)
		walkErr := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if scanSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			f, perr := parser.ParseFile(fset, p, nil, 0)
			if perr != nil {
				t.Logf("跳过无法解析的文件 %s: %v", p, perr)
				return nil
			}
			rel, _ := filepath.Rel(repoRoot, p)
			rel = filepath.ToSlash(rel)
			owner := ""
			if parts := strings.Split(rel, "/"); len(parts) >= 3 && parts[0] == "internal" && parts[1] == "modules" {
				owner = parts[2]
			}
			add := func(code string, pos token.Pos) {
				out = append(out, codeLitRef{code: code, file: rel, line: fset.Position(pos).Line, owner: owner})
			}
			addLit := func(v ast.Expr, pos token.Pos) {
				lit, ok := v.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return
				}
				if code, uerr := strconv.Unquote(lit.Value); uerr == nil {
					add(code, pos)
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					sel, ok := x.Fun.(*ast.SelectorExpr)
					if !ok || sel.Sel == nil || len(x.Args) == 0 {
						return true
					}
					if sel.Sel.Name != "Perm" && sel.Sel.Name != "RegisterPerm" {
						return true
					}
					addLit(x.Args[0], x.Pos())
				case *ast.KeyValueExpr:
					key, ok := x.Key.(*ast.Ident)
					if !ok || key.Name != "Perm" {
						return true
					}
					addLit(x.Value, x.Pos())
				case *ast.ValueSpec:
					for i, name := range x.Names {
						if !strings.HasPrefix(name.Name, "Perm") || i >= len(x.Values) {
							continue
						}
						addLit(x.Values[i], name.Pos())
					}
				}
				return true
			})
			return nil
		})
		if walkErr != nil {
			t.Fatalf("遍历 %s 失败: %v", base, walkErr)
		}
	}
	return out
}

// TestPermCodePrefixMatchesModule 权限码前缀必须等于所属模块名（AGENTS.md 第 5 节：权限码前缀 = 你的模块名）。
// 覆盖 core.Perm("mod:act")、菜单种子 `Perm: "mod:act"` 与 `const PermX = "mod:act"` 三种写法；
// 菜单业务键 `Code:`（无权限菜单的标识）不参与校验。
func TestPermCodePrefixMatchesModule(t *testing.T) {
	repoRoot := findRepoRoot(t)
	refs := collectPermLiterals(t, repoRoot)
	if len(refs) == 0 {
		t.Fatal("未扫描到任何权限码字面量")
	}
	checked := 0
	for _, r := range refs {
		if r.owner == "" {
			continue
		}
		i := strings.Index(r.code, ":")
		if i <= 0 {
			continue // 非“前缀:动作”形态不作前缀校验
		}
		checked++
		if prefix := r.code[:i]; prefix != r.owner {
			t.Errorf("权限码前缀与模块名不符: %q（模块 %s 应为 %s:...），位置: %s:%d", r.code, r.owner, r.owner, r.file, r.line)
		}
	}
	t.Logf("校验权限码前缀: 共 %d 处（来自 %d 条字面量）", checked, len(refs))
}

// frontendRoutePermRe 匹配前端 route.tsx 里的 perm: 'xxx' / perm: "xxx"。
var frontendRoutePermRe = regexp.MustCompile(`perm:\s*['"]+([^'"]+)['"]`)

// TestFrontendRoutePermsAreDefined 前端 route.tsx 引用的每个 perm 必须在后端已定义
// （core.Perm / auth.RegisterPerm / 种子 `Perm:` / `Perm*` 常量，覆盖业务区与框架区）。
// 防「前端路由引用了未定义的权限码」——那会导致该菜单/页面无法按权限分配与放行。
func TestFrontendRoutePermsAreDefined(t *testing.T) {
	repoRoot := findRepoRoot(t)
	defined := map[string]bool{}
	for _, r := range collectPermLiterals(t, repoRoot) {
		defined[r.code] = true
	}
	if len(defined) == 0 {
		t.Fatal("未扫描到任何后端权限码定义")
	}
	pagesDir := filepath.Join(repoRoot, "web", "src", "pages")
	var routes []string
	if err := filepath.WalkDir(pagesDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "route.tsx" {
			routes = append(routes, p)
		}
		return nil
	}); err != nil {
		t.Fatalf("遍历前端页面失败: %v", err)
	}
	if len(routes) == 0 {
		t.Fatalf("未找到任何 route.tsx（%s）", pagesDir)
	}
	sort.Strings(routes)
	total := 0
	for _, p := range routes {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", p, err)
		}
		rel, _ := filepath.Rel(repoRoot, p)
		rel = filepath.ToSlash(rel)
		for _, m := range frontendRoutePermRe.FindAllStringSubmatch(string(b), -1) {
			total++
			if !defined[m[1]] {
				t.Errorf("前端 route 引用了未定义的权限码 %q: %s", m[1], rel)
			}
		}
	}
	t.Logf("前端 route.tsx %d 个，引用权限码 %d 处，均已在后端定义", len(routes), total)
}

// pagePermRe 匹配前端业务页面里的权限码字面量：<Can perm="mod:act">。
// route.tsx 的 perm: '…' 形式由 TestFrontendRoutePermsAreDefined 覆盖，二者互补。
var pagePermRe = regexp.MustCompile(`perm\s*=\s*["']([^"']+)["']`)

// TestFrontendPagePermsAreDefined 前端业务页面（web/src/pages/**/*.tsx）里 `Can perm="…"` 引用的每个权限码
// 必须在后端已定义（core.Perm / auth.RegisterPerm / 种子 `Perm:` / `Perm*` 常量，覆盖业务区与框架区）。
// 与 TestFrontendRoutePermsAreDefined（只扫 route.tsx）互补——细粒度按钮码（如 regreport:send、alarm:update）
// 只出现在页面内，route.tsx 扫不到；本门禁防「前端按钮引用了未定义的权限码」导致按钮永不显示 / 拼写漂移。
func TestFrontendPagePermsAreDefined(t *testing.T) {
	repoRoot := findRepoRoot(t)
	defined := map[string]bool{}
	for _, r := range collectPermLiterals(t, repoRoot) {
		defined[r.code] = true
	}
	if len(defined) == 0 {
		t.Fatal("未扫描到任何后端权限码定义")
	}
	pagesDir := filepath.Join(repoRoot, "web", "src", "pages")
	var files []string
	if err := filepath.WalkDir(pagesDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".tsx") {
			files = append(files, p)
		}
		return nil
	}); err != nil {
		t.Fatalf("遍历前端页面失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("未找到任何 .tsx（%s）", pagesDir)
	}
	sort.Strings(files)
	total := 0
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", p, err)
		}
		rel, _ := filepath.Rel(repoRoot, p)
		rel = filepath.ToSlash(rel)
		for _, m := range pagePermRe.FindAllStringSubmatch(string(b), -1) {
			total++
			if !defined[m[1]] {
				t.Errorf("前端页面引用了未定义的权限码 %q: %s", m[1], rel)
			}
		}
	}
	t.Logf("前端业务页面 %d 个 .tsx，引用权限码 %d 处，均已在后端定义", len(files), total)
}
