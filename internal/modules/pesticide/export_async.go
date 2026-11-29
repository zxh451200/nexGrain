package pesticide

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/exportx"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// 异步导出：药剂管理接入「导出中心」。请求只登记一个 core/job 任务，worker 分批流式写 xlsx 到存储，
// 用户在导出中心下载，避免大数据量把请求线程占满。
const (
	jobTypePesticideExport = "pesticide.export"
	pesticideExportBatch   = 1000 // 每批读取行数
)

// exportParams 是任务参数：只含筛选条件与操作者身份，不含任何凭据。
type exportParams struct {
	Keyword string   `json:"keyword,omitempty"`
	ActorID idgen.ID `json:"actorId"`
}

// 导出表头：药剂管理。
var pesticideExportHeader = []string{"名称", "批次号", "数量", "单位", "操作", "发生时间"}

// pesticideExportQuery 按关键字构造查询；租户隔离由 TenantModel 自动追加。每批都重新构造，避免条件叠加。
func (s *Service) pesticideExportQuery(ctx context.Context, keyword string) *gorm.DB {
	q := s.db.WithContext(ctx).Model(&Pesticide{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := likeArg(kw)
		q = q.Where("(name LIKE ? OR batch_no LIKE ? OR unit LIKE ? OR action LIKE ?)", like, like, like, like)
	}
	return q
}

// ExportJob 是 pesticide.export 的任务处理器。
func (s *Service) ExportJob(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
	var p exportParams
	if err := j.Decode(&p); err != nil {
		return job.ResultFile{}, job.Errorf("任务参数无效")
	}
	var total int64
	if err := s.pesticideExportQuery(ctx, p.Keyword).Count(&total).Error; err != nil {
		return job.ResultFile{}, err
	}
	report(0, fmt.Sprintf("共 %d 行", total))

	name := fmt.Sprintf("pesticides-%s.xlsx", time.Now().Format("20060102"))
	return exportx.Run(ctx, j, report, name, "药剂管理", pesticideExportHeader, func(sh *excel.Sheet) error {
		var done int64
		var last int64
		for done < total {
			if err := ctx.Err(); err != nil {
				return err
			}
			var rows []Pesticide
			if err := s.pesticideExportQuery(ctx, p.Keyword).
				Where("id > ?", last).Order("id ASC").Limit(pesticideExportBatch).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 0 {
				break
			}
			for i := range rows {
				if err := writePesticideRow(sh, &rows[i]); err != nil {
					return err
				}
			}
			done += int64(len(rows))
			last = int64(rows[len(rows)-1].ID)
			report(int(done*100/max(total, 1)), fmt.Sprintf("已导出 %d / %d 行", done, total))
		}
		return nil
	})
}

// writePesticideRow 写一行；时间字段为 nil 时写空单元格。
func writePesticideRow(sh *excel.Sheet, m *Pesticide) error {
	return sh.WriteRow(m.Name, m.BatchNo, m.Quantity, m.Unit, m.Action, m.OccurredAt)
}

// exportKeyword 取筛选关键字：查询参数优先，其次 POST JSON 体。
func exportKeyword(c *gin.Context) string {
	if kw := strings.TrimSpace(c.Query("keyword")); kw != "" {
		return kw
	}
	if c.Request.Method == "POST" && c.Request.ContentLength != 0 {
		var b struct {
			Keyword string `json:"keyword"`
		}
		if err := c.ShouldBindJSON(&b); err == nil {
			return strings.TrimSpace(b.Keyword)
		}
	}
	return ""
}

// CreateExport POST /pesticides/export-async：创建导出任务并立即返回任务 ID。
func (h *Handler) CreateExport(c *gin.Context) {
	m := job.Default()
	if m == nil {
		response.Fail(c, response.Unavailable("error.unavailable").WithMsg("导出中心未启用"))
		return
	}
	var actorID idgen.ID
	if cl := auth.ClaimsFrom(c); cl != nil {
		actorID = cl.UserID
	}
	j, err := m.Submit(c.Request.Context(), job.Submit{
		Type:   jobTypePesticideExport,
		Owner:  actorID,
		Params: exportParams{Keyword: exportKeyword(c), ActorID: actorID},
	})
	switch {
	case errors.Is(err, job.ErrTooMany):
		response.Fail(c, response.New(429, "error.too_many").WithMsg("进行中的导出任务过多，请等待完成后再试"))
		return
	case err != nil:
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"id": j.ID.String(), "type": j.Type, "status": j.Status})
}
