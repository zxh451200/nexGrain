package kb

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/database"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/aigate"
	"nextgrain--git/pkg/idgen"
)

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实数据库，也未挂租户 scope 插件）。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func kbCols() []string {
	return []string{"id", "tenant_id", "title", "category", "content", "tags", "status", "created_at", "updated_at"}
}

func chunkCols() []string {
	return []string{"id", "tenant_id", "doc_id", "seq", "content", "tokens", "created_at", "updated_at"}
}

// TestSaveRebuildsChunks 新增成功后就地重建该文档的片段：插文档 → 删旧片段 → 写新片段。
func TestSaveRebuildsChunks(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `kb`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `kb_chunk`").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `kb_chunk`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(tenant.With(context.Background(), 1), 0, Form{Title: "规范摘录", Content: "规定粮情测控系统的技术要求。"})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if v.ID == 0 || v.Title != "规范摘录" {
		t.Fatalf("view=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestReindexFullEmpty 全量重建（docId=0）：无文档时只清理片段，返回 0。
func TestReindexFullEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `kb`").WillReturnRows(sqlmock.NewRows(kbCols()))
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `kb_chunk`").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	n, err := NewService(db).Reindex(tenant.With(context.Background(), 1), 0)
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if n != 0 {
		t.Fatalf("chunks=%d, 期望 0", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStatusCounts 状态返回 AI 开关与文档 / 片段数量。
func TestStatusCounts(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `kb`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `kb_chunk`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(7))

	st, err := newServiceWithAI(db, aigate.New(nil, nil, nil)).Status(tenant.With(context.Background(), 1))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Enabled || st.Docs != 3 || st.Chunks != 7 {
		t.Fatalf("status=%+v, 期望 enabled=false docs=3 chunks=7", st)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAskWithoutAIReturnsHits AI 未启用时仍返回命中片段（enabled=false，answer 为空）。
func TestAskWithoutAIReturnsHits(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `kb_chunk`").WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "规定粮情测控系统的技术要求，用于粮情参数检测。", 20, nil, nil))
	mock.ExpectQuery("SELECT \\* FROM `kb` WHERE id IN").WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(101, 1, "GB/T 26882 粮情测控系统", "国家标准", "", "", "1", nil, nil))

	ans, err := newServiceWithAI(db, aigate.New(nil, nil, nil)).Ask(tenant.With(context.Background(), 1), "粮情测控", 5)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if ans.Enabled || ans.Answer != "" {
		t.Fatalf("未启用时应 enabled=false answer 空: %+v", ans)
	}
	if len(ans.Hits) != 1 || ans.Hits[0].DocID != 101 {
		t.Fatalf("hits=%+v", ans.Hits)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAskWithAI AI 可用时返回答案（命中片段拼进 user 内容）。
func TestAskWithAI(t *testing.T) {
	srv, req, _, _ := fakeUpstream(t, 200, "粮情测控系统用于监测粮堆温湿度，处于安全范围。【1】")
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `kb_chunk`").WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "规定粮情测控系统的技术要求，用于粮情参数检测。", 20, nil, nil))
	mock.ExpectQuery("SELECT \\* FROM `kb` WHERE id IN").WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(101, 1, "GB/T 26882 粮情测控系统", "国家标准", "", "", "1", nil, nil))

	ans, err := newServiceWithAI(db, aiGatewayFor(srv.URL)).Ask(tenant.With(context.Background(), 1), "粮情测控", 5)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if !ans.Enabled || ans.Answer == "" || len(ans.Hits) != 1 {
		t.Fatalf("ans=%+v", ans)
	}
	if len(req.Messages) != 2 || req.Messages[0].Role != "system" {
		t.Fatalf("messages=%+v", req.Messages)
	}
	if !contains(req.Messages[1].Content, `"question":"粮情测控"`) || !contains(req.Messages[1].Content, "粮情测控系统") {
		t.Fatalf("user 内容缺少问题或片段: %s", req.Messages[1].Content)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCreateRequiresTenant 无租户 context 时创建被挡下（BeforeCreate 返回 ErrNoTenant，防跨租户写）。
func TestCreateRequiresTenant(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	_, err := NewService(db).Save(context.Background(), 0, Form{Title: "x"})
	if !errors.Is(err, database.ErrNoTenant) {
		t.Fatalf("err=%v, 期望 ErrNoTenant", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// contains 是 strings.Contains 的短别名，避免与其它测试文件重复导入。
func contains(s, sub string) bool { return strings.Contains(s, sub) }
