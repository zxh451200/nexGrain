-- 单证留痕新增摘要算法列：旧版本按默认值 sha256 解释（迁移只增不改，不写数据）。
ALTER TABLE "biz_doc_seal" ADD COLUMN "hash_alg" VARCHAR(16) NOT NULL DEFAULT 'sha256';
