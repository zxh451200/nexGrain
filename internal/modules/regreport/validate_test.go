package regreport

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
	"nextgrain--git/internal/modules/report"
)

// 上报报文预检门禁（ValidateRecords）：
//   - 合规批：Valid、无问题、InvalidRecords=0、各计数正确；
//   - 缺主键 K / 缺必填 Y：missing_required；
//   - 未知字段：unknown_field；
//   - 操作标志 czbz 非法（非 i/u/d 或非字符串）：bad_czbz；
//   - 日期 / 时间格式错：bad_format；数值字段非数字：bad_type；
//   - 批级：空批（empty_batch）、超 100 条（batch_too_large）；
//   - 目录内未取得字段表：Have=false + no_field_table；
//   - 编号不在目录：ErrInterfaceTemplateNotFound；
//   - 问题按 记录序号/字段/问题码 排序，InvalidRecords 去重计数；
//   - 只读：不改动内置表样（两次调用结果一致、深拷贝无副作用）。

// valid1207 返回一条字段齐全、类型合法的 1207（粮食库存）记录。
func valid1207() Record {
	return Record{
		"hwdm":     "HW001",               // K
		"lspzdm":   "1110000",             // K
		"rcsj":     "2024-09-01 08:30:00", // K datetime
		"lsxzdm":   "1",                   // Y
		"shnd":     "2024",                // Y
		"gb":       "156",                 // Y
		"cd":       "110000",              // Y
		"lqgsdwdm": "91330000MA00000X00",  // Y
		"glfs":     "01",                  // Y
		"scdd":     "1",                   // Y
		"clfs":     "1",                   // Y
		"hwzt":     "3",                   // Y
		"czbz":     "i",                   // Y
		"zhgxsj":   "2024-09-01 09:00:00", // Y datetime
		"sjsl":     1000.5,                // N number
		"fcrq":     "2024-09-02",          // N date
	}
}

// clone 返回记录的一份浅拷贝，便于逐条做破坏性改动而不污染样例。
func cloneRecord(in Record) Record {
	out := make(Record, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func hasIssue(res ValidateResult, index int, field, code string) bool {
	for _, is := range res.Issues {
		if is.Index == index && is.Field == field && is.Code == code {
			return true
		}
	}
	return false
}

func TestValidateRecordsValidBatch(t *testing.T) {
	res, err := ValidateRecords("1207", IfaceVersion2020, []Record{valid1207()})
	if err != nil {
		t.Fatalf("合规批不应报错: %v", err)
	}
	if !res.Have {
		t.Fatal("1207 应有官方字段表")
	}
	if res.Number != "1207" || res.Version != IfaceVersion2020 || res.Name == "" {
		t.Errorf("结果元信息不完整: %+v", res)
	}
	if res.Records != 1 {
		t.Errorf("Records = %d，期望 1", res.Records)
	}
	if !res.Valid || len(res.Issues) != 0 || res.InvalidRecords != 0 {
		t.Errorf("合规批应无问题: valid=%v issues=%v invalid=%d", res.Valid, res.Issues, res.InvalidRecords)
	}
}

func TestValidateRecordsMissingRequired(t *testing.T) {
	// 缺主键 K（hwdm）。
	rec := cloneRecord(valid1207())
	delete(rec, "hwdm")
	res, err := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || res.InvalidRecords != 1 || !hasIssue(res, 0, "hwdm", IssueMissingRequired) {
		t.Errorf("缺主键应报 missing_required: %+v", res.Issues)
	}

	// 缺主键 K（lspzdm）。
	rec = cloneRecord(valid1207())
	delete(rec, "lspzdm")
	res, _ = ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "lspzdm", IssueMissingRequired) {
		t.Errorf("缺 lspzdm 应报 missing_required: %+v", res.Issues)
	}

	// 缺必填 Y（lsxzdm）。
	rec = cloneRecord(valid1207())
	delete(rec, "lsxzdm")
	res, _ = ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "lsxzdm", IssueMissingRequired) {
		t.Errorf("缺 Y 字段应报 missing_required: %+v", res.Issues)
	}

	// 必填 Y 为空白串等同缺失。
	rec = cloneRecord(valid1207())
	rec["shnd"] = "   "
	res, _ = ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "shnd", IssueMissingRequired) {
		t.Errorf("空白必填字段应报 missing_required: %+v", res.Issues)
	}
}

func TestValidateRecordsUnknownField(t *testing.T) {
	rec := cloneRecord(valid1207())
	rec["not_official"] = "x"
	res, _ := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "not_official", IssueUnknownField) {
		t.Errorf("未知字段应报 unknown_field: %+v", res.Issues)
	}
	if res.Valid {
		t.Error("含未知字段时不应判定为合规")
	}
}

func TestValidateRecordsBadCzbz(t *testing.T) {
	for _, bad := range []any{"x", "I", "", 1} {
		rec := cloneRecord(valid1207())
		rec["czbz"] = bad
		res, _ := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
		if bad == "" {
			// 空串等同缺失（Y），报 missing_required 而非 bad_czbz。
			if !hasIssue(res, 0, "czbz", IssueMissingRequired) {
				t.Errorf("czbz 空串应报 missing_required: %+v", res.Issues)
			}
			continue
		}
		if !hasIssue(res, 0, "czbz", IssueBadCzbz) {
			t.Errorf("czbz=%v 应报 bad_czbz: %+v", bad, res.Issues)
		}
	}
	// i/u/d 均为合法。
	for _, ok := range []string{CzbzInsert, CzbzUpdate, CzbzDelete} {
		rec := cloneRecord(valid1207())
		rec["czbz"] = ok
		res, _ := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
		if len(res.Issues) != 0 {
			t.Errorf("czbz=%q 应合法: %+v", ok, res.Issues)
		}
	}
}

func TestValidateRecordsFormatAndType(t *testing.T) {
	// 日期格式错。
	rec := cloneRecord(valid1207())
	rec["fcrq"] = "2024/09/02"
	res, _ := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "fcrq", IssueBadFormat) {
		t.Errorf("非法日期应报 bad_format: %+v", res.Issues)
	}

	// 时间格式错（缺秒、带 T）。
	rec = cloneRecord(valid1207())
	rec["rcsj"] = "2024-09-01T08:30:00"
	res, _ = ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "rcsj", IssueBadFormat) {
		t.Errorf("非法时间应报 bad_format: %+v", res.Issues)
	}

	// 数值字段非数字。
	rec = cloneRecord(valid1207())
	rec["sjsl"] = "abc"
	res, _ = ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res, 0, "sjsl", IssueBadType) {
		t.Errorf("非数字应报 bad_type: %+v", res.Issues)
	}

	// 数字字符串合法。
	rec = cloneRecord(valid1207())
	rec["sjsl"] = "12.5"
	res, _ = ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if len(res.Issues) != 0 {
		t.Errorf("数字字符串应合法: %+v", res.Issues)
	}
}

func TestValidateRecordsBatchLevel(t *testing.T) {
	// 空批。
	res, err := ValidateRecords("1207", IfaceVersion2020, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || !hasIssue(res, -1, "", IssueEmptyBatch) || res.InvalidRecords != 0 {
		t.Errorf("空批应报 empty_batch: %+v", res)
	}

	// 超 100 条。
	records := make([]Record, MaxBatchSize+1)
	for i := range records {
		records[i] = valid1207()
	}
	res, _ = ValidateRecords("1207", IfaceVersion2020, records)
	if !hasIssue(res, -1, "", IssueBatchTooLarge) || res.Records != MaxBatchSize+1 {
		t.Errorf("超批应报 batch_too_large: %+v", res)
	}
	if res.InvalidRecords != 0 {
		t.Errorf("超批记录本身合规时 InvalidRecords 应为 0，实得 %d", res.InvalidRecords)
	}
}

func TestValidateRecordsNoFieldTable(t *testing.T) {
	// 1307 在目录中（2022），但归档原文未含字段表。
	res, err := ValidateRecords("1307", IfaceVersion2022, []Record{valid1207()})
	if err != nil {
		t.Fatalf("编号在目录中不应报错: %v", err)
	}
	if res.Have {
		t.Fatal("1307/2022 不应取得字段表")
	}
	if !hasIssue(res, -1, "", IssueNoFieldTable) || res.Valid {
		t.Errorf("未取得字段表应报 no_field_table 且不合规: %+v", res)
	}
}

func TestValidateRecordsUnknownNumber(t *testing.T) {
	_, err := ValidateRecords("9999", IfaceVersion2020, []Record{valid1207()})
	if !errors.Is(err, ErrInterfaceTemplateNotFound) {
		t.Fatalf("未知编号应返回 ErrInterfaceTemplateNotFound，实得 %v", err)
	}
}

func TestValidateRecordsOrderingAndInvalidCount(t *testing.T) {
	// 第 0 条：同时缺 hwdm（K）与含未知字段 zzz；第 1 条：合规。
	bad := cloneRecord(valid1207())
	delete(bad, "hwdm")
	bad["zzz"] = "x"
	res, err := ValidateRecords("1207", IfaceVersion2020, []Record{bad, valid1207()})
	if err != nil {
		t.Fatal(err)
	}
	if res.InvalidRecords != 1 {
		t.Errorf("InvalidRecords = %d，期望 1", res.InvalidRecords)
	}
	if res.Valid {
		t.Error("含不合规记录时不应判定为合规")
	}
	// 排序：index 升序，其次 field 升序（hwdm < zzz）。
	if res.Issues[0].Index != 0 || res.Issues[0].Field != "hwdm" {
		t.Errorf("首问题应为 index0/hwdm: %+v", res.Issues[0])
	}
	if res.Issues[1].Index != 0 || res.Issues[1].Field != "zzz" {
		t.Errorf("次问题应为 index0/zzz: %+v", res.Issues[1])
	}
	for i := 1; i < len(res.Issues); i++ {
		a, b := res.Issues[i-1], res.Issues[i]
		if a.Index > b.Index {
			t.Fatalf("问题未按 index 升序: %+v", res.Issues)
		}
	}
}

func TestValidateRecordsIsReadOnly(t *testing.T) {
	// 预检前取 1207 官方表样基准。
	before, err := ReportInterfaceTemplate("1207", IfaceVersion2020)
	if err != nil || !before.Have {
		t.Fatalf("取模板失败: %v have=%v", err, before.Have)
	}
	wantKeys := len(before.Fields)

	rec := cloneRecord(valid1207())
	rec["junk"] = 1
	res, _ := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if len(res.Issues) == 0 {
		t.Fatal("样例应产生问题")
	}
	// 篡改返回的问题切片，不影响下一次调用。
	res.Issues[0].Code = "mutated"

	after, err := ReportInterfaceTemplate("1207", IfaceVersion2020)
	if err != nil || !after.Have || len(after.Fields) != wantKeys {
		t.Fatalf("预检后内置表样被改动: have=%v fields=%d/%d", after.Have, len(after.Fields), wantKeys)
	}
	// 再次预检应复现同样问题（无脏状态）。
	res2, _ := ValidateRecords("1207", IfaceVersion2020, []Record{rec})
	if !hasIssue(res2, 0, "junk", IssueUnknownField) {
		t.Errorf("二次预检结果不一致: %+v", res2.Issues)
	}
}

func TestValidateRecordsTypesComeFromOfficialTemplates(t *testing.T) {
	// 反证：类型映射取自 report.OfficialTemplates。改坏一个已知数值字段应报 bad_type。
	var found bool
	for _, tpl := range report.OfficialTemplates() {
		if tpl.Interface != "1207" {
			continue
		}
		for _, c := range tpl.Columns {
			if c.Type == "number" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("1207 官方表样应含数值字段，类型映射来源疑似缺失")
	}
	types := reportColumnTypes("1207")
	if types["sjsl"] != "number" || types["rcsj"] != "datetime" {
		t.Errorf("类型映射异常: sjsl=%q rcsj=%q", types["sjsl"], types["rcsj"])
	}
	if len(reportColumnTypes("9999")) != 0 {
		t.Error("未知编号的类型映射应为空")
	}
}

func TestValidateRules(t *testing.T) {
	rules := ValidateRules()
	if len(rules) != 8 {
		t.Fatalf("预检问题码应为 8 个，实得 %d", len(rules))
	}
	seen := map[string]bool{}
	for _, r := range rules {
		if r.Code == "" || r.Message == "" {
			t.Errorf("问题码 / 说明不得为空: %+v", r)
		}
		if seen[r.Code] {
			t.Errorf("问题码重复: %s", r.Code)
		}
		seen[r.Code] = true
	}
	for _, want := range []string{
		IssueMissingRequired, IssueUnknownField, IssueBadCzbz, IssueBadFormat,
		IssueBadType, IssueBatchTooLarge, IssueEmptyBatch, IssueNoFieldTable,
	} {
		if !seen[want] {
			t.Errorf("缺少问题码 %q", want)
		}
	}
}

func TestValidateRulesHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(nil))
	e.GET("/api/v1/regreports/interfaces/validate-rules", h.ValidateRules)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/regreports/interfaces/validate-rules", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "\"missing_required\"") || !strings.Contains(w.Body.String(), "\"rules\"") {
		t.Fatalf("validate-rules 应 200 且含问题码: %d %s", w.Code, w.Body.String())
	}
}

// TestModuleRoutesRegister 门禁：模块路由同层「静态段 vs 参数段」不得冲突
// （如 /regreports/uploaders 与 /regreports/:id、/regreports/interfaces/validate-rules 与
// /regreports/interfaces/:number/template）；冲突会在 Register 时 panic，本测试捕获。
func TestModuleRoutesRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := gin.New().Group("/api/v1")
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("Register 触发 panic（疑似路由冲突）: %v", rec)
		}
	}()
	module{}.Register(g, &core.Deps{})
}
