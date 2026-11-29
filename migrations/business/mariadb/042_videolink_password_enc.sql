-- 设备密码列加宽以容纳静态加密密文（enc:v1: + base64(nonce||ciphertext)）；存量明文不做回填（迁移只增不改，不写数据）。
ALTER TABLE videolink MODIFY COLUMN device_password VARCHAR(1024) NOT NULL DEFAULT '';
