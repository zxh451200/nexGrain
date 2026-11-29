package kb

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/pkg/idgen"
)

// TestCoverAskIndexDocsError Ask 在检索片段查询失败时直接返回错误（ask.go indexDocs 分支）。
func TestCoverAskIndexDocsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	if _, err := newServiceWithAI(db, nil).Ask(kbTenant(), "粮情测控", 5); err == nil {
		t.Fatal("片段查询出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverChunkParamClamps 覆盖 Chunk 的参数收敛分支：overlap<0 取默认、overlap>=size 收敛为 size/5、
// 近尾部边界导致 cut-overlap 不大于 pos 时按 step 前进；以及 boundary 的 floor<pos 归一路径。
func TestCoverChunkParamClamps(t *testing.T) {
	text := strings.Repeat("甲乙丙丁戊己庚辛壬癸", 30) // 300 rune
	if got := Chunk(text, 100, -1); len(got) == 0 {
		t.Fatalf("overlap<0 应回退默认并切片: %v", got)
	}
	if got := Chunk(text, 100, 100); len(got) == 0 {
		t.Fatalf("overlap>=size 应收敛并切片: %v", got)
	}
	// 窗口 [0,10) 内下标 8 处有边界 → cut=9，next=cut-overlap=0 <= pos，走 next=pos+step。
	tailBoundary := strings.Repeat("甲", 8) + "。" + strings.Repeat("甲", 21)
	if got := Chunk(tailBoundary, 10, 9); len(got) == 0 {
		t.Fatalf("近尾部边界应仍能切片: %v", got)
	}
	// boundary 直接调用：floor<pos 时把 floor 收敛到 pos（找不到边界返回 end）。
	if cut := boundary([]rune("甲乙丙丁戊"), 3, 5, 0); cut != 5 {
		t.Fatalf("boundary=%d，期望 5", cut)
	}
}

// TestCoverHandlerListStatusFilter handler.List 从 query 构造 status 过滤条件（handler.go 过滤分支）。
func TestCoverHandlerListStatusFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE status = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE status = ? ORDER BY id DESC")).
		WillReturnRows(kbCRow())
	w := kbDo(t, kbEngine(NewHandler(NewService(db))), http.MethodGet, "/kbs?status=1", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverHandlerReindexBadBody /kb/reindex 请求体非法 JSON 时 bind 失败返回 400。
func TestCoverHandlerReindexBadBody(t *testing.T) {
	db, _ := mockDB(t)
	w := postJSON(testEngine(t, db, nil), "/kb/reindex", "{not json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestCoverReindexDeleteError Reindex 按 id 重建时清理旧片段失败。
func TestCoverReindexDeleteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(int64(201), int64(1), "文档", "分类", "正文。", "", "1", nil, nil))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk` WHERE doc_id = ?")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Reindex(kbTenant(), idgen.ID(201)); err == nil {
		t.Fatal("删片段出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverIndexDocsEmpty 无任何片段时 indexDocs 提前返回 nil,nil。
func TestCoverIndexDocsEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb_chunk`")).WillReturnRows(sqlmock.NewRows(chunkCols()))
	got, err := NewService(db).indexDocs(kbTenant())
	if err != nil {
		t.Fatalf("indexDocs: %v", err)
	}
	if got != nil {
		t.Fatalf("空片段应返回 nil: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverRankZeroAvgdl 所有片段分词为空时 avgdl 收敛为 1，且无命中。
func TestCoverRankZeroAvgdl(t *testing.T) {
	if hits := Rank("粮情", []ChunkDoc{{ID: 1, DocID: 1}}, 5); len(hits) != 0 {
		t.Fatalf("空内容片段应无命中: %+v", hits)
	}
}

// TestCoverRankScoreTieBreak 同分命中按 DocID 升序（sort 比较器 tie-break 分支）。
func TestCoverRankScoreTieBreak(t *testing.T) {
	chunks := []ChunkDoc{
		{ID: 1, DocID: 5, Content: "粮情测控"},
		{ID: 2, DocID: 3, Content: "粮情测控"},
	}
	hits := Rank("粮情测控", chunks, 5)
	if len(hits) != 2 {
		t.Fatalf("应有 2 条命中: %+v", hits)
	}
	if hits[0].DocID != 3 || hits[1].DocID != 5 {
		t.Fatalf("同分应按 DocID 升序: %+v", hits)
	}
}

// TestCoverSnippetEmptyTerm snippet 跳过空串查询词。
func TestCoverSnippetEmptyTerm(t *testing.T) {
	got := snippet("粮情测控要点", []string{"", "粮情"})
	if !strings.Contains(got, "粮情") {
		t.Fatalf("空词应跳过、命中词应保留: %q", got)
	}
}

// TestCoverServiceSaveUpdateError 更新分支写库失败。
func TestCoverServiceSaveUpdateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `kb` WHERE id = ?")).WillReturnRows(kbCRow())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `kb`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(kbTenant(), idgen.ID(201), Form{Title: "改名", Content: "正文。"}); err == nil {
		t.Fatal("更新写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverSeedStandardsCreateError 内置标准写入文档失败。
func TestCoverSeedStandardsCreateError(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE title")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).SeedStandards(kbTenant()); err == nil {
		t.Fatal("写入文档出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCoverSeedStandardsRebuildError 内置标准文档写入成功后重建片段失败。
func TestCoverSeedStandardsRebuildError(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `kb` WHERE title")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `kb`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `kb_chunk`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).SeedStandards(kbTenant()); err == nil {
		t.Fatal("重建片段出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
