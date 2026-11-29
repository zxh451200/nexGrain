package edoc

import (
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/emmansun/gmsm/sm2"
	"gorm.io/gorm"

	"nextgrain--git/internal/x/gm"
)

// 本文件覆盖单证签名（F5 残余项）：开关解析、SM2 签发 / 验签、消息绑定、落库签名。

func clearSignEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{EnvSign, EnvSM2Key, EnvSM2KeyFile, EnvSM2Pub, EnvSM2PubFile, gm.EnvPrivateKey, gm.EnvPrivateKeyFile, gm.EnvUID} {
		t.Setenv(k, "")
	}
}

func testSM2KeyHex(t *testing.T) string {
	t.Helper()
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 SM2 密钥失败: %v", err)
	}
	return hex.EncodeToString(priv.D.FillBytes(make([]byte, 32)))
}

func TestSignerFromEnvDisabled(t *testing.T) {
	clearSignEnv(t)
	for _, v := range []string{"", "off", "none", "0", "false"} {
		t.Setenv(EnvSign, v)
		signer, err := SignerFromEnv()
		if err != nil || signer != nil {
			t.Fatalf("开关 %q 应关闭签名: signer=%v err=%v", v, signer, err)
		}
	}
}

func TestSignerFromEnvUnsupported(t *testing.T) {
	clearSignEnv(t)
	t.Setenv(EnvSign, "rsa")
	if _, err := SignerFromEnv(); err == nil {
		t.Fatal("不支持的算法应报错")
	}
}

func TestSignerFromEnvMissingKey(t *testing.T) {
	clearSignEnv(t)
	t.Setenv(EnvSign, "sm2")
	if _, err := SignerFromEnv(); err == nil {
		t.Fatal("开启签名但无密钥应报错（避免静默落一条未签名记录）")
	}
}

func TestSM2SignAndVerify(t *testing.T) {
	clearSignEnv(t)
	t.Setenv(EnvSign, "sm2")
	t.Setenv(EnvSM2Key, testSM2KeyHex(t))

	signer, err := SignerFromEnv()
	if err != nil {
		t.Fatalf("SignerFromEnv: %v", err)
	}
	if signer == nil || !signer.Signing() || signer.Alg != SignAlgSM2 || signer.Label != "SM2" {
		t.Fatalf("签名器异常: %+v", signer)
	}
	if len(signer.Fingerprint) != 64 {
		t.Fatalf("公钥指纹应为 64 位 SM3 十六进制，实际 %q", signer.Fingerprint)
	}
	msg := SignMessage("quality", "1", 2, "sm3", "hash2", "hash1")
	sig, err := signer.Sign(msg)
	if err != nil || sig == "" {
		t.Fatalf("签名失败: sig=%q err=%v", sig, err)
	}
	verifier := VerifierFromEnv()
	if verifier == nil || !verifier.Verify(msg, sig) {
		t.Fatal("同密钥验签应通过")
	}
	if verifier.Verify([]byte("tampered"), sig) {
		t.Fatal("篡改消息验签应失败")
	}
	if verifier.Verify(msg, "") {
		t.Fatal("空签名应失败")
	}
}

func TestVerifierFromEnvNilWithoutKey(t *testing.T) {
	clearSignEnv(t)
	if v := VerifierFromEnv(); v != nil {
		t.Fatalf("未配置密钥时应返回 nil（台账显示未校验），实际 %+v", v)
	}
}

func TestVerifierFromPublicKeyEnv(t *testing.T) {
	clearSignEnv(t)
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 SM2 密钥失败: %v", err)
	}
	pub := hex.EncodeToString(gm.PublicKeyBytes(&priv.PublicKey))
	t.Setenv(EnvSM2Pub, pub)
	msg := SignMessage("pesticide", "9", 1, "sha256", "h", "")
	sig, err := gm.Sign(priv, msg)
	if err != nil {
		t.Fatalf("gm.Sign: %v", err)
	}
	verifier := VerifierFromEnv()
	if verifier == nil || !verifier.Verify(msg, sig) {
		t.Fatal("公钥环境变量应能验签")
	}
}

func TestSignMessageBindsEveryField(t *testing.T) {
	base := string(SignMessage("quality", "1", 1, "sha256", "h", ""))
	cases := []string{
		string(SignMessage("pesticide", "1", 1, "sha256", "h", "")),
		string(SignMessage("quality", "2", 1, "sha256", "h", "")),
		string(SignMessage("quality", "1", 2, "sha256", "h", "")),
		string(SignMessage("quality", "1", 1, "sm3", "h", "")),
		string(SignMessage("quality", "1", 1, "sha256", "x", "")),
		string(SignMessage("quality", "1", 1, "sha256", "h", "p")),
	}
	for i, c := range cases {
		if c == base {
			t.Fatalf("第 %d 个字段未绑定到签名消息", i)
		}
	}
}

func TestAppendSignsWhenEnabled(t *testing.T) {
	clearSignEnv(t)
	t.Setenv(EnvSign, "sm2")
	t.Setenv(EnvSM2Key, testSM2KeyHex(t))
	initEdocIDGen(t)
	db, mock := newEdocMockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `biz_doc_seal`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `biz_doc_seal`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	s, err := Append(edocCtx(), db, "quality", "1", []byte("v1"), nil)
	if err != nil {
		t.Fatalf("Append 出错: %v", err)
	}
	if s.SigAlg != SignAlgSM2 || s.Signature == "" {
		t.Fatalf("开启签名后应落签名: %+v", s)
	}
	verifier := VerifierFromEnv()
	if verifier == nil || !verifier.Verify(SignMessage("quality", "1", s.Version, s.Alg, s.Hash, s.Prev), s.Signature) {
		t.Fatal("落库签名验签应通过")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
