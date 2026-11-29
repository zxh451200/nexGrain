package edoc

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"nextgrain--git/core/database"
)

// SealRow 是一条单证留痕记录，按（module, docKey）串成防篡改链，落表 biz_doc_seal。
type SealRow struct {
	database.TenantModel
	Module      string `gorm:"column:module"`
	DocKey      string `gorm:"column:doc_key"`
	Version     int    `gorm:"column:version"`
	ContentHash string `gorm:"column:content_hash"`
	PrevHash    string `gorm:"column:prev_hash"`
	HashAlg     string `gorm:"column:hash_alg"`
	SigAlg      string `gorm:"column:sig_alg"`
	Signature   string `gorm:"column:signature"`
	SignerFP    string `gorm:"column:signer_fp"`
}

// TableName 与迁移 migrations/business/*/018_doc_seal.sql 对应。
func (SealRow) TableName() string { return "biz_doc_seal" }

// Append 取该单证上一版本，生成并落库新版本，返回新 Seal。任一版本被改动都会断链。
func Append(ctx context.Context, db *gorm.DB, module, docKey string, data []byte, h Hasher) (Seal, error) {
	alg := AlgorithmFromEnv()
	if h != nil {
		alg = Algorithm{Name: "custom", Hash: h}
	}
	return AppendAlg(ctx, db, module, docKey, data, alg)
}

// AppendAlg 与 Append 相同，但显式指定摘要算法；算法名随版本落库（hash_alg 列）。
func AppendAlg(ctx context.Context, db *gorm.DB, module, docKey string, data []byte, alg Algorithm) (Seal, error) {
	var last SealRow
	err := db.WithContext(ctx).Where("module = ? AND doc_key = ?", module, docKey).Order("version DESC").First(&last).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return Seal{}, err
	}
	var prev *Seal
	if err == nil {
		prev = &Seal{Hash: last.ContentHash, Prev: last.PrevHash, Version: last.Version}
	}
	s := NextAlg(prev, data, alg)
	row := SealRow{Module: module, DocKey: docKey, Version: s.Version, ContentHash: s.Hash, PrevHash: s.Prev, HashAlg: s.Alg}
	signer, err := SignerFromEnv()
	if err != nil {
		return Seal{}, err
	}
	if signer != nil {
		sig, err := signer.Sign(SignMessage(module, docKey, s.Version, s.Alg, s.Hash, s.Prev))
		if err != nil {
			return Seal{}, err
		}
		s.SigAlg, s.Signature = signer.Alg, sig
		row.SigAlg, row.Signature, row.SignerFP = signer.Alg, sig, signer.Fingerprint
	}
	if err := db.WithContext(ctx).Create(&row).Error; err != nil {
		return Seal{}, err
	}
	return s, nil
}
