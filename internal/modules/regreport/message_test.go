package regreport

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// singleInput 是 (a) 单条 filled 报文的固定输入：外层字段齐全、id/时间固定，可复现。
func singleInput() EnvelopeInput {
	return EnvelopeInput{
		ID:      "0123456789abcdef0123456789abcdef",
		UID:     "370000",
		OrderID: "adjgkd86ndksngkse9hf9urbvao2rs23",
		Now:     fixedNow,
		Records: []Record{{
			"cfdm":   "3700000000000000000010001",
			"cfmc":   "1号仓",
			"czbz":   CzbzInsert,
			"zhgxsj": "2022-02-05 10:20:00",
		}},
	}
}

// decodeEnvelope 解析报文 JSON，失败即终止。
func decodeEnvelope(t *testing.T, b []byte) Envelope {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("报文不是合法 JSON: %v (%s)", err, b)
	}
	return env
}

// TestEnvelope_Golden_Single (a) 单条 filled 报文：外层字段齐全、data 为数组、字段顺序稳定。
func TestEnvelope_Golden_Single(t *testing.T) {
	got, err := BuildUploadMessage(singleInput())
	if err != nil {
		t.Fatalf("BuildUploadMessage 错误: %v", err)
	}
	assertGolden(t, "envelope_single.golden", got)

	env := decodeEnvelope(t, got)
	if env.ID != "0123456789abcdef0123456789abcdef" || env.UID != "370000" || env.OrderID != "adjgkd86ndksngkse9hf9urbvao2rs23" {
		t.Fatalf("外层字段不符: %+v", env)
	}
	if env.AccessToken != "370000_2022-02-05" {
		t.Fatalf("access_token=%s", env.AccessToken)
	}
	if env.DataLength != 1 {
		t.Fatalf("datalength=%d", env.DataLength)
	}
	if !bytes.HasPrefix(env.Data, []byte("[")) || !bytes.HasSuffix(env.Data, []byte("]")) {
		t.Fatalf("data 应为 JSON 数组: %s", env.Data)
	}
	if bytes.ContainsAny(got, "\n") {
		t.Fatalf("报文不应含换行: %q", got)
	}
	// 字段顺序稳定：id 最先、digst 最后。
	if bytes.Index(got, []byte("\"id\"")) != 1 || !bytes.HasSuffix(got, []byte("\"digst\":\""+env.Digest+"\"}")) {
		t.Fatalf("字段顺序不符: %s", got)
	}
}

// TestEnvelope_Golden_DefaultCzbz (b) 记录缺 czbz/zhgxsj 时补 czbz=i 与 zhgxsj（用报文时间）。
func TestEnvelope_Golden_DefaultCzbz(t *testing.T) {
	in := EnvelopeInput{
		ID:      "ffffffffffffffffffffffffffffffff",
		UID:     "370000",
		OrderID: "order-default-czbz",
		Now:     fixedNow,
		Records: []Record{{"kqdm": "370000000000000000001", "kqmc": "示例库区"}},
	}
	got, err := BuildUploadMessage(in)
	if err != nil {
		t.Fatalf("BuildUploadMessage 错误: %v", err)
	}
	assertGolden(t, "envelope_default_czbz.golden", got)

	env := decodeEnvelope(t, got)
	var recs []map[string]any
	if err := json.Unmarshal(env.Data, &recs); err != nil || len(recs) != 1 {
		t.Fatalf("data 解析失败: %v (%s)", err, env.Data)
	}
	if recs[0]["czbz"] != "i" {
		t.Fatalf("缺省 czbz 应为 i: %v", recs[0])
	}
	if recs[0]["zhgxsj"] != fixedNow.Format(TimeLayout) {
		t.Fatalf("缺省 zhgxsj=%v", recs[0]["zhgxsj"])
	}
}

// TestEnvelope_Golden_Batches (c) data 超 100 条自动分批：201 条 -> 3 个报文（100/100/1）。
func TestEnvelope_Golden_Batches(t *testing.T) {
	records := make([]Record, 201)
	for i := range records {
		records[i] = Record{"seq": fmt.Sprintf("%03d", i)}
	}
	seq := 0
	in := EnvelopeInput{
		UID:     "370000",
		OrderID: "order-batch",
		Now:     fixedNow,
		IDFunc:  func() string { seq++; return fmt.Sprintf("%032d", seq) },
	}
	msgs, err := BuildUploadMessages(records, in)
	if err != nil {
		t.Fatalf("BuildUploadMessages 错误: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("201 条应分 3 批，实际 %d", len(msgs))
	}
	assertGolden(t, "envelope_batches.golden", bytes.Join(msgs, []byte("\n")))

	wantLens := []int{100, 100, 1}
	ids := map[string]bool{}
	for i, msg := range msgs {
		env := decodeEnvelope(t, msg)
		var recs []any
		if err := json.Unmarshal(env.Data, &recs); err != nil {
			t.Fatalf("第 %d 批 data 解析失败: %v", i, err)
		}
		if len(recs) != wantLens[i] {
			t.Fatalf("第 %d 批 %d 条，期望 %d", i, len(recs), wantLens[i])
		}
		if len(recs) > MaxBatchSize {
			t.Fatalf("第 %d 批超过 %d 条", i, MaxBatchSize)
		}
		if env.ID == "" || env.DataLength != len(recs) || env.Digest != Digst(env.Data) {
			t.Fatalf("第 %d 批外层异常: %+v", i, env)
		}
		if ids[env.ID] {
			t.Fatalf("报文标识重复: %s", env.ID)
		}
		ids[env.ID] = true
	}
}

// TestEnvelope_DigstEqualsDataMD5 (d) digst 等于 data 字段字符串的 MD5（大写十六进制）。
func TestEnvelope_DigstEqualsDataMD5(t *testing.T) {
	got, err := BuildUploadMessage(singleInput())
	if err != nil {
		t.Fatalf("BuildUploadMessage 错误: %v", err)
	}
	env := decodeEnvelope(t, got)
	sum := md5.Sum(env.Data)
	want := strings.ToUpper(hex.EncodeToString(sum[:]))
	if env.Digest != want {
		t.Fatalf("digst=%s 期望 %s", env.Digest, want)
	}
	if env.Digest != Digst(env.Data) {
		t.Fatal("Digst() 与报文 digst 不一致")
	}
	if len(env.Digest) != 32 {
		t.Fatalf("digst 长度=%d，应为 32 位十六进制", len(env.Digest))
	}
}

// TestEnvelope_AccessTokenModes (e) access_token 两种模式：plain 明文、sm2 未启用。
func TestEnvelope_AccessTokenModes(t *testing.T) {
	// 默认签名器：明文 uid_yyyy-MM-dd。
	env, err := BuildEnvelope(EnvelopeInput{ID: "x", UID: "370000", Now: fixedNow, Records: []Record{{"a": 1}}})
	if err != nil {
		t.Fatalf("默认（plain）模式错误: %v", err)
	}
	if env.AccessToken != "370000_2022-02-05" {
		t.Fatalf("plain token=%s", env.AccessToken)
	}

	// 显式 PlainSigner 与默认一致。
	env2, err := BuildEnvelope(EnvelopeInput{ID: "x", UID: "370000", Now: fixedNow, Signer: PlainSigner{}, Records: []Record{{"a": 1}}})
	if err != nil || env2.AccessToken != "370000_2022-02-05" {
		t.Fatalf("PlainSigner token=%s err=%v", env2.AccessToken, err)
	}

	// Token 显式指定时跳过签名器（对 sm2 也适用）。
	env3, err := BuildEnvelope(EnvelopeInput{ID: "x", Token: "custom-token", Signer: SM2Signer{}, Records: []Record{{"a": 1}}})
	if err != nil || env3.AccessToken != "custom-token" {
		t.Fatalf("显式 token 未生效: %+v err=%v", env3, err)
	}

	// 2022 国密：未启用，返回「需框架国密支持」。
	if _, err := BuildEnvelope(EnvelopeInput{ID: "x", UID: "370000", Now: fixedNow, Signer: SM2Signer{}, Records: []Record{{"a": 1}}}); !errors.Is(err, ErrSignerUnsupported) {
		t.Fatalf("sm2 应返回 ErrSignerUnsupported，实际 %v", err)
	}

	// 注册表含 plain 与 sm2。
	if _, ok := SignerByName("plain"); !ok {
		t.Fatal("注册表缺 plain")
	}
	if sg, ok := SignerByName("sm2"); !ok || sg.Name() != "sm2" {
		t.Fatalf("sm2 注册异常: %v ok=%v", sg, ok)
	}
	if _, ok := SignerByName("nope"); ok {
		t.Fatal("未知签名器应返回 false")
	}
	if names := strings.Join(SignerNames(), ","); names != "plain,sm2" {
		t.Fatalf("SignerNames=%s", names)
	}
}

// TestBuildEnvelope_RejectsOverBatch 单次超过 100 条应报错（提示分批）。
func TestBuildEnvelope_RejectsOverBatch(t *testing.T) {
	records := make([]Record, MaxBatchSize+1)
	for i := range records {
		records[i] = Record{"seq": i}
	}
	if _, err := BuildEnvelope(EnvelopeInput{Records: records}); err == nil {
		t.Fatalf("超过 %d 条应报错", MaxBatchSize)
	}
	if _, err := BuildUploadMessages(records, EnvelopeInput{}); err != nil {
		t.Fatalf("BuildUploadMessages 应自动分批而非报错: %v", err)
	}
}

// TestSplitBatches 分批边界：0 -> nil，100 -> 1 批，101 -> 2 批。
func TestSplitBatches(t *testing.T) {
	if got := SplitBatches(nil); got != nil {
		t.Fatalf("空输入应返回 nil，实际 %v", got)
	}
	mk := func(n int) []Record {
		r := make([]Record, n)
		for i := range r {
			r[i] = Record{"i": i}
		}
		return r
	}
	if got := SplitBatches(mk(100)); len(got) != 1 || len(got[0]) != 100 {
		t.Fatalf("100 条应 1 批，实际 %d 批", len(got))
	}
	got := SplitBatches(mk(101))
	if len(got) != 2 || len(got[0]) != 100 || len(got[1]) != 1 {
		t.Fatalf("101 条应分 2 批（100/1），实际 %v", got)
	}
}

// TestBuildUploadMessages_Empty 空记录不分批、不产出报文。
func TestBuildUploadMessages_Empty(t *testing.T) {
	msgs, err := BuildUploadMessages(nil, EnvelopeInput{})
	if err != nil || len(msgs) != 0 {
		t.Fatalf("空记录应无报文: %d err=%v", len(msgs), err)
	}
}

// TestUploadEndpoint 接口地址模板：2020 默认、1104 特例（无 V3.2 段）、2022 V2022。
func TestUploadEndpoint(t *testing.T) {
	cases := []struct{ template, host, code, want string }{
		{"", "10.0.0.9:8080", "1301", "http://10.0.0.9:8080/service/API/UPLOAD/V3.2/1301"},
		{EndpointTemplate2020, "10.0.0.9:8080", "1102", "http://10.0.0.9:8080/service/API/UPLOAD/V3.2/1102"},
		{EndpointTemplate2020, "10.0.0.9:8080", "1104", "http://10.0.0.9:8080/service/API/UPLOAD/1104"},
		{EndpointTemplate2022, "10.0.0.9:8080", "1301", "http://10.0.0.9:8080/service/API/UPLOAD/V2022/1301"},
		{EndpointTemplate2022, "10.0.0.9:8080", "1104", "http://10.0.0.9:8080/service/API/UPLOAD/V2022/1104"},
	}
	for _, c := range cases {
		if got := UploadEndpoint(c.template, c.host, c.code); got != c.want {
			t.Errorf("UploadEndpoint(%q,%q,%q)=%q 期望 %q", c.template, c.host, c.code, got, c.want)
		}
	}
}

// TestBuildMessage_LegacyBusinessSubset BuildMessage(Regreport) 仍是业务子集占位契约
// （兼容既有调用方与跨包集成测试；官方上传改用 BuildUploadMessage / BuildEnvelope）。
func TestBuildMessage_LegacyBusinessSubset(t *testing.T) {
	m := &Regreport{ReportType: "monthly", Period: "2026-09"}
	m.ID = 1234567890123
	b, err := BuildMessage(m)
	if err != nil {
		t.Fatalf("BuildMessage 错误: %v", err)
	}
	var msg map[string]any
	if err := json.Unmarshal(b, &msg); err != nil {
		t.Fatalf("报文不是合法 JSON: %v", err)
	}
	if len(msg) != 3 || msg["reportId"] != "1234567890123" || msg["reportType"] != "monthly" || msg["period"] != "2026-09" {
		t.Fatalf("业务子集占位契约不符: %v", msg)
	}
}

// TestNewMessageID 报文标识为 32 位十六进制且互不相同。
func TestNewMessageID(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 64; i++ {
		id := NewMessageID()
		if len(id) != MessageIDLength {
			t.Fatalf("id=%q 长度 %d，应为 %d", id, len(id), MessageIDLength)
		}
		if _, err := hex.DecodeString(id); err != nil {
			t.Fatalf("id=%q 非十六进制: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("id 重复: %s", id)
		}
		seen[id] = true
	}
}
