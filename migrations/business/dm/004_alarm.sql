-- 业务表 alarm（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "alarm" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "rule_name" VARCHAR(255) NOT NULL DEFAULT '',
  "level" VARCHAR(255) NOT NULL DEFAULT '',
  "metric" VARCHAR(255) NOT NULL DEFAULT '',
  "threshold" DOUBLE NOT NULL DEFAULT 0,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_alarm_tenant" ON "alarm" ("tenant_id");
