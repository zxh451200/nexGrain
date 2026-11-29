package gm

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/emmansun/gmsm/pkcs8"
	"github.com/emmansun/gmsm/sm2"
)

// mustKey 生成一把测试用 SM2 私钥。
func mustKey(t *testing.T) *sm2.PrivateKey {
	t.Helper()
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 SM2 密钥失败: %v", err)
	}
	return priv
}

// rawKey 返回 32 字节大端私钥。
func rawKey(t *testing.T, priv *sm2.PrivateKey) []byte {
	t.Helper()
	return priv.D.FillBytes(make([]byte, 32))
}

func TestSignVerifyRoundTrip(t *testing.T) {
	t.Setenv(EnvUID, "")
	priv := mustKey(t)
	msg := []byte("370000_2026-10-23")

	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatalf("Sign 返回错误: %v", err)
	}
	if _, err := base64.StdEncoding.DecodeString(sig); err != nil {
		t.Fatalf("签名不是合法 base64: %v", err)
	}
	if !Verify(&priv.PublicKey, msg, sig) {
		t.Fatal("正确消息验签应通过")
	}
	if Verify(&priv.PublicKey, []byte("370000_2026-10-24"), sig) {
		t.Fatal("篡改消息验签应失败")
	}
	other := mustKey(t)
	if Verify(&other.PublicKey, msg, sig) {
		t.Fatal("错误公钥验签应失败")
	}
	if Verify(&priv.PublicKey, msg, "not-base64!!") {
		t.Fatal("非法 base64 应验签失败")
	}
	if Verify(nil, msg, sig) {
		t.Fatal("nil 公钥应验签失败")
	}
	if _, err := Sign(nil, msg); err == nil {
		t.Fatal("nil 私钥签名应返回错误")
	}
}

func TestSignVerifyCustomUID(t *testing.T) {
	priv := mustKey(t)
	msg := []byte("payload")
	t.Setenv(EnvUID, "SP-UID-001")

	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatalf("Sign 返回错误: %v", err)
	}
	if !Verify(&priv.PublicKey, msg, sig) {
		t.Fatal("同一 UID 下验签应通过")
	}

	t.Setenv(EnvUID, "")
	if Verify(&priv.PublicKey, msg, sig) {
		t.Fatal("UID 变化后验签应失败")
	}
}

func TestLoadPrivateKeyFromEnvFormats(t *testing.T) {
	priv := mustKey(t)
	raw := rawKey(t, priv)
	der, err := pkcs8.MarshalPrivateKey(priv, nil, nil)
	if err != nil {
		t.Fatalf("PKCS#8 序列化失败: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if pemBytes == nil {
		t.Fatal("PEM 编码失败")
	}

	cases := []struct {
		name  string
		value string
	}{
		{name: "hex", value: hex.EncodeToString(raw)},
		{name: "base64", value: base64.StdEncoding.EncodeToString(raw)},
		{name: "pem_pkcs8", value: string(pemBytes)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(EnvPrivateKeyFile, "")
			t.Setenv(EnvPrivateKey, tc.value)
			got, err := LoadPrivateKeyFromEnv()
			if err != nil {
				t.Fatalf("LoadPrivateKeyFromEnv 返回错误: %v", err)
			}
			if !got.Equal(priv) {
				t.Fatal("加载的私钥与原始私钥不一致")
			}
		})
	}
}

func TestLoadPrivateKeyFromEnvFile(t *testing.T) {
	priv := mustKey(t)
	path := filepath.Join(t.TempDir(), "sm2.key")
	if err := os.WriteFile(path, []byte(hex.EncodeToString(rawKey(t, priv))), 0o600); err != nil {
		t.Fatalf("写入私钥文件失败: %v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("设置私钥文件权限失败: %v", err)
	}

	t.Setenv(EnvPrivateKey, "")
	t.Setenv(EnvPrivateKeyFile, path)
	got, err := LoadPrivateKeyFromEnv()
	if err != nil {
		t.Fatalf("从 KEY_FILE 加载失败: %v", err)
	}
	if !got.Equal(priv) {
		t.Fatal("KEY_FILE 加载的私钥与原始私钥不一致")
	}
}

func TestLoadPrivateKeyEnvTakesPrecedence(t *testing.T) {
	priv := mustKey(t)
	t.Setenv(EnvPrivateKey, hex.EncodeToString(rawKey(t, priv)))
	t.Setenv(EnvPrivateKeyFile, filepath.Join(t.TempDir(), "missing.key"))

	got, err := LoadPrivateKeyFromEnv()
	if err != nil {
		t.Fatalf("KEY 应优先于 KEY_FILE: %v", err)
	}
	if !got.Equal(priv) {
		t.Fatal("加载的私钥与原始私钥不一致")
	}
}

func TestLoadPrivateKeyFromEnvFileRejectsLaxPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 无 POSIX 权限位，跳过 0600 校验")
	}
	priv := mustKey(t)
	path := filepath.Join(t.TempDir(), "sm2.key")
	if err := os.WriteFile(path, []byte(hex.EncodeToString(rawKey(t, priv))), 0o644); err != nil {
		t.Fatalf("写入私钥文件失败: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("设置私钥文件权限失败: %v", err)
	}

	t.Setenv(EnvPrivateKey, "")
	t.Setenv(EnvPrivateKeyFile, path)
	if _, err := LoadPrivateKeyFromEnv(); err == nil {
		t.Fatal("权限非 0600 应返回错误")
	}
}

func TestLoadPrivateKeyNotConfigured(t *testing.T) {
	t.Setenv(EnvPrivateKey, "")
	t.Setenv(EnvPrivateKeyFile, "")
	if _, err := LoadPrivateKeyFromEnv(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("应返回 ErrNotConfigured，实际 %v", err)
	}
}

func TestLoadPrivateKeyInvalidFormat(t *testing.T) {
	t.Setenv(EnvPrivateKeyFile, "")
	t.Setenv(EnvPrivateKey, "not-a-valid-private-key")
	if _, err := LoadPrivateKeyFromEnv(); err == nil || errors.Is(err, ErrNotConfigured) {
		t.Fatalf("非法私钥应返回格式错误，实际 %v", err)
	}
}

func TestLoadPrivateKeyFileMissing(t *testing.T) {
	t.Setenv(EnvPrivateKey, "")
	t.Setenv(EnvPrivateKeyFile, filepath.Join(t.TempDir(), "missing.key"))
	if _, err := LoadPrivateKeyFromEnv(); err == nil {
		t.Fatal("私钥文件不存在应返回错误")
	}
}
