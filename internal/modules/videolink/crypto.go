package videolink

import (
	"fmt"

	"nextgrain--git/core/secret"
)

// 设备密码是写敏感字段：落库前用框架静态加密（core/secret，AES-256-GCM）转为 enc:v1: 密文，
// 发起信令时再解密。没有前缀的存量明文原样可用，下次保存会自动升级为密文。
// 主密钥由框架启动时初始化（NEXADMIN_SECRET_KEY 或 data/secret.key），丢失即无法恢复。

// encryptPassword 加密待落库的密码；空值与已是密文的值原样返回（幂等）。
func encryptPassword(pwd string) (string, error) {
	if pwd == "" || secret.IsEncrypted(pwd) {
		return pwd, nil
	}
	if secret.Default() == nil {
		// 未初始化（单测 / 嵌入式）：保持明文，与存量行为一致；服务启动时框架必定已初始化。
		return pwd, nil
	}
	enc, err := secret.Encrypt(pwd)
	if err != nil {
		return "", fmt.Errorf("videolink: 设备密码加密失败: %w", err)
	}
	return enc, nil
}

// decryptPassword 解密库里的密码；存量明文原样返回，密文在主密钥缺失或不匹配时报错。
func decryptPassword(s string) (string, error) {
	if !secret.IsEncrypted(s) {
		return s, nil
	}
	plain, err := secret.Decrypt(s)
	if err != nil {
		return "", fmt.Errorf("videolink: 设备密码解密失败（主密钥缺失或不匹配）: %w", err)
	}
	return plain, nil
}

// prepareSave 在写库前把待存密码加密；已在库中的密文不会被二次加密。
func (s *Service) prepareSave(m *Videolink) error {
	enc, err := encryptPassword(m.DevicePassword)
	if err != nil {
		return err
	}
	m.DevicePassword = enc
	return nil
}
