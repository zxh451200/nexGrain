// Package kb 是「领域知识库智能体」：文档台账 + 切片检索 + AI 问答。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package kb

import (
	"nextgrain--git/core/database"
	"nextgrain--git/pkg/idgen"
)

// Kb 对应表 kb：一篇知识文档。
type Kb struct {
	database.TenantModel
	Title    string `gorm:"column:title"`
	Category string `gorm:"column:category"`
	Content  string `gorm:"column:content"`
	Tags     string `gorm:"column:tags"`
	Status   string `gorm:"column:status"`
}

func (Kb) TableName() string { return "kb" }

// KbChunk 对应表 kb_chunk：文档切分后的片段，是检索的最小单位。
// doc_id 指向 kb.id；seq 是片段在文档内的顺序（从 0 开始）；tokens 记片段字符数（近似 token）。
type KbChunk struct {
	database.TenantModel
	DocID   idgen.ID `gorm:"column:doc_id;index"`
	Seq     int      `gorm:"column:seq"`
	Content string   `gorm:"column:content"`
	Tokens  int      `gorm:"column:tokens"`
}

func (KbChunk) TableName() string { return "kb_chunk" }
