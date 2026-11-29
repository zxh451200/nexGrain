-- 业务表 biz_doc_seal（电子单证留痕哈希链）。迁移里只建表，不写数据。
CREATE TABLE "biz_doc_seal" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "module" VARCHAR(64) NOT NULL DEFAULT '',
  "doc_key" VARCHAR(128) NOT NULL DEFAULT '',
  "version" INT NOT NULL DEFAULT 0,
  "content_hash" VARCHAR(128) NOT NULL DEFAULT '',
  "prev_hash" VARCHAR(128) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_biz_doc_seal_tenant" ON "biz_doc_seal" ("tenant_id", "module", "doc_key");
