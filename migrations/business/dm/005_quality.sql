-- 业务表 quality（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "quality" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "sample_no" VARCHAR(255) NOT NULL DEFAULT '',
  "grain_type" VARCHAR(255) NOT NULL DEFAULT '',
  "moisture" DOUBLE NOT NULL DEFAULT 0,
  "grade" VARCHAR(255) NOT NULL DEFAULT '',
  "result" VARCHAR(255) NOT NULL DEFAULT '',
  "sampled_at" DATE NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_quality_tenant" ON "quality" ("tenant_id");
