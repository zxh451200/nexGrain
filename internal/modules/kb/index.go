package kb

import (
	"context"

	"nextgrain--git/pkg/idgen"
)

// indexDoc 把一篇文档切分后写入 kb_chunk（不清理旧片段，由调用方负责）。
func (s *Service) indexDoc(ctx context.Context, docID idgen.ID, content string) (int, error) {
	parts := Chunk(content, 0, 0)
	if len(parts) == 0 {
		return 0, nil
	}
	rows := make([]KbChunk, 0, len(parts))
	for i, p := range parts {
		rows = append(rows, KbChunk{DocID: docID, Seq: i, Content: p, Tokens: len([]rune(p))})
	}
	if err := s.db.WithContext(ctx).Create(&rows).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

// rebuildChunks 重建单篇文档的片段：先删旧片段，再按当前正文切分写入。
func (s *Service) rebuildChunks(ctx context.Context, docID idgen.ID, content string) error {
	if err := s.db.WithContext(ctx).Where("doc_id = ?", int64(docID)).Delete(&KbChunk{}).Error; err != nil {
		return err
	}
	_, err := s.indexDoc(ctx, docID, content)
	return err
}

// Reindex 重建索引：docID 为 0 时按当前租户全量重建，否则只重建该文档；返回写入的片段数。
func (s *Service) Reindex(ctx context.Context, docID idgen.ID) (int, error) {
	query := s.db.WithContext(ctx).Model(&Kb{})
	if docID != 0 {
		query = query.Where("id = ?", int64(docID))
	}
	var docs []Kb
	if err := query.Find(&docs).Error; err != nil {
		return 0, err
	}
	del := s.db.WithContext(ctx)
	if docID != 0 {
		del = del.Where("doc_id = ?", int64(docID))
	} else {
		del = del.Where("doc_id > 0")
	}
	if err := del.Delete(&KbChunk{}).Error; err != nil {
		return 0, err
	}
	total := 0
	for i := range docs {
		n, err := s.indexDoc(ctx, docs[i].ID, docs[i].Content)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// indexDocs 读取当前租户的全部片段（附文档标题 / 分类），供检索使用。
func (s *Service) indexDocs(ctx context.Context) ([]ChunkDoc, error) {
	var rows []KbChunk
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(rows))
	seen := make(map[int64]bool, len(rows))
	for i := range rows {
		d := int64(rows[i].DocID)
		if !seen[d] {
			seen[d] = true
			ids = append(ids, d)
		}
	}
	var docs []Kb
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&docs).Error; err != nil {
		return nil, err
	}
	meta := make(map[int64]Kb, len(docs))
	for i := range docs {
		meta[int64(docs[i].ID)] = docs[i]
	}
	out := make([]ChunkDoc, 0, len(rows))
	for i := range rows {
		m := meta[int64(rows[i].DocID)]
		out = append(out, ChunkDoc{
			ID:       rows[i].ID,
			DocID:    rows[i].DocID,
			Title:    m.Title,
			Category: m.Category,
			Content:  rows[i].Content,
		})
	}
	return out, nil
}
