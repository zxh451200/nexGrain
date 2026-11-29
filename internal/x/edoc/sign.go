package edoc

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/emmansun/gmsm/sm2"

	"nextgrain--git/internal/x/gm"
)

// 单证签名相关环境变量。签名开关默认关闭，存量行为不变。
const (
	EnvSign       = "NEXADMIN_EDOC_SIGN"
	EnvSM2Key     = "NEXADMIN_EDOC_SM2_KEY"
	EnvSM2KeyFile = "NEXADMIN_EDOC_SM2_KEY_FILE"
	EnvSM2Pub     = "NEXADMIN_EDOC_SM2_PUB"
	EnvSM2PubFile = "NEXADMIN_EDOC_SM2_PUB_FILE"
)

// SignAlgSM2 是当前支持的单证签名算法标识（落库到 sig_alg 列）。
const SignAlgSM2 = "sm2"

// Signer 是对单个留痕版本的签名 / 验签器：SM2（软件密钥）实现。
// 签名只覆盖「链字段」，因此既能证明该版本由持钥方签发，也能定位到具体版本。
type Signer struct {
	Alg         string // 落库标识：sm2
	Label       string // 展示名：SM2
	Fingerprint string // 公钥指纹（SM3 十六进制），用于识别密钥轮换
	sign        func(msg []byte) (string, error)
	verify      func(msg []byte, sig string) bool
}

// Sign 对规范化后的版本消息签名，返回 base64(ASN.1 DER)。
func (s *Signer) Sign(msg []byte) (string, error) {
	if s == nil || s.sign == nil {
		return "", errors.New("edoc: 单证签名器未启用")
	}
	return s.sign(msg)
}

// Verify 校验版本签名；未启用验签器或签名为空时返回 false。
func (s *Signer) Verify(msg []byte, sig string) bool {
	if s == nil || s.verify == nil || strings.TrimSpace(sig) == "" {
		return false
	}
	return s.verify(msg, sig)
}

// Signing 表示该签名器具备签发能力（验签器只有 Verify）。
func (s *Signer) Signing() bool { return s != nil && s.sign != nil }

// SignerFromEnv 读取 NEXADMIN_EDOC_SIGN：空 / off / none / 0 / false 表示不签名；
// sm2 表示用 NEXADMIN_EDOC_SM2_KEY(_FILE)，未配置时回退 NEXADMIN_REGPREPORT_SM2_KEY(_FILE)。
// 开启但密钥不可用时返回错误（宁可写失败，也不静默落一条未签名记录）。
func SignerFromEnv() (*Signer, error) {
	switch name := strings.ToLower(strings.TrimSpace(os.Getenv(EnvSign))); name {
	case "", "off", "none", "0", "false":
		return nil, nil
	case SignAlgSM2:
		priv, err := loadEdocPrivateKey()
		if err != nil {
			return nil, err
		}
		return newSM2Signer(priv), nil
	default:
		return nil, fmt.Errorf("edoc: 不支持的 %s=%q（仅支持 sm2）", EnvSign, name)
	}
}

// VerifierFromEnv 构造只验签的签名器：优先 NEXADMIN_EDOC_SM2_PUB(_FILE)，
// 否则由已配置的私钥推导公钥；都不可用时返回 nil（台账显示「未校验」而不是误报无效）。
func VerifierFromEnv() *Signer {
	pub, err := gm.LoadPublicKeyNamed(EnvSM2Pub, EnvSM2PubFile)
	if err != nil {
		priv, perr := loadEdocPrivateKey()
		if perr != nil {
			return nil
		}
		pub = &priv.PublicKey
	}
	return newSM2Verifier(pub)
}

func newSM2Signer(priv *sm2.PrivateKey) *Signer {
	s := newSM2Verifier(&priv.PublicKey)
	s.sign = func(msg []byte) (string, error) { return gm.Sign(priv, msg) }
	return s
}

func newSM2Verifier(pub *ecdsa.PublicKey) *Signer {
	fp := ""
	if raw := gm.PublicKeyBytes(pub); len(raw) > 0 {
		fp = SM3(raw)
	}
	return &Signer{
		Alg:         SignAlgSM2,
		Label:       "SM2",
		Fingerprint: fp,
		verify:      func(msg []byte, sig string) bool { return gm.Verify(pub, msg, sig) },
	}
}

// loadEdocPrivateKey 先读单证专用密钥，再回退监管上报密钥（一把密钥可同时用于两处）。
func loadEdocPrivateKey() (*sm2.PrivateKey, error) {
	priv, err := gm.LoadPrivateKeyNamed(EnvSM2Key, EnvSM2KeyFile)
	if err == nil {
		return priv, nil
	}
	if !errors.Is(err, gm.ErrNotConfigured) {
		return nil, err
	}
	priv, fallback := gm.LoadPrivateKeyFromEnv()
	if fallback == nil {
		return priv, nil
	}
	if errors.Is(fallback, gm.ErrNotConfigured) {
		return nil, fmt.Errorf("edoc: 已开启 %s=sm2，但未配置 %s / %s（或回退的 %s）", EnvSign, EnvSM2Key, EnvSM2KeyFile, gm.EnvPrivateKey)
	}
	return nil, fallback
}

// signPayload 是签名的规范化消息结构（字段顺序固定，JSON 编码确定）。
type signPayload struct {
	Schema  string `json:"schema"`
	Module  string `json:"module"`
	DocKey  string `json:"docKey"`
	Version int    `json:"version"`
	Alg     string `json:"alg"`
	Hash    string `json:"hash"`
	Prev    string `json:"prev"`
}

// SignMessage 生成某一留痕版本的待签名消息：v1 结构 + 模块 / 单证 / 版本 / 算法 / 摘要 / 前驱。
// 任一字段被改动都会导致验签失败，因此签名与链字段一一绑定。
func SignMessage(module, docKey string, version int, alg, hash, prev string) []byte {
	raw, _ := json.Marshal(signPayload{
		Schema:  "biz_doc_seal/v1",
		Module:  module,
		DocKey:  docKey,
		Version: version,
		Alg:     alg,
		Hash:    hash,
		Prev:    prev,
	})
	return raw
}
