package report

import (
	"encoding/csv"
	"strings"
	"testing"
)

// 内置官方表样的形状门禁：字段取自 2020《数据互通共享技术规范》接口字段表（覆盖 25 个上传接口，表 7-2 ~ 7-26），
// 这里只断言结构性不变量（编号唯一、列数、列名唯一、类型/必填枚举、返回副本），
// 防止后续改动把官方列定义写坏而无人察觉。

var officialWantColumns = map[string]int{
	"official-1101": 24, // 单位信息 表7-2
	"official-1102": 15, // 库区信息 表7-3
	"official-1103": 43, // 仓房信息 表7-4
	"official-1104": 12, // 廒间信息 表7-5
	"official-1105": 9,  // 货位信息 表7-6
	"official-1106": 15, // 油罐信息 表7-7
	"official-1107": 6,  // 文件信息 表7-8
	"official-1201": 45, // 粮食入库信息 表7-9
	"official-1202": 17, // 入库检验信息 表7-10
	"official-1203": 18, // 入库结算信息 表7-11
	"official-1204": 37, // 粮食出库信息 表7-12
	"official-1205": 16, // 出库结算信息 表7-13
	"official-1206": 14, // 倒仓信息 表7-14
	"official-1207": 26, // 粮食库存 表7-15
	"official-1208": 21, // 损溢单 表7-16
	"official-1209": 17, // 粮食性质转变单 表7-17
	"official-1301": 14, // 温湿度检测 表7-18
	"official-1302": 11, // 害虫检测 表7-19
	"official-1303": 11, // 气体检测 表7-20
	"official-1304": 61, // 通风作业 表7-21
	"official-1305": 64, // 熏蒸作业 表7-22
	"official-1401": 10, // 轮换计划信息 表7-23
	"official-1402": 11, // 轮换计划明细信息 表7-24
	"official-1403": 29, // 合同信息 表7-25
	"official-1501": 30, // 质检 表7-26
}

func TestOfficialTemplatesShape(t *testing.T) {
	list := OfficialTemplates()
	if len(list) != len(officialWantColumns) {
		t.Fatalf("官方表样数量 = %d，期望 %d", len(list), len(officialWantColumns))
	}
	seen := map[string]bool{}
	for _, tpl := range list {
		if seen[tpl.Code] {
			t.Errorf("官方表样编号重复: %s", tpl.Code)
		}
		seen[tpl.Code] = true
		want, ok := officialWantColumns[tpl.Code]
		if !ok {
			t.Errorf("未预期的官方表样编号: %s", tpl.Code)
			continue
		}
		if len(tpl.Columns) != want {
			t.Errorf("%s 列数 = %d，期望 %d", tpl.Code, len(tpl.Columns), want)
		}
		if tpl.Name == "" || tpl.Interface == "" || tpl.Source == "" {
			t.Errorf("%s 名称/接口编号/取数源不得为空", tpl.Code)
		}
		colKeys := map[string]bool{}
		hasKey, hasCzbz, hasZhgxsj := false, false, false
		for _, c := range tpl.Columns {
			if c.Key == "" {
				t.Errorf("%s 存在空字段标识", tpl.Code)
			}
			if colKeys[c.Key] {
				t.Errorf("%s 字段标识重复: %s", tpl.Code, c.Key)
			}
			colKeys[c.Key] = true
			switch c.Required {
			case "K", "Y", "N":
			default:
				t.Errorf("%s.%s 必填标识非法: %q（只允许 K/Y/N）", tpl.Code, c.Key, c.Required)
			}
			switch c.Type {
			case "string", "number", "date", "datetime":
			default:
				t.Errorf("%s.%s 类型非法: %q", tpl.Code, c.Key, c.Type)
			}
			if c.Title == "" {
				t.Errorf("%s.%s 缺少中文名称", tpl.Code, c.Key)
			}
			if c.Required == "K" {
				hasKey = true
			}
			if c.Key == "czbz" {
				hasCzbz = true
			}
			if c.Key == "zhgxsj" {
				hasZhgxsj = true
			}
		}
		if !hasKey {
			t.Errorf("%s 缺少主键列（Required=K）", tpl.Code)
		}
		// 官方上传要求每条记录带操作标志 czbz 与最后更新时间 zhgxsj。
		if !hasCzbz || !hasZhgxsj {
			t.Errorf("%s 缺少官方上传必备列 czbz/zhgxsj", tpl.Code)
		}
	}
}

func TestOfficialTemplatesReturnsCopy(t *testing.T) {
	before := len(OfficialTemplates()[0].Columns)
	mut := OfficialTemplates()
	mut[0].Columns = append(mut[0].Columns, OfficialTemplateColumn{Key: "污染列", Title: "x", Type: "string", Required: "N"})
	mut[0].Code = "篡改"
	mut[0].Columns[0].Key = "篡改"
	after := OfficialTemplates()
	if after[0].Code == "篡改" {
		t.Error("改动返回值污染了内置表样编号（应返回副本）")
	}
	if len(after[0].Columns) != before {
		t.Errorf("改动返回值污染了内置列数：%d != %d", len(after[0].Columns), before)
	}
	if after[0].Columns[0].Key == "篡改" {
		t.Error("改动返回值的列定义污染了内置表样（应深拷贝列切片）")
	}
}

func TestOfficialTemplatesCSV(t *testing.T) {
	out, err := OfficialTemplatesCSV()
	if err != nil {
		t.Fatalf("生成官方表样 CSV 失败: %v", err)
	}
	if !strings.HasPrefix(out, "\ufeff") {
		t.Fatalf("缺少 UTF-8 BOM")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(out, "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatalf("解析 CSV 失败: %v", err)
	}
	wantRows := 1
	for _, n := range officialWantColumns {
		wantRows += n
	}
	if len(rows) != wantRows {
		t.Fatalf("CSV 行数 = %d，期望 %d（表头 + 全部官方字段列）", len(rows), wantRows)
	}
	if strings.Join(rows[0], ",") != strings.Join(officialTemplateCSVHeader, ",") {
		t.Errorf("CSV 表头不符: %v", rows[0])
	}
	for i, rec := range rows[1:] {
		if len(rec) != len(officialTemplateCSVHeader) {
			t.Fatalf("第 %d 行列数 = %d，期望 %d", i+2, len(rec), len(officialTemplateCSVHeader))
		}
		if rec[4] == "" { // 字段标识
			t.Fatalf("第 %d 行字段标识为空", i+2)
		}
	}
}
