-- 业务表 report_template（官方表样报表：表样模板的列定义 columns_json 与取数字段映射 mapping_json）。
-- 迁移里只建表，不写数据。表样内容（真实列与取数口径）待甲方提供，机制先落地。
CREATE TABLE "report_template" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "code" VARCHAR(128) NOT NULL DEFAULT '',
  "report_kind" VARCHAR(64) NOT NULL DEFAULT '',
  "period_scope" VARCHAR(64) NOT NULL DEFAULT '',
  "version" VARCHAR(64) NOT NULL DEFAULT '',
  "columns_json" CLOB,
  "mapping_json" CLOB,
  "enabled" TINYINT NOT NULL DEFAULT 0,
  "remark" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX "uk_report_template_code" ON "report_template" ("tenant_id", "code");
CREATE INDEX "idx_report_template_tenant" ON "report_template" ("tenant_id", "report_kind");