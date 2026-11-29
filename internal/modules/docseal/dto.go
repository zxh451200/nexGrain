package docseal

import "time"

// DocSummary 是单证台账一行：一份单证（module + docKey）的版本数、链头摘要、链是否自洽。
type DocSummary struct {
	Module    string    `json:"module"`
	DocKey    string    `json:"docKey"`
	Versions  int       `json:"versions"`
	HeadHash  string    `json:"headHash"`
	Algorithm string    `json:"algorithm"`
	SigAlg    string    `json:"sigAlg"`
	SigState  string    `json:"sigState"`
	ChainOk   bool      `json:"chainOk"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// VersionView 是单证的一个留痕版本（不含任何数值 ID）。
type VersionView struct {
	Version   int       `json:"version"`
	Hash      string    `json:"hash"`
	Prev      string    `json:"prev"`
	Alg       string    `json:"alg"`
	SigAlg    string    `json:"sigAlg"`
	Signature string    `json:"signature"`
	SigState  string    `json:"sigState"`
	CreatedAt time.Time `json:"createdAt"`
}

// ChainView 是一份单证的完整留痕链 + 自洽校验结果。
type ChainView struct {
	Module      string        `json:"module"`
	DocKey      string        `json:"docKey"`
	Algorithm   string        `json:"algorithm"`
	Algorithms  []string      `json:"algorithms"`
	Verified    bool          `json:"verified"`
	SigState    string        `json:"sigState"`
	SignedCount int           `json:"signedCount"`
	Versions    []VersionView `json:"versions"`
}

// SealInput 是「校验器」输入的一环（可对任意链条做离线校验）。
type SealInput struct {
	Hash    string `json:"hash"`
	Prev    string `json:"prev"`
	Version int    `json:"version"`
}

// VerifyRequest 是校验请求体。
type VerifyRequest struct {
	Seals []SealInput `json:"seals"`
}

// VerifyResult 是校验结果。
type VerifyResult struct {
	Algorithm string      `json:"algorithm"`
	Verified  bool        `json:"verified"`
	Seals     []SealInput `json:"seals"`
}

// Spec 是留痕 / 防篡改口径。
type Spec struct {
	Source    string   `json:"source"`
	Algorithm string   `json:"algorithm"`
	Rule      []string `json:"rule"`
	Note      string   `json:"note"`
}

// 签名状态：按版本判定，台账取链头版本；链视图另有整体状态（含 partial）。
const (
	SigNone       = "none"       // 该版本未签名（未开启签名或历史数据）
	SigValid      = "valid"      // 签名有效
	SigInvalid    = "invalid"    // 签名无效（内容 / 签名被改动或密钥不符）
	SigUnverified = "unverified" // 有签名，但当前进程没有可用于验签的公钥
	SigPartial    = "partial"    // 链内部分版本已签名（仅链视图整体状态）
)

// ListQuery 是台账查询条件。
type ListQuery struct {
	Keyword  string
	Page     int
	PageSize int
}
