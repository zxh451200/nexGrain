package docseal

import (
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
	xedoc "nextgrain--git/internal/x/edoc"
)

func TestModuleNameAndRegister(t *testing.T) {
	if got := (module{}).Name(); got != "docseal" {
		t.Fatalf("模块名=%q，期望 docseal", got)
	}
	gin.SetMode(gin.TestMode)
	e := gin.New()
	// 同一 method+path 重复注册 gin 会 panic，提前到测试期暴露。
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

func TestGroupChainsKeepsOrder(t *testing.T) {
	rows := []xedoc.SealRow{
		{Module: "quality", DocKey: "1", Version: 1, ContentHash: "h1", PrevHash: ""},
		{Module: "quality", DocKey: "1", Version: 2, ContentHash: "h2", PrevHash: "h1"},
		{Module: "pesticide", DocKey: "9", Version: 1, ContentHash: "p1", PrevHash: ""},
	}
	cs := groupChains(rows)
	if len(cs) != 2 {
		t.Fatalf("分组数=%d，期望 2", len(cs))
	}
	if cs[0].module != "quality" || len(cs[0].rows) != 2 {
		t.Fatalf("首组 = %+v", cs[0])
	}
	if cs[1].module != "pesticide" || len(cs[1].rows) != 1 {
		t.Fatalf("次组 = %+v", cs[1])
	}
}

func TestVerifyDetectsTamper(t *testing.T) {
	svc := &Service{}
	good := []SealInput{{Hash: "a", Prev: "", Version: 1}, {Hash: "b", Prev: "a", Version: 2}}
	if r := svc.Verify(VerifyRequest{Seals: good}); !r.Verified {
		t.Fatal("自洽链应判为通过")
	}
	broken := []SealInput{{Hash: "a", Prev: "", Version: 1}, {Hash: "b", Prev: "x", Version: 2}}
	if r := svc.Verify(VerifyRequest{Seals: broken}); r.Verified {
		t.Fatal("prev 断链应判为不通过")
	}
	head := []SealInput{{Hash: "a", Prev: "z", Version: 1}}
	if r := svc.Verify(VerifyRequest{Seals: head}); r.Verified {
		t.Fatal("首环带 prev 应判为不通过")
	}
	if r := svc.Verify(VerifyRequest{}); r.Verified {
		t.Fatal("空输入不应判为通过")
	}
}

func TestSpecDoc(t *testing.T) {
	s := SpecDoc()
	if s.Algorithm == "" || len(s.Rule) < 3 {
		t.Fatalf("口径不完整: %+v", s)
	}
}
