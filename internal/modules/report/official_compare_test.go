package report

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// officialCompareFullRows 用内置 25 张官方表样生成「完全一致」的甲方字段行集合。
func officialCompareFullRows() []OfficialCompareRow {
	var out []OfficialCompareRow
	for _, tpl := range OfficialTemplates() {
		for _, c := range tpl.Columns {
			out = append(out, OfficialCompareRow{Table: tpl.Interface, Code: c.Key, Name: c.Title})
		}
	}
	return out
}

func officialCompareFieldCount() int {
	n := 0
	for _, tpl := range OfficialTemplates() {
		n += len(tpl.Columns)
	}
	return n
}

func officialCompareGroup(t *testing.T, res OfficialCompareResult, table string) OfficialCompareTable {
	t.Helper()
	for _, g := range res.Tables {
		if g.Table == table {
			return g
		}
	}
	t.Fatalf("结果里没有表样 %q 分组", table)
	return OfficialCompareTable{}
}

func TestOfficialCompareAllMatched(t *testing.T) {
	total := officialCompareFieldCount()
	res, err := CompareOfficialTemplates(officialCompareFullRows())
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	if res.Summary.Tables != 25 || res.Summary.OK != total || res.Summary.Diff != 0 || res.Summary.Fields != total {
		t.Fatalf("汇总不符: %+v（total=%d）", res.Summary, total)
	}
	for _, g := range res.Tables {
		if len(g.NameDiff)+len(g.MissingInOur)+len(g.ExtraInOurs) != 0 {
			t.Errorf("表样 %s 应无差异: %+v", g.Table, g)
		}
	}
}

func TestOfficialCompareCSVFromExport(t *testing.T) {
	csvText, err := OfficialTemplatesCSV()
	if err != nil {
		t.Fatalf("生成官方表样 CSV 失败: %v", err)
	}
	rows := ParseOfficialCompareCSV(csvText)
	res, err := CompareOfficialTemplates(rows)
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	if res.Summary.Diff != 0 || res.Summary.OK != officialCompareFieldCount() {
		t.Fatalf("导出 CSV 应完全一致: %+v", res.Summary)
	}
}

func TestOfficialCompareNameDiff(t *testing.T) {
	rows := officialCompareFullRows()
	rows[0].Name = "单位编码（甲方名）" // 1101 dwdm 改名
	res, err := CompareOfficialTemplates(rows)
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	g := officialCompareGroup(t, res, "1101")
	if len(g.NameDiff) != 1 || g.NameDiff[0].Code != "dwdm" {
		t.Fatalf("nameDiff 不符: %+v", g.NameDiff)
	}
	if g.NameDiff[0].OurName != "单位代码" || g.NameDiff[0].TheirName != "单位编码（甲方名）" {
		t.Errorf("名称对照不符: %+v", g.NameDiff[0])
	}
	if res.Summary.Diff != 1 || res.Summary.OK != officialCompareFieldCount()-1 {
		t.Errorf("汇总不符: %+v", res.Summary)
	}
}

func TestOfficialCompareMissingInOur(t *testing.T) {
	rows := append(officialCompareFullRows(), OfficialCompareRow{Table: "1101", Code: "jfxz", Name: "甲方新增字段"})
	res, err := CompareOfficialTemplates(rows)
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	g := officialCompareGroup(t, res, "1101")
	if len(g.MissingInOur) != 1 || g.MissingInOur[0].Code != "jfxz" || g.MissingInOur[0].Name != "甲方新增字段" {
		t.Fatalf("missingInOur 不符: %+v", g.MissingInOur)
	}
	if res.Summary.Diff != 1 {
		t.Errorf("diff 应为 1: %+v", res.Summary)
	}
}

func TestOfficialCompareExtraInOurs(t *testing.T) {
	filtered := make([]OfficialCompareRow, 0, len(officialCompareFullRows()))
	for _, r := range officialCompareFullRows() {
		if r.Table == "1101" && r.Code == "dwdm" {
			continue
		}
		filtered = append(filtered, r)
	}
	res, err := CompareOfficialTemplates(filtered)
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	g := officialCompareGroup(t, res, "1101")
	if len(g.ExtraInOurs) != 1 || g.ExtraInOurs[0].Code != "dwdm" {
		t.Fatalf("extraInOurs 不符: %+v", g.ExtraInOurs)
	}
	if res.Summary.Diff != 1 || res.Summary.OK != officialCompareFieldCount()-1 {
		t.Errorf("汇总不符: %+v", res.Summary)
	}
}

func TestOfficialCompareCSVTolerance(t *testing.T) {
	csvText := "\ufeff接口编号，字段标识，中文名称\r\n1101，dwdm，单位代码\r\n\r\n1102，kqdm，库区代码\r\n"
	rows := ParseOfficialCompareCSV(csvText)
	if len(rows) != 2 {
		t.Fatalf("应解析出 2 行（忽略 BOM / 空行 / 表头），实际 %d: %+v", len(rows), rows)
	}
	res, err := CompareOfficialTemplates(rows)
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	if g := officialCompareGroup(t, res, "1101"); len(g.Matched) != 1 || g.Matched[0].Code != "dwdm" {
		t.Errorf("1101 命中不符: %+v", g.Matched)
	}
	if g := officialCompareGroup(t, res, "1102"); len(g.Matched) != 1 || g.Matched[0].Code != "kqdm" {
		t.Errorf("1102 命中不符: %+v", g.Matched)
	}

	rows2 := ParseOfficialCompareCSV("1101,dwdm,单位代码")
	if len(rows2) != 1 || rows2[0].Table != "1101" || rows2[0].Code != "dwdm" || rows2[0].Name != "单位代码" {
		t.Fatalf("无表头解析不符: %+v", rows2)
	}
}

func TestOfficialCompareInferTableByCode(t *testing.T) {
	res, err := CompareOfficialTemplates([]OfficialCompareRow{{Code: "sfzcccnx", Name: "是否正常存储年限"}})
	if err != nil {
		t.Fatalf("比对失败: %v", err)
	}
	g := officialCompareGroup(t, res, "1501")
	if len(g.Matched) != 1 || g.Matched[0].Code != "sfzcccnx" {
		t.Fatalf("归属推断不符: %+v", g.Matched)
	}
}

func TestOfficialCompareEmptyInput(t *testing.T) {
	if _, err := CompareOfficialTemplates(nil); err == nil {
		t.Fatal("空输入应报错")
	}
	if _, err := CompareOfficialTemplates([]OfficialCompareRow{{Name: "只有名称没有标识"}}); err == nil {
		t.Fatal("无字段标识应报错")
	}
}

func officialCompareTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(nil))
	e.POST("/api/v1/report-templates/official/compare", h.CompareOfficialTemplates)
	return e
}

func postOfficialCompare(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/report-templates/official/compare", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	officialCompareTestEngine().ServeHTTP(w, req)
	return w
}

func TestOfficialCompareHandlerBadRequest(t *testing.T) {
	for _, body := range []string{"", `{"csv":""}`, `{"csv":"这是一个非法输入？？"}`, `{"rows":[]}`} {
		w := postOfficialCompare(t, body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body=%q 应 400，实际 %d（%s）", body, w.Code, w.Body.String())
		}
	}
}

func TestOfficialCompareHandlerOK(t *testing.T) {
	rows, _ := json.Marshal(OfficialCompareRequest{Rows: officialCompareFullRows()})
	w := postOfficialCompare(t, string(rows))
	if w.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d（%s）", w.Code, w.Body.String())
	}
	var env struct {
		Code int                   `json:"code"`
		Data OfficialCompareResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if env.Code != 0 || env.Data.Summary.Diff != 0 || env.Data.Summary.Tables != 25 {
		t.Fatalf("响应不符: %s", w.Body.String())
	}
}

func TestOfficialCompareRoutesRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Register 触发 panic（疑似路由冲突）: %v", r)
		}
	}()
	module{}.Register(gin.New().Group("/api/v1"), &core.Deps{})
}
