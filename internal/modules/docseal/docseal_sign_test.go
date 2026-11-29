package docseal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/emmansun/gmsm/sm2"

	xedoc "nextgrain--git/internal/x/edoc"
	"nextgrain--git/internal/x/gm"
)

// 本文件覆盖单证签名的台账 / 链视图状态：未签名、有效、无效、未校验（缺少公钥）。

func clearDocSignEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{xedoc.EnvSign, xedoc.EnvSM2Key, xedoc.EnvSM2KeyFile, xedoc.EnvSM2Pub, xedoc.EnvSM2PubFile, gm.EnvPrivateKey, gm.EnvPrivateKeyFile, gm.EnvUID} {
		t.Setenv(k, "")
	}
}

// signedSealRows 构造 quality/1 两版，签名与消息一致；tamper 为 true 时改写签名字节。
func signedSealRows(t *testing.T, priv *sm2.PrivateKey, tamper bool) *sqlmock.Rows {
	t.Helper()
	rows := sqlmock.NewRows([]string{"id", "module", "doc_key", "version", "content_hash", "prev_hash", "hash_alg", "sig_alg", "signature", "signer_fp", "created_at", "updated_at"})
	prev := ""
	for i, h := range []string{"h1", "h2"} {
		msg := xedoc.SignMessage("quality", "1", i+1, "sha256", h, prev)
		sig, err := gm.Sign(priv, msg)
		if err != nil {
			t.Fatalf("gm.Sign: %v", err)
		}
		if tamper {
			sig = "AAAA" + sig[4:]
		}
		rows.AddRow(int64(i+1), "quality", "1", i+1, h, prev, "sha256", "sm2", sig, "fp", sealT0, sealT0)
		prev = h
	}
	return rows
}

func TestChainSignatureStates(t *testing.T) {
	cases := []struct {
		name      string
		tamper    bool
		withKey   bool
		wantState string
		wantSign  int
	}{
		{name: "有效", withKey: true, wantState: SigValid, wantSign: 2},
		{name: "无效", withKey: true, tamper: true, wantState: SigInvalid, wantSign: 2},
		{name: "缺少公钥", wantState: SigUnverified, wantSign: 2},
	}
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 SM2 密钥失败: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearDocSignEnv(t)
			if tc.withKey {
				t.Setenv(xedoc.EnvSM2Pub, hex.EncodeToString(gm.PublicKeyBytes(&priv.PublicKey)))
			}
			db, mock := newMockDB(t)
			mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(signedSealRows(t, priv, tc.tamper))
			view, err := NewService(db).Chain(context.Background(), "quality", "1")
			if err != nil {
				t.Fatalf("Chain 报错: %v", err)
			}
			if view.SigState != tc.wantState || view.SignedCount != tc.wantSign {
				t.Fatalf("链签名状态异常: state=%q signed=%d", view.SigState, view.SignedCount)
			}
			for _, v := range view.Versions {
				if v.SigAlg != "SM2" || v.Signature == "" || v.SigState != tc.wantState {
					t.Fatalf("版本签名字段异常: %+v", v)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestListSignatureStateOfHead(t *testing.T) {
	clearDocSignEnv(t)
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 SM2 密钥失败: %v", err)
	}
	t.Setenv(xedoc.EnvSM2Pub, hex.EncodeToString(gm.PublicKeyBytes(&priv.PublicKey)))
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(signedSealRows(t, priv, false))
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 报错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].SigAlg != "SM2" || list[0].SigState != SigValid {
		t.Fatalf("台账链头签名状态异常: %+v", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestUnsignedRowsStateNone(t *testing.T) {
	clearDocSignEnv(t)
	db, mock := newMockDB(t)
	mock.ExpectQuery("FROM `biz_doc_seal`").WillReturnRows(qualityRows())
	view, err := NewService(db).Chain(context.Background(), "quality", "1")
	if err != nil {
		t.Fatalf("Chain 报错: %v", err)
	}
	if view.SigState != SigNone || view.SignedCount != 0 {
		t.Fatalf("未签名链状态异常: state=%q signed=%d", view.SigState, view.SignedCount)
	}
	for _, v := range view.Versions {
		if v.SigState != SigNone || v.SigAlg != "" || v.Signature != "" {
			t.Fatalf("未签名版本字段异常: %+v", v)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestOverallSigStatePartial(t *testing.T) {
	if st, n := overallSigState([]string{SigValid, SigNone}); st != SigPartial || n != 1 {
		t.Fatalf("部分签名: state=%q signed=%d", st, n)
	}
	if st, _ := overallSigState([]string{SigValid, SigNone, SigValid}); st != SigPartial {
		t.Fatalf("部分签名（多版本）: state=%q", st)
	}
	if st, _ := overallSigState(nil); st != SigNone {
		t.Fatalf("空链: state=%q", st)
	}
	if st, _ := overallSigState([]string{SigValid, SigInvalid}); st != SigInvalid {
		t.Fatalf("含无效应优先判无效: state=%q", st)
	}
}
