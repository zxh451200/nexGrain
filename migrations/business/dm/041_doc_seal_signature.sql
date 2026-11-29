-- 单证留痕新增签名列：sig_alg 为空表示该版本未签名（迁移只增不改，不写数据）。
ALTER TABLE "biz_doc_seal" ADD COLUMN "sig_alg" VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE "biz_doc_seal" ADD COLUMN "signature" VARCHAR(512) NOT NULL DEFAULT '';
ALTER TABLE "biz_doc_seal" ADD COLUMN "signer_fp" VARCHAR(64) NOT NULL DEFAULT '';
