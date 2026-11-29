-- 业务表 regreport（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "regreport" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "report_type" VARCHAR(255) NOT NULL DEFAULT '',
  "period" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "sent_at" TIMESTAMP(3) NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_regreport_tenant" ON "regreport" ("tenant_id");
