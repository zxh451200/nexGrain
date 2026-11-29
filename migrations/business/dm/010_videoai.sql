-- 业务表 videoai（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "videoai" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "channel" VARCHAR(255) NOT NULL DEFAULT '',
  "behavior" VARCHAR(255) NOT NULL DEFAULT '',
  "level" VARCHAR(255) NOT NULL DEFAULT '',
  "occurred_at" TIMESTAMP(3) NULL,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_videoai_tenant" ON "videoai" ("tenant_id");
