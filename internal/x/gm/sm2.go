// Package gm 封装国密（GM/T）密码能力，当前提供 SM2 签名与验签。
//
// 私钥只从环境变量读取，不落仓库、不打日志：
//   - NEXADMIN_REGPREPORT_SM2_KEY      私钥内容：64 位十六进制、base64(32 字节) 或 PEM(PKCS#8)
//   - NEXADMIN_REGPREPORT_SM2_KEY_FILE 私钥文件路径，文件内容格式同上；非 Windows 要求权限 0600
//   - NEXADMIN_REGPREPORT_SM2_UID      签名用户标识（默认 1234567812345678）
package gm

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/emmansun/gmsm/pkcs8"
	"github.com/emmansun/gmsm/sm2"
)

// 私钥与签名参数的环境变量名。
const (
	EnvPrivateKey     = "NEXADMIN_REGPREPORT_SM2_KEY"
	EnvPrivateKeyFile = "NEXADMIN_REGPREPORT_SM2_KEY_FILE"
	EnvUID            = "NEXADMIN_REGPREPORT_SM2_UID"
)

// ErrNotConfigured 表示未配置 SM2 私钥（调用方可用 errors.Is 识别）。
var ErrNotConfigured = errors.New("gm: 未配置 SM2 私钥（" + EnvPrivateKey + " 或 " + EnvPrivateKeyFile + "）")

// LoadPrivateKeyFromEnv 按优先级读取 SM2 私钥：先 KEY 内容，再 KEY_FILE 文件。
// 两者都未设置时返回 ErrNotConfigured；已设置但内容非法时返回具体格式错误。
func LoadPrivateKeyFromEnv() (*sm2.PrivateKey, error) {
	return LoadPrivateKeyNamed(EnvPrivateKey, EnvPrivateKeyFile)
}

// LoadPrivateKeyNamed 按指定环境变量名读取私钥（先内容后文件），供其他能力复用同一套解析逻辑。
func LoadPrivateKeyNamed(keyEnv, fileEnv string) (*sm2.PrivateKey, error) {
	if raw := strings.TrimSpace(os.Getenv(keyEnv)); raw != "" {
		return ParsePrivateKey([]byte(raw))
	}
	if path := strings.TrimSpace(os.Getenv(fileEnv)); path != "" {
		if err := checkKeyFilePermission(path); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("gm: 读取 SM2 私钥文件失败: %w", err)
		}
		return ParsePrivateKey(data)
	}
	return nil, ErrNotConfigured
}

// LoadPublicKeyNamed 按指定环境变量名读取公钥（先内容后文件）。
// 公钥格式：130 位十六进制（04||X||Y）、128 位十六进制（X||Y）或 base64（65 字节未压缩点）。
func LoadPublicKeyNamed(keyEnv, fileEnv string) (*ecdsa.PublicKey, error) {
	if raw := strings.TrimSpace(os.Getenv(keyEnv)); raw != "" {
		return ParsePublicKey([]byte(raw))
	}
	if path := strings.TrimSpace(os.Getenv(fileEnv)); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("gm: 读取 SM2 公钥文件失败: %w", err)
		}
		return ParsePublicKey(data)
	}
	return nil, ErrNotConfigured
}

// ParsePublicKey 解析未压缩公钥点；X||Y（128 位十六进制）会自动补 04 前缀。
func ParsePublicKey(data []byte) (*ecdsa.PublicKey, error) {
	text := strings.TrimSpace(string(data))
	if text == "" {
		return nil, errors.New("gm: SM2 公钥内容为空")
	}
	raw, err := hex.DecodeString(text)
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(text)
	}
	if err != nil || len(raw) == 0 {
		return nil, errors.New("gm: SM2 公钥格式不支持（需十六进制或 base64 的未压缩点）")
	}
	if len(raw) == 64 {
		raw = append([]byte{0x04}, raw...)
	}
	pub, err := sm2.NewPublicKey(raw)
	if err != nil {
		return nil, fmt.Errorf("gm: SM2 公钥内容非法: %w", err)
	}
	return pub, nil
}

// PublicKeyBytes 返回未压缩公钥点（04||X||Y），用于指纹与分发。
func PublicKeyBytes(pub *ecdsa.PublicKey) []byte {
	if pub == nil || pub.X == nil || pub.Y == nil {
		return nil
	}
	return elliptic.Marshal(pub.Curve, pub.X, pub.Y)
}

// ParsePrivateKey 解析三种私钥格式：64 位十六进制、base64(32 字节) 或 PEM(PKCS#8)。
func ParsePrivateKey(data []byte) (*sm2.PrivateKey, error) {
	text := strings.TrimSpace(string(data))
	if text == "" {
		return nil, errors.New("gm: SM2 私钥内容为空")
	}
	if strings.Contains(text, "-----BEGIN") {
		block, _ := pem.Decode([]byte(text))
		if block == nil {
			return nil, errors.New("gm: SM2 私钥 PEM 解码失败")
		}
		priv, err := pkcs8.ParsePKCS8PrivateKeySM2(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("gm: SM2 私钥 PKCS#8 解析失败: %w", err)
		}
		return priv, nil
	}
	if raw, err := hex.DecodeString(text); err == nil && len(raw) == 32 {
		return newPrivateKey(raw)
	}
	if raw, err := base64.StdEncoding.DecodeString(text); err == nil && len(raw) == 32 {
		return newPrivateKey(raw)
	}
	return nil, errors.New("gm: SM2 私钥格式不支持（需 64 位十六进制、base64 32 字节或 PEM/PKCS#8）")
}

// newPrivateKey 用 32 字节大端私钥构造 sm2.PrivateKey。
func newPrivateKey(raw []byte) (*sm2.PrivateKey, error) {
	priv, err := sm2.NewPrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("gm: SM2 私钥内容非法: %w", err)
	}
	return priv, nil
}

// checkKeyFilePermission 校验私钥文件（非 Windows 必须为 0600）。
func checkKeyFilePermission(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("gm: 无法读取 SM2 私钥文件属性: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("gm: SM2 私钥路径不是普通文件: %s", path)
	}
	if runtime.GOOS == "windows" {
		// Windows 没有 POSIX 权限位，跳过 0600 校验；请用 ACL 限制文件访问。
		return nil
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		return fmt.Errorf("gm: SM2 私钥文件权限必须为 0600，当前为 %04o: %s", perm, path)
	}
	return nil
}

// Sign 对 msg 做 SM2 签名（SM3 摘要、默认 UID，可由 EnvUID 覆盖），
// 返回 base64.StdEncoding 编码的 ASN.1 DER 签名。
func Sign(priv *sm2.PrivateKey, msg []byte) (string, error) {
	if priv == nil {
		return "", errors.New("gm: SM2 私钥为空")
	}
	sig, err := priv.Sign(rand.Reader, msg, sm2.NewSM2SignerOption(true, signingUID()))
	if err != nil {
		return "", fmt.Errorf("gm: SM2 签名失败: %w", err)
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// Verify 校验 Sign 生成的 base64 DER 签名；签名非法、公钥为空或 UID 不一致时返回 false。
func Verify(pub *ecdsa.PublicKey, msg []byte, sigB64 string) bool {
	if pub == nil || pub.Curve == nil || pub.X == nil || pub.Y == nil {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) == 0 {
		return false
	}
	return sm2.VerifyASN1WithSM2(pub, signingUID(), msg, sig)
}

// signingUID 返回签名用户标识；环境变量为空时返回 nil，由 gmsm 使用默认 UID。
func signingUID() []byte {
	if uid := strings.TrimSpace(os.Getenv(EnvUID)); uid != "" {
		return []byte(uid)
	}
	return nil
}
