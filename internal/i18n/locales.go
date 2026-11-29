// Package i18n 提供业务侧 i18n 文案一致性校验（zh-CN / en-US 键集合对齐）。
//
// 该包仅供测试与提交前门禁使用，不参与服务端运行时逻辑。业务文案分两类：
//   - 全局：web/src/locales/{zh-CN,en-US}.json
//   - 每页：web/src/pages/<模块>/locales/{zh-CN,en-US}.json
//
// 门禁：go test ./internal/i18n/... 会逐一比对每个目录两份文案的键集合，
// 任一侧缺失键即失败（对应 AGENTS.md「两份同步」要求）。
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// FlattenKeys 把嵌套的 JSON 对象摊平成「点号键 → 文案」映射。
// 对象递归展开；数组、标量、null 视为叶子（其值用 fmt.Sprint 记录）。
func FlattenKeys(root any) map[string]string {
	out := make(map[string]string)
	var walk func(prefix string, node any)
	walk = func(prefix string, node any) {
		if obj, ok := node.(map[string]any); ok {
			for k, child := range obj {
				key := k
				if prefix != "" {
					key = prefix + "." + k
				}
				walk(key, child)
			}
			return
		}
		out[prefix] = fmt.Sprint(node)
	}
	walk("", root)
	return out
}

// LoadKeys 读取一个 locale JSON 文件并返回摊平后的键集合（键→文案）。
func LoadKeys(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return FlattenKeys(v), nil
}

// DiffKeys 返回 zh 有而 en 缺的键（missingInEn）与 en 有而 zh 缺的键（missingInZh），均升序。
func DiffKeys(zh, en map[string]string) (missingInEn, missingInZh []string) {
	for k := range zh {
		if _, ok := en[k]; !ok {
			missingInEn = append(missingInEn, k)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			missingInZh = append(missingInZh, k)
		}
	}
	sort.Strings(missingInEn)
	sort.Strings(missingInZh)
	return missingInEn, missingInZh
}

// LocaleDir 表示一个同时含 zh-CN.json 与 en-US.json 的文案目录。
type LocaleDir struct {
	Dir   string // 目录绝对路径
	ZhCN  string // zh-CN.json 绝对路径
	EnUS  string // en-US.json 绝对路径
	Label string // 用于报错的相对标签
}

// FindRepoRoot 从 start 起向上查找含 go.mod 的目录；start 为空时用当前工作目录。
func FindRepoRoot(start string) (string, error) {
	dir := start
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = wd
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above %s", start)
		}
		dir = parent
	}
}

// DiscoverLocaleDirs 返回仓库内所有需要校验的文案目录：全局 web/src/locales 与各页 web/src/pages/<name>/locales。
func DiscoverLocaleDirs(root string) ([]LocaleDir, error) {
	var dirs []LocaleDir
	add := func(dir string) {
		zh := filepath.Join(dir, "zh-CN.json")
		en := filepath.Join(dir, "en-US.json")
		if fileExists(zh) && fileExists(en) {
			label, err := filepath.Rel(root, dir)
			if err != nil {
				label = dir
			}
			dirs = append(dirs, LocaleDir{Dir: dir, ZhCN: zh, EnUS: en, Label: filepath.ToSlash(label)})
		}
	}
	add(filepath.Join(root, "web", "src", "locales"))
	pages := filepath.Join(root, "web", "src", "pages")
	entries, err := os.ReadDir(pages)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			add(filepath.Join(pages, e.Name(), "locales"))
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Label < dirs[j].Label })
	return dirs, nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
