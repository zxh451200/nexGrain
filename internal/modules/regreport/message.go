package regreport

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"nextgrain--git/internal/x/gm"
)

// 官方上传报文契约（regreport）。
//
// 依据：
//   - 2020：《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）（2020 版）》
//     §5.2.3.1 表 5-4（上传请求字段）、§6.3.1（身份签名 access_token）、§7.1（接口地址与清单）。
//   - 2022：《粮食购销领域监管信息化规范》V2022 §7.3（GM/T 0054 密码技术）、
//     §7.4.1.1（上传接口地址 /service/API/UPLOAD/V2022/{接口编号}，41 个上传接口）。
//   摘录与差异见 docs-biz/10，接口契约说明见 docs-biz/03 §4。

const (
	// MaxBatchSize 是单次上传数据最大条数（2020 表 5-4 说明 c）；超过须分批。
	MaxBatchSize = 100

	// TimeLayout 是 zhgxsj（最后更新时间 String(19)）的官方格式。
	TimeLayout = "2006-01-02 15:04:05"
	// DateLayout 是 access_token 中「当天日期」的格式（yyyy-MM-dd）。
	DateLayout = "2006-01-02"

	// MessageIDLength 是报文标识 id 的长度（32 位 uuid）。
	MessageIDLength = 32
)

// 操作标志 czbz 取值（2020 §7.1 整体说明 d）。
const (
	CzbzInsert = "i" // 新增（默认）
	CzbzUpdate = "u" // 更新
	CzbzDelete = "d" // 删除
)

// Record 是一条上报数据记录：业务字段 + 操作标志 czbz + 最后更新时间 zhgxsj。
// 各接口业务字段差异大，故用 map 承载；encoding/json 对 map 按键升序输出，
// 保证序列化稳定（golden 与 digst 可复现）。
type Record map[string]any

// BuildRecord 把 Regreport 实体转成一条官方业务记录（业务子集 + czbz + zhgxsj）。
// czbz 空时默认 i（新增）；at 零值时取当前时间；zhgxsj 按 TimeLayout 输出。
func BuildRecord(m *Regreport, czbz string, at time.Time) Record {
	if m == nil {
		return Record{}
	}
	return normalizeRecord(Record{
		"reportId":   m.ID.String(),
		"reportType": m.ReportType,
		"period":     m.Period,
	}, czbz, at)
}

// normalizeRecord 复制一份记录并补齐官方的 czbz（缺省 i）与 zhgxsj（缺省用 at 填充）。
func normalizeRecord(r Record, czbz string, at time.Time) Record {
	if at.IsZero() {
		at = time.Now()
	}
	out := make(Record, len(r)+2)
	for k, v := range r {
		out[k] = v
	}
	if s, ok := out["czbz"].(string); !ok || strings.TrimSpace(s) == "" {
		if strings.TrimSpace(czbz) == "" {
			czbz = CzbzInsert
		}
		out["czbz"] = czbz
	}
	if s, ok := out["zhgxsj"].(string); !ok || strings.TrimSpace(s) == "" {
		out["zhgxsj"] = at.Format(TimeLayout)
	}
	return out
}

// Message 是 Regreport 的业务子集报文（占位契约）：只含 reportId / reportType / period。
// 它是官方 data 数组元素的业务子集（见 docs-biz/10 §5.1）；正式的官方上传报文用
// BuildEnvelope / BuildUploadMessage（在业务子集上补齐 czbz/zhgxsj 并包成官方外层）。
type Message struct {
	ReportID   string `json:"reportId"`
	ReportType string `json:"reportType"`
	Period     string `json:"period"`
}

// BuildMessage 生成 Regreport 的业务子集报文（占位契约）。
// 保留以兼容既有调用方与跨包集成测试；官方上传请改用 BuildUploadMessage / BuildEnvelope。
func BuildMessage(m *Regreport) ([]byte, error) {
	if m == nil {
		return json.Marshal(Message{})
	}
	return json.Marshal(Message{ReportID: m.ID.String(), ReportType: m.ReportType, Period: m.Period})
}

// Envelope 是官方上传报文外层（2020 表 5-4）。
type Envelope struct {
	ID          string          `json:"id"`
	UID         string          `json:"uid"`
	OrderID     string          `json:"orderid"`
	AccessToken string          `json:"access_token"`
	DataLength  int             `json:"datalength"`
	Data        json.RawMessage `json:"data"`
	Digest      string          `json:"digst"`
}

// EnvelopeInput 是构造上传报文所需的输入。
type EnvelopeInput struct {
	ID      string        // 报文标识 id，String(32) uuid；空则用 IDFunc / 自动生成
	IDFunc  func() string // 报文标识生成器；ID 非空时忽略（分批时每批调用一次）
	UID     string        // 省份行政区划代码 uid，String(6)
	OrderID string        // 指令 ID orderid
	Signer  Signer        // 身份签名器；nil 用 DefaultSigner；Token 非空时忽略
	Token   string        // 直接指定 access_token（跳过 Signer）
	Now     time.Time     // 签名日期与 zhgxsj 缺省值；零值取当前时间
	Records []Record      // 本次上传数据（≤ MaxBatchSize）
	Total   int           // datalength 数据总条数；0 表示取 len(Records)
}

// BuildEnvelope 构造官方上传报文（含规范化 data 与 digst）。
// data 恒为 JSON 数组（单条也用数组）；超过 MaxBatchSize 条返回错误（请用 BuildUploadMessages 分批）。
func BuildEnvelope(in EnvelopeInput) (Envelope, error) {
	if len(in.Records) > MaxBatchSize {
		return Envelope{}, fmt.Errorf("regreport: 单次上传最多 %d 条，实际 %d 条，请分批", MaxBatchSize, len(in.Records))
	}
	at := in.Now
	if at.IsZero() {
		at = time.Now()
	}

	records := make([]Record, len(in.Records))
	for i, r := range in.Records {
		records[i] = normalizeRecord(r, "", at)
	}
	data, err := json.Marshal(records)
	if err != nil {
		return Envelope{}, err
	}

	id := strings.TrimSpace(in.ID)
	if id == "" {
		if in.IDFunc != nil {
			id = in.IDFunc()
		} else {
			id = NewMessageID()
		}
	}

	token := in.Token
	if token == "" {
		signer := in.Signer
		if signer == nil {
			signer = DefaultSigner
		}
		if token, err = signer.Sign(in.UID, at); err != nil {
			return Envelope{}, err
		}
	}

	total := in.Total
	if total == 0 {
		total = len(records)
	}

	return Envelope{
		ID:          id,
		UID:         in.UID,
		OrderID:     in.OrderID,
		AccessToken: token,
		DataLength:  total,
		Data:        data,
		Digest:      Digst(data),
	}, nil
}

// BuildUploadMessage 生成官方上传报文的 JSON 字节（= BuildEnvelope 的序列化）。
func BuildUploadMessage(in EnvelopeInput) ([]byte, error) {
	env, err := BuildEnvelope(in)
	if err != nil {
		return nil, err
	}
	return json.Marshal(env)
}

// BuildUploadMessages 把记录按 MaxBatchSize 分批，逐批生成报文；每批报文标识独立生成
// （用 in.IDFunc，缺省自动生成 32 位 uuid）。空记录返回 nil。
func BuildUploadMessages(records []Record, in EnvelopeInput) ([][]byte, error) {
	batches := SplitBatches(records)
	out := make([][]byte, 0, len(batches))
	for _, b := range batches {
		one := in
		one.ID = ""
		one.Records = b
		msg, err := BuildUploadMessage(one)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	return out, nil
}

// SplitBatches 按 MaxBatchSize 把记录切成若干批，保持原顺序；空输入返回 nil。
func SplitBatches(records []Record) [][]Record {
	var out [][]Record
	for start := 0; start < len(records); start += MaxBatchSize {
		end := start + MaxBatchSize
		if end > len(records) {
			end = len(records)
		}
		out = append(out, records[start:end])
	}
	return out
}

// Digst 计算 data 字段字符串的 MD5 码（2020 §3.3 与表 5-4）；输出大写十六进制，与官方示例一致。
func Digst(data []byte) string {
	sum := md5.Sum(data)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// NewMessageID 生成 32 位十六进制报文标识（uuid，无连字符）。crypto/rand 失败时退回纳秒时间。
func NewMessageID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%032x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// Signer 生成身份签名 access_token。
// 2020（§6.3.1）用省级平台 RSA 私钥对「省份行政区划代码_当天日期」签名；
// 2022（§7.3）升级为符合 GM/T 0054 的密码技术（SM2）签名。
type Signer interface {
	// Name 返回签名器标识。
	Name() string
	// Sign 生成 access_token；at 为签名日期。
	Sign(uid string, at time.Time) (string, error)
}

// ErrSignerUnsupported 表示签名器未启用（需框架提供国密/RSA 密码能力）。
var ErrSignerUnsupported = errors.New("regreport: 需框架国密支持（GM/T 0054 / SM2），当前未启用")

// PlainSigner 生成明文 access_token「省份行政区划代码_当天日期」（6 位 uid + "_" + yyyy-MM-dd）。
// 它是 2020 兼容的默认签名器，仅用于占位 / 联调：官方 2020 要求在明文之上再做 RSA 签名、
// 2022 要求 SM2 签名，真实对接须替换（见 docs-biz/03 §4、docs-biz/10 §5.1）。
type PlainSigner struct{}

// Name 返回签名器标识。
func (PlainSigner) Name() string { return "plain" }

// Sign 返回明文「uid_yyyy-MM-dd」。
func (PlainSigner) Sign(uid string, at time.Time) (string, error) {
	return uid + "_" + at.Format(DateLayout), nil
}

// SM2Signer 是 2022 规范要求的国密签名器：对「uid_yyyy-MM-dd」做 SM2 签名
// （SM3 摘要，返回 base64 DER），私钥由环境变量懒加载（见 internal/x/gm）。
// 零值可用；未配置私钥时返回 ErrSignerUnsupported。
type SM2Signer struct{}

// Name 返回签名器标识。
func (SM2Signer) Name() string { return "sm2" }

// Sign 生成 access_token：签名内容与 PlainSigner 相同（uid_yyyy-MM-dd），返回 base64 签名。
// 私钥未配置时返回 ErrSignerUnsupported；已配置但私钥非法时返回具体错误（不含私钥内容）。
func (SM2Signer) Sign(uid string, at time.Time) (string, error) {
	priv, err := gm.LoadPrivateKeyFromEnv()
	if err != nil {
		if errors.Is(err, gm.ErrNotConfigured) {
			return "", ErrSignerUnsupported
		}
		return "", err
	}
	return gm.Sign(priv, []byte(uid+"_"+at.Format(DateLayout)))
}

// DefaultSigner 是默认身份签名器（2020 兼容的明文 PlainSigner）。
var DefaultSigner Signer = PlainSigner{}

// signers 是签名器注册表：名字 -> 构造函数。
var signers = map[string]func() Signer{
	"plain": func() Signer { return PlainSigner{} },
	"sm2":   func() Signer { return SM2Signer{} },
}

// SignerNames 返回已注册签名器名（升序）。
func SignerNames() []string {
	out := make([]string, 0, len(signers))
	for name := range signers {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// SignerByName 按名字构造签名器；未知名字返回 false。
func SignerByName(name string) (Signer, bool) {
	factory, ok := signers[name]
	if !ok {
		return nil, false
	}
	return factory(), true
}

// 上传接口地址模板（2020 §7.1 / 2022 §7.4.1.1）。
const (
	// EndpointTemplate2020 是 2020 规范上传地址模板：/service/API/UPLOAD/V3.2/{接口编号}。
	EndpointTemplate2020 = "http://{host}/service/API/UPLOAD/V3.2/{code}"
	// EndpointTemplate2022 是 2022 规范上传地址模板：/service/API/UPLOAD/V2022/{接口编号}。
	EndpointTemplate2022 = "http://{host}/service/API/UPLOAD/V2022/{code}"
	// EndpointTemplate2020NoVersion 是 2020 规范 1104（廒间）的特例：不带 V3.2 段（§7.1.1.4）。
	EndpointTemplate2020NoVersion = "http://{host}/service/API/UPLOAD/{code}"
	// CodeAjian 是廒间接口编号，其在 2020 规范中地址不带 V3.2 段。
	CodeAjian = "1104"
)

// UploadEndpoint 按模板渲染上传接口地址：{host} -> 接入地址，{code} -> 接口编号。
// template 为空时用 EndpointTemplate2020；2020 模板对 1104（廒间）特判去掉 V3.2 段（§7.1.1.4）。
func UploadEndpoint(template, host, code string) string {
	if strings.TrimSpace(template) == "" {
		template = EndpointTemplate2020
	}
	if template == EndpointTemplate2020 && code == CodeAjian {
		template = EndpointTemplate2020NoVersion
	}
	out := strings.ReplaceAll(template, "{host}", host)
	return strings.ReplaceAll(out, "{code}", code)
}
