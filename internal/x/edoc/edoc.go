// Package edoc 提供电子单证的防篡改与留痕能力（跨模块统一能力，非独立模块）：
// 内容摘要（可换国密 SM3）、按单证串接的哈希链，以及与"关键环节双人复核"配套的校验。
package edoc

import (
	"crypto/sha256"
	"encoding/hex"
)

// Hasher 计算内容摘要。默认 SHA-256；信创里程碑接入国密 SM3 时整体替换实现即可。
type Hasher func(data []byte) string

// SHA256 是默认摘要实现。
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Seal 是一份单证的留痕：本版本内容摘要 + 上一版本的链式摘要。
type Seal struct {
	Hash    string `json:"hash"`
	Prev    string `json:"prev"`
	Version int    `json:"version"`
	Alg     string `json:"alg"`
	// SigAlg / Signature 是版本签名（可选）：SM2 软件密钥签名，未开启时为空。
	SigAlg    string `json:"sigAlg,omitempty"`
	Signature string `json:"signature,omitempty"`
}

// Next 基于上一份 Seal（可为 nil）生成本次 Seal，形成防篡改链：任一版本被改动都会断链。
func Next(prev *Seal, data []byte, hash Hasher) Seal {
	if hash == nil {
		hash = SHA256
	}
	return NextAlg(prev, data, Algorithm{Name: SHA256Algorithm.Name, Label: SHA256Algorithm.Label, Hash: hash})
}

// NextAlg 与 Next 相同，但显式指定摘要算法，并把算法名记入 Seal.Alg（逐版本可追溯）。
func NextAlg(prev *Seal, data []byte, alg Algorithm) Seal {
	if alg.Hash == nil {
		alg = SHA256Algorithm
	}
	if alg.Name == "" {
		alg.Name = "custom"
	}
	pv, pver := "", 0
	if prev != nil {
		pv, pver = prev.Hash, prev.Version
	}
	return Seal{Hash: alg.Hash(data), Prev: pv, Version: pver + 1, Alg: alg.Name}
}

// Verify 校验一条链是否自洽：每环摘要非空、首环无前驱、其余环的 Prev 等于上一环的 Hash，
// 且版本自 1 起连续。能检出链内改写与首环篡改；若要在内容可得时连"尾环摘要被改写"也检出，
// 用 VerifyChain 逐版本重算内容摘要比对。
func Verify(seals []Seal) bool {
	for i, s := range seals {
		if s.Hash == "" {
			return false
		}
		want := 0
		if i > 0 {
			want = seals[i-1].Version
			if s.Prev != seals[i-1].Hash {
				return false
			}
		} else if s.Prev != "" {
			return false
		}
		if s.Version != want+1 {
			return false
		}
	}
	return true
}

// VerifyChain 在 Verify 的基础上，用内容逐版本重算摘要：hash(payloads[i]) 必须等于该环 Hash。
// payloads 与 seals 一一对应。任一环内容、摘要或链式关系被改动都会失败（含尾环摘要篡改）。
func VerifyChain(seals []Seal, payloads [][]byte, hash Hasher) bool {
	if len(seals) != len(payloads) {
		return false
	}
	if hash == nil {
		hash = SHA256
	}
	if !Verify(seals) {
		return false
	}
	for i, s := range seals {
		if hash(payloads[i]) != s.Hash {
			return false
		}
	}
	return true
}

// VerifyChainAlg 按每一环记录的算法（Alg，缺省 SHA-256）逐版本重算摘要，
// 因此同一份单证在切换算法前后形成的混合链也能正确校验。
func VerifyChainAlg(seals []Seal, payloads [][]byte) bool {
	if len(seals) != len(payloads) {
		return false
	}
	if !Verify(seals) {
		return false
	}
	for i, s := range seals {
		if AlgorithmByName(s.Alg).Hash(payloads[i]) != s.Hash {
			return false
		}
	}
	return true
}

// Review 实现"关键环节双人复核"：提交人与复核人必须是不同账号，且复核通过。
type Review struct {
	Submitter string
	Reviewer  string
	Approved  bool
}

// Valid 双人复核校验：提交/复核非空且为不同人，且已通过。
func (r Review) Valid() bool {
	return r.Submitter != "" && r.Reviewer != "" && r.Submitter != r.Reviewer && r.Approved
}
