package edoc

import "testing"

// GB/T 32905-2016 标准向量。
func TestSM3StandardVector(t *testing.T) {
	const want = "66c7f0f462eeedd9d1f2d46bdc10e4e24167c4875cf2f7a2297da02b8f4ba8e0"
	if got := SM3([]byte("abc")); got != want {
		t.Fatalf("SM3(abc)=%s，期望 %s", got, want)
	}
}

func TestAlgorithmFromEnvAndFallback(t *testing.T) {
	t.Setenv("NEXADMIN_EDOC_HASH_ALG", "sm3")
	if got := AlgorithmFromEnv(); got.Name != "sm3" || got.Label != "SM3" {
		t.Fatalf("应启用 SM3: %+v", got)
	}
	t.Setenv("NEXADMIN_EDOC_HASH_ALG", "unknown")
	if got := AlgorithmFromEnv(); got.Name != "sha256" {
		t.Fatalf("未知算法应回退 SHA-256: %+v", got)
	}
	t.Setenv("NEXADMIN_EDOC_HASH_ALG", "")
	if got := AlgorithmFromEnv(); got.Name != "sha256" {
		t.Fatalf("默认应为 SHA-256: %+v", got)
	}
}

func TestMixedAlgorithmChainVerifies(t *testing.T) {
	p1, p2, p3 := []byte("v1"), []byte("v2"), []byte("v3")
	a := NextAlg(nil, p1, SHA256Algorithm)
	b := NextAlg(&a, p2, SM3Algorithm)
	c := NextAlg(&b, p3, SM3Algorithm)
	if a.Alg != "sha256" || b.Alg != "sm3" || c.Alg != "sm3" {
		t.Fatalf("算法标签异常: %+v %+v %+v", a, b, c)
	}
	seals := []Seal{a, b, c}
	if !VerifyChainAlg(seals, [][]byte{p1, p2, p3}) {
		t.Fatal("混合算法链应校验通过")
	}
	if VerifyChainAlg(seals, [][]byte{p1, []byte("forged"), p3}) {
		t.Fatal("内容被改写应校验失败")
	}
	if VerifyChainAlg(seals, [][]byte{p1, p2}) {
		t.Fatal("长度不一致应校验失败")
	}
}

func TestLabelFor(t *testing.T) {
	if LabelFor("") != "SHA-256" || LabelFor("sha256") != "SHA-256" || LabelFor("SM3") != "SM3" {
		t.Fatal("算法展示名异常")
	}
	if LabelFor("custom") != "custom" {
		t.Fatal("未知算法应原样返回")
	}
}
