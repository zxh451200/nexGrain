-- 业务表 calib（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "calib" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "kind" VARCHAR(255) NOT NULL DEFAULT '',
  "device_code" VARCHAR(255) NOT NULL DEFAULT '',
  "check_date" DATE NULL,
  "next_due" DATE NULL,
  "result" VARCHAR(255) NOT NULL DEFAULT '',
  "remark" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_calib_tenant" ON "calib" ("tenant_id");
