package point

import (
	"strings"
	"testing"
)

// TestLibraryTemplatesWellFormed 标准点表库：分组字段齐备、组内至少一条、全库 device_code 唯一。
func TestLibraryTemplatesWellFormed(t *testing.T) {
	lib := Library()
	if len(lib) < 4 {
		t.Fatalf("标准点表库分组仅 %d 组，期望 >= 4", len(lib))
	}
	seen := map[string]string{}
	total := 0
	for _, tpl := range lib {
		if tpl.Key == "" || tpl.Name == "" || tpl.Basis == "" {
			t.Errorf("分组字段不完整：%+v", tpl)
		}
		if len(tpl.Points) == 0 {
			t.Errorf("分组 %s 没有样例测点", tpl.Key)
		}
		for _, p := range tpl.Points {
			if p.DeviceCode == "" || p.PointType == "" || p.Unit == "" {
				t.Errorf("分组 %s 的样例测点字段不完整：%+v", tpl.Key, p)
			}
			if prev, dup := seen[p.DeviceCode]; dup {
				t.Errorf("device_code %q 在全库重复（%s 与 %s）", p.DeviceCode, prev, tpl.Key)
			}
			seen[p.DeviceCode] = tpl.Key
			total++
		}
	}
	if total < 12 {
		t.Fatalf("标准点表库样例测点仅 %d 个，期望 >= 12", total)
	}
}

// TestLibraryCSVRoundTrip 导出的 CSV 首列为 template，忽略该列后可原样解析回同样数量的测点。
func TestLibraryCSVRoundTrip(t *testing.T) {
	csvText := LibraryCSV()
	if !strings.HasPrefix(csvText, "template,device_code") {
		t.Errorf("CSV 首列应为 template 分组列，实际首行：%q", strings.SplitN(csvText, "\n", 2)[0])
	}
	rows, err := ParseCSV(strings.NewReader(csvText))
	if err != nil {
		t.Fatalf("标准点表库 CSV 回解析失败：%v", err)
	}
	total := 0
	for _, tpl := range Library() {
		total += len(tpl.Points)
	}
	if len(rows) != total {
		t.Fatalf("回解析测点数 %d != 库内 %d", len(rows), total)
	}
	// 报警上限保留：库内至少有一个非空 alarm_high 被正确回读。
	hasHigh := false
	for _, r := range rows {
		if r.AlarmHigh != nil {
			hasHigh = true
		}
	}
	if !hasHigh {
		t.Error("回解析后没有任何非空 alarm_high，说明列映射有误")
	}
}
