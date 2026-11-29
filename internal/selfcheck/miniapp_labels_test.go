package selfcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 本文件把「小程序 labels.ts 的状态 / 等级标签」钉到后端权威常量上（跨语言防漂移）：
//   - ALARM_STATUS_LABELS  ↔ internal/modules/alarm 的处置状态字面量（open/acked/resolved）
//   - PATROL_STATUS_LABELS ↔ internal/modules/patrol/model.go 的 Status* 常量
//   - WF_STATUS_LABELS     ↔ internal/x/bpmn/model.go 的 Status* 常量
//   - HEALTH_GRADE_LABELS  ↔ internal/x/aimodel 的 Grade* 常量
// labels 出现后端没有的状态 = 前端会展示一个不存在的状态（未知码）；
// 后端有而 labels 缺失的状态 = 移动端会裸显英文码（除非在 whitelist 里注明「刻意不在移动端暴露」）。

var (
	// goStringConstRe 匹配 Go 里的字符串常量：StatusRunning = "running"。
	goStringConstRe = regexp.MustCompile(`(?m)^\s*(\w+)\s*=\s*"([a-z_]+)"`)
	// tsLabelBlock 匹配 labels.ts 里的对象字面量：NAME = { ... }（块内无嵌套花括号）。
	tsLabelKeyRe = regexp.MustCompile(`(\w+)\s*:`)
)

// miniappGoStatusLiterals 从目录下的非测试 Go 源码里收集指定状态字面量（用于非常量定义的状态）。
func miniappGoStatusLiterals(t *testing.T, root, dir string, re *regexp.Regexp) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, f := range walkFiles(t, root, dir, ".go") {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = true
		}
	}
	return out
}

// miniappGoConstsByPrefix 从（一个或多个）Go 文件里收集「常量名前缀」匹配的字符串常量值。
func miniappGoConstsByPrefix(t *testing.T, root string, rels []string, prefix string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, rel := range rels {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", rel, err)
		}
		for _, m := range goStringConstRe.FindAllStringSubmatch(string(b), -1) {
			if strings.HasPrefix(m[1], prefix) {
				out[m[2]] = true
			}
		}
	}
	return out
}

// miniappTsLabelKeys 解析 labels.ts 里某个 Record 常量的键集合。
func miniappTsLabelKeys(t *testing.T, root, constName string) map[string]bool {
	t.Helper()
	p := filepath.Join(root, "miniapp", "src", "utils", "labels.ts")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读取 miniapp/src/utils/labels.ts 失败: %v", err)
	}
	block := regexp.MustCompile(regexp.QuoteMeta(constName) + `(?::[^=]*)?\s*=\s*\{([^}]*)\}`)
	m := block.FindStringSubmatch(string(b))
	if m == nil {
		t.Fatalf("labels.ts 未找到常量 %s 的对象字面量", constName)
	}
	out := map[string]bool{}
	for _, k := range tsLabelKeyRe.FindAllStringSubmatch(m[1], -1) {
		out[k[1]] = true
	}
	if len(out) == 0 {
		t.Fatalf("labels.ts 的 %s 解析出 0 个键，解析正则可能已与写法脱节", constName)
	}
	return out
}

// miniappLabelsNotSurfaced 是「后端有、但刻意不在移动端展示」的状态：backend 值 -> 原因。
var miniappLabelsNotSurfaced = map[string]string{
	"wf:cancelled": "小程序审批只展示在办/通过/驳回三态，已取消实例（cancelled）不在移动端列表暴露",
}

// assertLabelsMatch 比对 labels 键集合与后端集合：labels 不得多、后端差值须在豁免表内。
func assertLabelsMatch(t *testing.T, what string, labels, backend map[string]bool, keyPrefix string) {
	t.Helper()
	var unknown, missing []string
	for k := range labels {
		if !backend[k] {
			unknown = append(unknown, k)
		}
	}
	for k := range backend {
		if labels[k] {
			continue
		}
		if miniappLabelsNotSurfaced[keyPrefix+k] != "" {
			continue
		}
		missing = append(missing, k)
	}
	sort.Strings(unknown)
	sort.Strings(missing)
	for _, k := range unknown {
		t.Errorf("%s：labels.ts 出现后端不存在的状态 %q", what, k)
	}
	for _, k := range missing {
		t.Errorf("%s：后端状态 %q 在 labels.ts 里没有中文标签（移动端会裸显英文码）", what, k)
	}
}

// TestMiniappLabelsMatchBackendEnums 门禁：小程序状态/等级标签 ↔ 后端常量集合一致。
func TestMiniappLabelsMatchBackendEnums(t *testing.T) {
	root := repoRoot(t)

	// ① 报警处置状态：后端是 switch 字面量（open/acked/resolved），非命名常量。
	alarmLits := miniappGoStatusLiterals(t, root, "internal/modules/alarm",
		regexp.MustCompile(`"(open|acked|resolved)"`))
	if len(alarmLits) != 3 {
		t.Fatalf("alarm 处置状态字面量解析异常：%v", alarmLits)
	}
	assertLabelsMatch(t, "ALARM_STATUS_LABELS", miniappTsLabelKeys(t, root, "ALARM_STATUS_LABELS"), alarmLits, "alarm:")

	// ② 巡仓状态：patrol/model.go 的 Status* 常量。
	patrolSt := miniappGoConstsByPrefix(t, root, []string{"internal/modules/patrol/model.go"}, "Status")
	if len(patrolSt) != 3 {
		t.Fatalf("patrol Status* 常量解析异常：%v", patrolSt)
	}
	assertLabelsMatch(t, "PATROL_STATUS_LABELS", miniappTsLabelKeys(t, root, "PATROL_STATUS_LABELS"), patrolSt, "patrol:")

	// ③ 审批实例状态：bpmn/model.go 的 Status* 常量（cancelled 已豁免）。
	wfSt := miniappGoConstsByPrefix(t, root, []string{"internal/x/bpmn/model.go"}, "Status")
	if len(wfSt) < 4 {
		t.Fatalf("bpmn Status* 常量解析异常：%v", wfSt)
	}
	assertLabelsMatch(t, "WF_STATUS_LABELS", miniappTsLabelKeys(t, root, "WF_STATUS_LABELS"), wfSt, "wf:")

	// ④ 健康分级：internal/x/aimodel 的 Grade* 常量。
	var aimodelFiles []string
	for _, f := range walkFiles(t, root, "internal/x/aimodel", ".go") {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		aimodelFiles = append(aimodelFiles, f)
	}
	grades := miniappGoConstsByPrefix(t, root, aimodelFiles, "Grade")
	if len(grades) != 4 {
		t.Fatalf("aimodel Grade* 常量解析异常：%v", grades)
	}
	assertLabelsMatch(t, "HEALTH_GRADE_LABELS", miniappTsLabelKeys(t, root, "HEALTH_GRADE_LABELS"), grades, "grade:")

	t.Logf("小程序标签 ↔ 后端枚举一致：alarm=%d、patrol=%d、wf=%d（豁免 %d）、grade=%d",
		len(alarmLits), len(patrolSt), len(wfSt), len(miniappLabelsNotSurfaced), len(grades))
}
