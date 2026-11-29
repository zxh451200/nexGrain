package regreport

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/emmansun/gmsm/sm2"

	"nextgrain--git/internal/x/gm"
)

// clearSignerEnv 清空 SM2 与签名器相关环境变量（测试结束自动恢复）。
func clearSignerEnv(t *testing.T) {
	t.Helper()
	t.Setenv(gm.EnvPrivateKey, "")
	t.Setenv(gm.EnvPrivateKeyFile, "")
	t.Setenv(gm.EnvUID, "")
	t.Setenv("NEXADMIN_REGPREPORT_SIGNER", "")
}

// TestSM2SignerUnconfigured 未配置私钥时保持既有语义：返回 ErrSignerUnsupported。
func TestSM2SignerUnconfigured(t *testing.T) {
	clearSignerEnv(t)
	at := time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)
	if _, err := (SM2Signer{}).Sign("370000", at); !errors.Is(err, ErrSignerUnsupported) {
		t.Fatalf("未配置时应返回 ErrSignerUnsupported，实际 %v", err)
	}
	if (SM2Signer{}).Name() != "sm2" {
		t.Fatal("SM2Signer.Name 应为 sm2")
	}
}

// TestSM2SignerConfigured 配置私钥后签名可用 gm.Verify 验过，且签名内容为 uid_日期。
func TestSM2SignerConfigured(t *testing.T) {
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 SM2 密钥失败: %v", err)
	}
	clearSignerEnv(t)
	t.Setenv(gm.EnvPrivateKey, hex.EncodeToString(priv.D.FillBytes(make([]byte, 32))))

	at := time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)
	token, err := (SM2Signer{}).Sign("370000", at)
	if err != nil {
		t.Fatalf("SM2Signer.Sign 返回错误: %v", err)
	}
	if _, err := base64.StdEncoding.DecodeString(token); err != nil {
		t.Fatalf("token 不是合法 base64: %v", err)
	}
	if !gm.Verify(&priv.PublicKey, []byte("370000_2026-10-23"), token) {
		t.Fatal("对 uid_yyyy-MM-dd 的签名验签失败")
	}
	if gm.Verify(&priv.PublicKey, []byte("370000_2026-10-24"), token) {
		t.Fatal("日期不同时验签不应通过")
	}
}

// TestSM2SignerInvalidKey 已配置但私钥非法时返回具体错误，而不是 ErrSignerUnsupported。
func TestSM2SignerInvalidKey(t *testing.T) {
	clearSignerEnv(t)
	t.Setenv(gm.EnvPrivateKey, "not-a-valid-private-key")
	at := time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)
	_, err := (SM2Signer{}).Sign("370000", at)
	if err == nil || errors.Is(err, ErrSignerUnsupported) {
		t.Fatalf("非法私钥应返回具体错误，实际 %v", err)
	}
}

// TestNewServiceSignerFromEnv NewService 按 NEXADMIN_REGPREPORT_SIGNER 选择签名器。
func TestNewServiceSignerFromEnv(t *testing.T) {
	cases := []struct {
		name  string
		env   string
		wants string
	}{
		{name: "unset", env: "", wants: "plain"},
		{name: "plain", env: "plain", wants: "plain"},
		{name: "sm2", env: "sm2", wants: "sm2"},
		{name: "sm2_trimmed", env: " SM2 ", wants: "sm2"},
		{name: "unknown_falls_back", env: "rsa", wants: "plain"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NEXADMIN_REGPREPORT_SIGNER", tc.env)
			if got := NewService(nil).signer.Name(); got != tc.wants {
				t.Fatalf("signer=%s，应为 %s", got, tc.wants)
			}
		})
	}
}

// TestNewServiceWithSignerStillOverrides 环境变量选择后，WithSigner 仍可覆盖且 nil 保持原值。
func TestNewServiceWithSignerStillOverrides(t *testing.T) {
	t.Setenv("NEXADMIN_REGPREPORT_SIGNER", "sm2")
	svc := NewService(nil)
	if svc.signer.Name() != "sm2" {
		t.Fatalf("默认应为 sm2，实际 %s", svc.signer.Name())
	}
	svc.WithSigner(PlainSigner{})
	if svc.signer.Name() != "plain" {
		t.Fatal("WithSigner 应覆盖环境变量选择")
	}
	svc.WithSigner(nil)
	if svc.signer.Name() != "plain" {
		t.Fatal("WithSigner(nil) 应保持原值")
	}
}
