-- 业务表 biz_wf_def / biz_wf_inst（BPMN 子集审批引擎的流程定义与实例快照）。迁移里只建表，不写数据。
CREATE TABLE "biz_wf_def" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "def_key" VARCHAR(64) NOT NULL DEFAULT '',
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(32) NOT NULL DEFAULT '',
  "version" INT NOT NULL DEFAULT 0,
  "definition" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_biz_wf_def_tenant" ON "biz_wf_def" ("tenant_id", "def_key");

CREATE TABLE "biz_wf_inst" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "def_id" BIGINT NOT NULL DEFAULT 0,
  "def_key" VARCHAR(64) NOT NULL DEFAULT '',
  "title" VARCHAR(255) NOT NULL DEFAULT '',
  "biz_type" VARCHAR(255) NOT NULL DEFAULT '',
  "business_key" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(32) NOT NULL DEFAULT '',
  "state_json" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_biz_wf_inst_tenant" ON "biz_wf_inst" ("tenant_id", "status", "def_key");
CREATE INDEX "idx_biz_wf_inst_def" ON "biz_wf_inst" ("tenant_id", "def_id");
