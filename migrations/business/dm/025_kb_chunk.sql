-- 业务表 kb_chunk：知识库文档切分后的片段（检索的最小单位）。迁移里只建表，不写数据。
CREATE TABLE "kb_chunk" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "doc_id" BIGINT NOT NULL,
  "seq" INT NOT NULL DEFAULT 0,
  "content" CLOB,
  "tokens" INT NOT NULL DEFAULT 0,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_kb_chunk_tenant" ON "kb_chunk" ("tenant_id");
CREATE INDEX "idx_kb_chunk_doc" ON "kb_chunk" ("tenant_id", "doc_id");