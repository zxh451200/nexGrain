-- 业务表 door（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "door" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "door_no" VARCHAR(255) NOT NULL DEFAULT '',
  "event_type" VARCHAR(255) NOT NULL DEFAULT '',
  "occurred_at" TIMESTAMP(3) NULL,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_door_tenant" ON "door" ("tenant_id");
