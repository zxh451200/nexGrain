package kb

import "testing"

func testDocs() []ChunkDoc {
	return []ChunkDoc{
		{ID: 1, DocID: 101, Title: "GB/T 26882 粮情测控系统", Category: "国家标准",
			Content: "规定粮情测控系统的组成与技术要求，用于粮堆温度、湿度等粮情参数的检测与控制。"},
		{ID: 2, DocID: 102, Title: "LS/T 1714 数字式粮情测控分机", Category: "行业标准",
			Content: "规定数字式粮情测控分机的技术要求、试验方法，用于分机选型、检测与验收。"},
		{ID: 3, DocID: 103, Title: "储粮通风作业", Category: "作业规程",
			Content: "mechanical ventilation keeps grain temperature low and reduces moisture."},
	}
}

// TestRankChinese 中文检索按单字 + bigram 命中，相关度高的排前。
func TestRankChinese(t *testing.T) {
	hits := Rank("粮情测控分机", testDocs(), 5)
	if len(hits) == 0 {
		t.Fatal("应有中文命中")
	}
	if hits[0].DocID != 102 {
		t.Fatalf("首选应为 102, 得到 %+v", hits)
	}
	if hits[0].Score <= 0 || hits[0].Snippet == "" {
		t.Fatalf("hit 字段不完整: %+v", hits[0])
	}
}

// TestRankEnglish 英文 / 数字按词命中。
func TestRankEnglish(t *testing.T) {
	hits := Rank("grain temperature", testDocs(), 5)
	if len(hits) == 0 {
		t.Fatal("应有英文命中")
	}
	if hits[0].DocID != 103 {
		t.Fatalf("首选应为 103, 得到 %+v", hits)
	}
}

// TestRankNoHit 无命中 / 空查询 / 空库都返回空。
func TestRankNoHit(t *testing.T) {
	if hits := Rank("量子纠缠与虫洞", testDocs(), 5); len(hits) != 0 {
		t.Fatalf("无命中应为空, 得到 %+v", hits)
	}
	if hits := Rank("   ", testDocs(), 5); len(hits) != 0 {
		t.Fatalf("空查询应为空, 得到 %+v", hits)
	}
	if hits := Rank("粮情", nil, 5); len(hits) != 0 {
		t.Fatalf("空库应为空, 得到 %+v", hits)
	}
}

// TestRankTopK topK 截断且保留最高分。
func TestRankTopK(t *testing.T) {
	all := Rank("粮情测控", testDocs(), 0)
	if len(all) < 2 {
		t.Fatalf("应有 >=2 命中, 得到 %+v", all)
	}
	top := Rank("粮情测控", testDocs(), 1)
	if len(top) != 1 {
		t.Fatalf("topK 截断失败: %+v", top)
	}
	if top[0].DocID != all[0].DocID {
		t.Fatalf("截断后应保留最高分: %+v vs %+v", top, all)
	}
}

// TestRankDeterministic 相同输入两次结果完全一致（含顺序）。
func TestRankDeterministic(t *testing.T) {
	q := "粮情测控分机"
	a := Rank(q, testDocs(), 5)
	b := Rank(q, testDocs(), 5)
	if len(a) != len(b) {
		t.Fatalf("长度不一致: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("第 %d 条不一致:\n%+v\n%+v", i, a[i], b[i])
		}
	}
}

// TestTokenizeCJK 汉字单字 + bigram；拉丁 / 数字合成词；大小写归一。
func TestTokenizeCJK(t *testing.T) {
	got := tokenize("粮温A1")
	want := map[string]bool{"粮": true, "粮温": true, "温": true, "a1": true}
	for _, tk := range got {
		delete(want, tk)
	}
	if len(want) != 0 {
		t.Fatalf("缺少分词 %v (got %v)", want, got)
	}
}
