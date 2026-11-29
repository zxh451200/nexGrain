-- 业务表 videolink（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "videolink" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "platform" VARCHAR(255) NOT NULL DEFAULT '',
  "channel_no" VARCHAR(255) NOT NULL DEFAULT '',
  "online_rate" DOUBLE NOT NULL DEFAULT 0,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_videolink_tenant" ON "videolink" ("tenant_id");
