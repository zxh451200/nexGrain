-- videolink 增加 GB/T 28181 信令探测所需的接入配置与结果列（迁移只增不改；信令由用户区自研，见 docs-biz/17）。
-- 平台 IP / 端口、平台编码、设备编码 / 账号 / 密码用于发起 REGISTER + Keepalive + Catalog；
-- channel_total / channel_online / last_probe_* 为最近一次探测结果。仅信令，不含媒体转发。
-- 达梦：每列一条 ALTER（不合并多 ADD COLUMN），标识符双引号小写，与 gorm-dameng 的 QuoteTo 一致。
ALTER TABLE "videolink" ADD COLUMN "platform_ip" VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE "videolink" ADD COLUMN "platform_port" INT NOT NULL DEFAULT 0;
ALTER TABLE "videolink" ADD COLUMN "platform_id" VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE "videolink" ADD COLUMN "device_id" VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE "videolink" ADD COLUMN "device_user" VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE "videolink" ADD COLUMN "device_password" VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE "videolink" ADD COLUMN "channel_total" INT NOT NULL DEFAULT 0;
ALTER TABLE "videolink" ADD COLUMN "channel_online" INT NOT NULL DEFAULT 0;
ALTER TABLE "videolink" ADD COLUMN "last_probe_at" TIMESTAMP(3) NULL;
ALTER TABLE "videolink" ADD COLUMN "last_probe_message" VARCHAR(255) NOT NULL DEFAULT '';
