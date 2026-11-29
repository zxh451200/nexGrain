package base

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// testEnt 是 18 位示例统一社会信用代码（数字 + 大写字母，字符集合法）。
const testEnt = "91110000MA0123456X"

// TestGenerateCodesWidths 校验两种口径下各段位数与拼装正确（含零填充）。
func TestGenerateCodesWidths(t *testing.T) {
	cases := []struct {
		name                                   string
		seg                                    CodeSegments
		wantArea, wantHouse, wantRoom, wantLoc string
	}{
		{
			name:     "ls-t-1714 默认口径 21/24/27/29",
			seg:      CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "1"},
			wantArea: testEnt + "001", wantHouse: testEnt + "001001", wantRoom: testEnt + "001001001", wantLoc: testEnt + "00100100101",
		},
		{
			name:     "interface-2020 仓房 4 位 21/25/28/30",
			seg:      CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "1", Mode: ModeInterface2020},
			wantArea: testEnt + "001", wantHouse: testEnt + "0010001", wantRoom: testEnt + "0010001001", wantLoc: testEnt + "001000100101",
		},
		{
			name:     "边界取值与零填充",
			seg:      CodeSegments{Enterprise: testEnt, Area: "999", House: "999", Room: "0", Location: "99"},
			wantArea: testEnt + "999", wantHouse: testEnt + "999999", wantRoom: testEnt + "999999000", wantLoc: testEnt + "99999900099",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GenerateCodes(tc.seg)
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if got.Area != tc.wantArea {
				t.Errorf("库区: got %q want %q", got.Area, tc.wantArea)
			}
			if got.House != tc.wantHouse {
				t.Errorf("仓房: got %q want %q", got.House, tc.wantHouse)
			}
			if got.Room != tc.wantRoom {
				t.Errorf("廒间: got %q want %q", got.Room, tc.wantRoom)
			}
			if got.Location != tc.wantLoc {
				t.Errorf("货位: got %q want %q", got.Location, tc.wantLoc)
			}
			if got.Lengths["area"] != len(tc.wantArea) || got.Lengths["house"] != len(tc.wantHouse) ||
				got.Lengths["room"] != len(tc.wantRoom) || got.Lengths["location"] != len(tc.wantLoc) {
				t.Errorf("Lengths 与实际不符: %+v", got.Lengths)
			}
		})
	}
}

// TestGenerateCodesErrors 覆盖空/缺参、位数、字符集、越界与未知口径。
func TestGenerateCodesErrors(t *testing.T) {
	cases := []struct {
		name  string
		seg   CodeSegments
		class error
		field string
	}{
		{"企业代码缺失", CodeSegments{Area: "1", House: "1", Room: "1", Location: "1"}, ErrMissing, "enterprise"},
		{"企业代码位数不足", CodeSegments{Enterprise: "91110000MA0123456", Area: "1", House: "1", Room: "1", Location: "1"}, ErrBadLength, "enterprise"},
		{"企业代码非法字符 I", CodeSegments{Enterprise: "91110000MA0123456I", Area: "1", House: "1", Room: "1", Location: "1"}, ErrBadChars, "enterprise"},
		{"企业代码非法字符 小写字母", CodeSegments{Enterprise: "91110000ma0123456X", Area: "1", House: "1", Room: "1", Location: "1"}, ErrBadChars, "enterprise"},
		{"库区顺序码缺失", CodeSegments{Enterprise: testEnt, House: "1", Room: "1", Location: "1"}, ErrMissing, "area"},
		{"库区顺序码超位数", CodeSegments{Enterprise: testEnt, Area: "1000", House: "1", Room: "1", Location: "1"}, ErrBadLength, "area"},
		{"库区顺序码非数字", CodeSegments{Enterprise: testEnt, Area: "0a1", House: "1", Room: "1", Location: "1"}, ErrBadChars, "area"},
		{"仓房顺序码越界（0）", CodeSegments{Enterprise: testEnt, Area: "1", House: "0", Room: "1", Location: "1"}, ErrRange, "house"},
		{"仓房顺序码超位数（ls-t 1000）", CodeSegments{Enterprise: testEnt, Area: "1", House: "1000", Room: "1", Location: "1"}, ErrBadLength, "house"},
		{"廒间顺序码缺失", CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Location: "1"}, ErrMissing, "room"},
		{"货位顺序码越界（0）", CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "0"}, ErrRange, "location"},
		{"货位顺序码超位数（100）", CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "100"}, ErrBadLength, "location"},
		{"未知口径", CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "1", Mode: "bogus"}, ErrMode, "mode"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GenerateCodes(tc.seg)
			if err == nil {
				t.Fatalf("期望报错，实际得到 %+v", got)
			}
			var ce *CodeError
			if !errors.As(err, &ce) {
				t.Fatalf("错误类型应为 *CodeError，实际 %T: %v", err, err)
			}
			if ce.Field != tc.field {
				t.Errorf("出错字段: got %q want %q", ce.Field, tc.field)
			}
			if !errors.Is(err, tc.class) {
				t.Errorf("错误类别: got %v want %v", err, tc.class)
			}
		})
	}
}

// TestHouseWidthDiffersByMode 反证口径差异：两代仅仓房段位数不同，廒间/货位长度随之变化。
func TestHouseWidthDiffersByMode(t *testing.T) {
	base := CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "1"}

	lst, err := GenerateCodes(base)
	if err != nil {
		t.Fatalf("ls-t 口径出错: %v", err)
	}
	if len(lst.House) != 24 || len(lst.Room) != 27 || len(lst.Location) != 29 {
		t.Fatalf("ls-t-1714 应为 24/27/29，实际 %d/%d/%d", len(lst.House), len(lst.Room), len(lst.Location))
	}

	iface, err := GenerateCodes(CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "1", Mode: ModeInterface2020})
	if err != nil {
		t.Fatalf("interface-2020 口径出错: %v", err)
	}
	if len(iface.House) != 25 || len(iface.Room) != 28 || len(iface.Location) != 30 {
		t.Fatalf("interface-2020 应为 25/28/30，实际 %d/%d/%d", len(iface.House), len(iface.Room), len(iface.Location))
	}
	if len(iface.House) != len(lst.House)+1 {
		t.Fatalf("两代仓房段应相差 1 位: %d vs %d", len(iface.House), len(lst.House))
	}
}

// TestGenerateCodesDefaultsAndSpecials 覆盖空 Mode 默认口径与原文特例取值（000/999/9999）。
func TestGenerateCodesDefaultsAndSpecials(t *testing.T) {
	got, err := GenerateCodes(CodeSegments{Enterprise: testEnt, Area: "1", House: "1", Room: "1", Location: "1"})
	if err != nil {
		t.Fatalf("默认口径出错: %v", err)
	}
	if got.Mode != ModeLST1714 {
		t.Fatalf("空 Mode 应默认 %q，实际 %q", ModeLST1714, got.Mode)
	}

	// 库区 000（中储粮中心库本级特例）与廒间 000（油罐，取值存疑）均应放行。
	special, err := GenerateCodes(CodeSegments{Enterprise: testEnt, Area: "000", House: "1", Room: "000", Location: "01"})
	if err != nil {
		t.Fatalf("特例取值应放行: %v", err)
	}
	if special.Area != testEnt+"000" || special.Room != testEnt+"000001000" {
		t.Fatalf("特例拼装不符: %+v", special)
	}

	// interface-2020 仓房上界 9999。
	upper, err := GenerateCodes(CodeSegments{Enterprise: testEnt, Area: "1", House: "9999", Room: "1", Location: "1", Mode: ModeInterface2020})
	if err != nil {
		t.Fatalf("interface-2020 仓房 9999 应放行: %v", err)
	}
	if upper.House != testEnt+"0019999" {
		t.Fatalf("interface-2020 上界拼装不符: %q", upper.House)
	}
}

// TestCodeSpecDoc 校验口径说明的位数口径与两代差异。
func TestCodeSpecDoc(t *testing.T) {
	spec := CodeSpecDoc()
	if spec.Enterprise.Width != 18 {
		t.Errorf("企业代码应为 18 位，实际 %d", spec.Enterprise.Width)
	}
	byMode := map[string]CodeSpecMode{}
	for _, m := range spec.Modes {
		byMode[m.Mode] = m
	}
	lst, ok := byMode[ModeLST1714]
	if !ok {
		t.Fatal("缺少 ls-t-1714 口径")
	}
	if lst.Lengths["area"] != 21 || lst.Lengths["house"] != 24 || lst.Lengths["room"] != 27 || lst.Lengths["location"] != 29 {
		t.Errorf("ls-t-1714 位数应为 21/24/27/29，实际 %+v", lst.Lengths)
	}
	iface, ok := byMode[ModeInterface2020]
	if !ok {
		t.Fatal("缺少 interface-2020 口径")
	}
	if iface.Lengths["area"] != 21 || iface.Lengths["house"] != 25 || iface.Lengths["room"] != 28 || iface.Lengths["location"] != 30 {
		t.Errorf("interface-2020 位数应为 21/25/28/30，实际 %+v", iface.Lengths)
	}
	if len(spec.Differences) == 0 || len(spec.OpenItems) == 0 {
		t.Error("应给出两代差异与存疑项")
	}
}

// TestCodePreviewHandler 校验只读干跑接口：合法参数 200、缺参 400。
func TestCodePreviewHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(nil))
	r := gin.New()
	r.GET("/bases/codes/preview", h.CodePreview)

	okW := httptest.NewRecorder()
	okURL := "/bases/codes/preview?enterprise=" + testEnt + "&area=1&house=1&room=1&location=1&mode=" + ModeInterface2020
	r.ServeHTTP(okW, httptest.NewRequest(http.MethodGet, okURL, nil))
	if okW.Code != http.StatusOK {
		t.Fatalf("合法参数应 200，实际 %d：%s", okW.Code, okW.Body.String())
	}

	badW := httptest.NewRecorder()
	r.ServeHTTP(badW, httptest.NewRequest(http.MethodGet, "/bases/codes/preview?area=1&house=1&room=1&location=1", nil))
	if badW.Code != http.StatusBadRequest {
		t.Fatalf("缺企业代码应 400，实际 %d：%s", badW.Code, badW.Body.String())
	}
}
