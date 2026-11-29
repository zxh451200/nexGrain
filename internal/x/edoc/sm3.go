package edoc

import (
	"encoding/hex"
	"os"
	"strings"

	"github.com/emmansun/gmsm/sm3"
)

// Algorithm 是一组「算法名 + 展示名 + 摘要函数」，用于把算法随版本落库并支持混合链校验。
type Algorithm struct {
	Name  string // 落库标识：sha256 | sm3
	Label string // 展示名：SHA-256 | SM3
	Hash  Hasher
}

// SM3 是国密 SM3 摘要（GB/T 32905-2016）；输出小写十六进制。
func SM3(data []byte) string {
	sum := sm3.Sum(data)
	return hex.EncodeToString(sum[:])
}

var (
	// SHA256Algorithm 是默认摘要算法（存量行为不变）。
	SHA256Algorithm = Algorithm{Name: "sha256", Label: "SHA-256", Hash: SHA256}
	// SM3Algorithm 是国密摘要算法，由 NEXADMIN_EDOC_HASH_ALG=sm3 启用。
	SM3Algorithm = Algorithm{Name: "sm3", Label: "SM3", Hash: SM3}
)

// AlgorithmByName 按落库标识取算法；空值 / 未知值回退 SHA-256（兼容存量链）。
func AlgorithmByName(name string) Algorithm {
	if strings.EqualFold(strings.TrimSpace(name), SM3Algorithm.Name) {
		return SM3Algorithm
	}
	return SHA256Algorithm
}

// AlgorithmFromEnv 读取 NEXADMIN_EDOC_HASH_ALG（sha256 | sm3），未设置时保持 SHA-256。
// 切换只影响新写入的版本；旧版本按各自 hash_alg 校验，旧链无需重算。
func AlgorithmFromEnv() Algorithm {
	return AlgorithmByName(os.Getenv("NEXADMIN_EDOC_HASH_ALG"))
}

// LabelFor 返回算法展示名；未知标识原样返回，便于排查历史数据。
func LabelFor(name string) string {
	switch {
	case name == "" || strings.EqualFold(name, SHA256Algorithm.Name):
		return SHA256Algorithm.Label
	case strings.EqualFold(name, SM3Algorithm.Name):
		return SM3Algorithm.Label
	default:
		return strings.TrimSpace(name)
	}
}
