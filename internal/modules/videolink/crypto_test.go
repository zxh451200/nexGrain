package videolink

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/secret"
	"nextgrain--git/pkg/idgen"
)

// withTestSecret 注入固定的静态加密主密钥，测试结束后恢复全局 Cipher。
func withTestSecret(t *testing.T) {
	t.Helper()
	prev := secret.Default()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	c, err := secret.New(key)
	if err != nil {
		t.Fatal(err)
	}
	secret.SetDefault(c)
	t.Cleanup(func() { secret.SetDefault(prev) })
}

func TestEncryptPassword(t *testing.T) {
	t.Run("空密码原样返回", func(t *testing.T) {
		got, err := encryptPassword("")
		if err != nil || got != "" {
			t.Fatalf("got=%q err=%v", got, err)
		}
	})

	t.Run("未初始化主密钥时保持明文", func(t *testing.T) {
		prev := secret.Default()
		secret.SetDefault(nil)
		t.Cleanup(func() { secret.SetDefault(prev) })
		got, err := encryptPassword("pw")
		if err != nil || got != "pw" {
			t.Fatalf("got=%q err=%v", got, err)
		}
	})

	t.Run("已加密的值幂等", func(t *testing.T) {
		withTestSecret(t)
		enc, err := encryptPassword("pw")
		if err != nil {
			t.Fatal(err)
		}
		again, err := encryptPassword(enc)
		if err != nil || again != enc {
			t.Fatalf("二次加密不应改变密文: got=%q err=%v", again, err)
		}
	})

	t.Run("加密后带前缀且可解密", func(t *testing.T) {
		withTestSecret(t)
		enc, err := encryptPassword("s3cret!")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(enc, secret.Prefix) || strings.Contains(enc, "s3cret!") {
			t.Fatalf("密文不符: %q", enc)
		}
		plain, err := decryptPassword(enc)
		if err != nil || plain != "s3cret!" {
			t.Fatalf("plain=%q err=%v", plain, err)
		}
		other, err := encryptPassword("s3cret!")
		if err != nil {
			t.Fatal(err)
		}
		if other == enc {
			t.Fatal("同一明文两次加密应因随机 nonce 不同")
		}
	})
}

func TestDecryptPassword(t *testing.T) {
	t.Run("存量明文原样返回", func(t *testing.T) {
		got, err := decryptPassword("legacy-pw")
		if err != nil || got != "legacy-pw" {
			t.Fatalf("got=%q err=%v", got, err)
		}
	})

	t.Run("空值返回空", func(t *testing.T) {
		got, err := decryptPassword("")
		if err != nil || got != "" {
			t.Fatalf("got=%q err=%v", got, err)
		}
	})

	t.Run("密文被篡改报错", func(t *testing.T) {
		withTestSecret(t)
		enc, err := encryptPassword("pw")
		if err != nil {
			t.Fatal(err)
		}
		bad := enc[:len(enc)-2] + "AA"
		if _, err := decryptPassword(bad); err == nil {
			t.Fatal("篡改后的密文应解密失败")
		}
	})

	t.Run("主密钥缺失时报错", func(t *testing.T) {
		withTestSecret(t)
		enc, err := encryptPassword("pw")
		if err != nil {
			t.Fatal(err)
		}
		secret.SetDefault(nil)
		if _, err := decryptPassword(enc); err == nil || !strings.Contains(err.Error(), "解密失败") {
			t.Fatalf("期望解密失败，实际 %v", err)
		}
	})
}

func TestPrepareSaveEncryptsPassword(t *testing.T) {
	withTestSecret(t)
	s := &Service{}
	m := &Videolink{DevicePassword: "pw-1"}
	if err := s.prepareSave(m); err != nil {
		t.Fatal(err)
	}
	if !secret.IsEncrypted(m.DevicePassword) {
		t.Fatalf("落库前应加密: %q", m.DevicePassword)
	}
	if plain, err := decryptPassword(m.DevicePassword); err != nil || plain != "pw-1" {
		t.Fatalf("plain=%q err=%v", plain, err)
	}
	// 二次 prepareSave（例如探测写回）不得改变密文。
	kept := m.DevicePassword
	if err := s.prepareSave(m); err != nil {
		t.Fatal(err)
	}
	if m.DevicePassword != kept {
		t.Fatalf("密文被二次加密: %q -> %q", kept, m.DevicePassword)
	}
}

// TestProbeDecryptsEncryptedPassword 覆盖「密文行 → 探测成功」的正常路径；
// 解密确实被调用由 TestProbeFailsWhenKeyMissing 反证（去掉解密调用时该用例会变绿而失败）。
func TestProbeDecryptsEncryptedPassword(t *testing.T) {
	withTestSecret(t)
	enc, err := encryptPassword("pw")
	if err != nil {
		t.Fatal(err)
	}
	mp := newVLMockPlatform(t, vlMockOK, vlAllOnCatalog(), nil)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).
		WillReturnRows(vlConnRows(7, "127.0.0.1", mp.port, "34020000001320000001", "34020000001320000001", enc))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Probe(context.Background(), idgen.ID(7))
	if err != nil {
		t.Fatalf("Probe 出错: %v", err)
	}
	if v == nil || v.Status != "normal" || v.ChannelTotal != 3 {
		t.Fatalf("探测结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestProbeFailsWhenKeyMissing 密文在主密钥缺失时不得按明文发出：探测判失败并写明原因（非严格模式仍回写记录）。
func TestProbeFailsWhenKeyMissing(t *testing.T) {
	withTestSecret(t)
	enc, err := encryptPassword("pw")
	if err != nil {
		t.Fatal(err)
	}
	secret.SetDefault(nil)
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).
		WillReturnRows(vlConnRows(7, "127.0.0.1", 5060, "34020000001320000001", "34020000001320000001", enc))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Probe(context.Background(), idgen.ID(7))
	if err != nil {
		t.Fatalf("非严格模式应返回视图而不是错误: %v", err)
	}
	if v == nil || v.Status != "failed" || !strings.Contains(v.LastProbeMessage, "解密失败") {
		t.Fatalf("期望解密失败状态，实际 %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
