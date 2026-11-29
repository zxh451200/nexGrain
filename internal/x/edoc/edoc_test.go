package edoc

import "testing"

func TestNextBuildsChain(t *testing.T) {
	a := Next(nil, []byte("v1"), nil)
	if a.Version != 1 || a.Prev != "" {
		t.Fatalf("first seal wrong: %+v", a)
	}
	b := Next(&a, []byte("v2"), nil)
	if b.Version != 2 || b.Prev != a.Hash {
		t.Fatalf("second seal wrong: %+v", b)
	}
	if !Verify([]Seal{a, b}) {
		t.Fatal("chain should be valid")
	}
	bad := []Seal{a, b}
	bad[1].Prev = "tampered"
	if Verify(bad) {
		t.Fatal("tampered chain must fail")
	}
}

func TestReview(t *testing.T) {
	if (Review{Submitter: "a", Reviewer: "a", Approved: true}).Valid() {
		t.Fatal("same person must not pass")
	}
	if (Review{Submitter: "a", Reviewer: "b", Approved: false}).Valid() {
		t.Fatal("unapproved must not pass")
	}
	if !(Review{Submitter: "a", Reviewer: "b", Approved: true}).Valid() {
		t.Fatal("valid review rejected")
	}
}

func TestVerifyRejectsEmptyHashAndHeadPrev(t *testing.T) {
	a := Next(nil, []byte("v1"), nil)
	em := a
	em.Hash = ""
	if Verify([]Seal{em}) {
		t.Fatal("empty hash must fail")
	}
	headPrev := Next(nil, []byte("v1"), nil)
	headPrev.Prev = "x"
	if Verify([]Seal{headPrev}) {
		t.Fatal("first seal with prev must fail")
	}
}

func TestVerifyChain(t *testing.T) {
	p1 := []byte("v1")
	p2 := []byte("v2")
	a := Next(nil, p1, nil)
	b := Next(&a, p2, nil)
	if !VerifyChain([]Seal{a, b}, [][]byte{p1, p2}, nil) {
		t.Fatal("intact chain must pass")
	}
	// 尾环摘要被改写：Verify 检不出，VerifyChain 必须检出。
	tail := []Seal{a, b}
	tail[1].Hash = SHA256([]byte("forged"))
	if !Verify(tail) {
		t.Fatal("tail hash tamper is invisible to Verify (documented limitation)")
	}
	if VerifyChain(tail, [][]byte{p1, p2}, nil) {
		t.Fatal("VerifyChain must detect tail hash tamper")
	}
	// 内容被改写（摘要未变）。
	if VerifyChain([]Seal{a, b}, [][]byte{p1, []byte("v2-forged")}, nil) {
		t.Fatal("content tamper must fail")
	}
	// 长度不一致。
	if VerifyChain([]Seal{a, b}, [][]byte{p1}, nil) {
		t.Fatal("length mismatch must fail")
	}
	// 显式 hasher 与默认一致。
	if !VerifyChain([]Seal{a, b}, [][]byte{p1, p2}, SHA256) {
		t.Fatal("explicit hasher must pass")
	}
}
