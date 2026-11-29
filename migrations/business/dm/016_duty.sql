-- 业务表 duty（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "duty" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "shift" VARCHAR(255) NOT NULL DEFAULT '',
  "keeper" VARCHAR(255) NOT NULL DEFAULT '',
  "handover_at" TIMESTAMP(3) NULL,
  "note" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_duty_tenant" ON "duty" ("tenant_id");
