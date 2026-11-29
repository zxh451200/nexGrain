package energy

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

// 异步导出：能耗碳排接入「导出中心」。请求只登记一个 core/job 任务，worker 分批流式写 xlsx 到存储，
// 用户在导出中心下载，避免大数据量把请求线程占满。
const (
	jobTypeEnergyExport = "energy.export"
	energyExportBatch   = 1000 // 每批读取行数
)

// exportParams 是任务参数：只含筛选条件与操作者身份，不含任何凭据。
type exportParams struct {
	Keyword   string   `json:"keyword,omitempty"`
	Kind      string   `json:"kind,omitempty"`
	Warehouse string   `json:"warehouse,omitempty"`
	From      string   `json:"from,omitempty"`
	To        string   `json:"to,omitempty"`
	ActorID   idgen.ID `json:"actorId"`
}

// 导出表头：仓房 / 计量点 / 能耗类型 / 用量 / 单位 / 开始日期 / 结束日期 / 费用 / 备注。
var energyExportHeader = []string{"仓房", "计量点", "能耗类型", "用量", "单位", "开始日期", "结束日期", "费用", "备注"}

// energyExportQuery 按筛选条件构造查询；租户隔离由 TenantModel 自动追加。每批都重新构造，避免条件叠加。
func (s *Service) energyExportQuery(ctx context.Context, p exportParams) *gorm.DB {
	from, _ := parseTime(&p.From)
	to, _ := parseTime(&p.To)
	return s.listQuery(ctx, ListQuery{Keyword: p.Keyword, Kind: p.Kind, Warehouse: p.Warehouse, From: from, To: to})
}

// ExportJob 是 energy.export 的任务处理器。
func (s *Service) ExportJob(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
	var p exportParams
	if err := j.Decode(&p); err != nil {
		return job.ResultFile{}, job.Errorf("任务参数无效")
	}
	var total int64
	if err := s.energyExportQuery(ctx, p).Count(&total).Error; err != nil {
		return job.ResultFile{}, err
	}
	report(0, fmt.Sprintf("共 %d 行", total))

	name := fmt.Sprintf("energies-%s.xlsx", time.Now().Format("20060102"))
	return exportx.Run(ctx, j, report, name, "能耗碳排", energyExportHeader, func(sh *excel.Sheet) error {
		var done int64
		var last int64
		for done < total {
			if err := ctx.Err(); err != nil {
				return err
			}
			var rows []Energy
			if err := s.energyExportQuery(ctx, p).
				Where("id > ?", last).Order("id ASC").Limit(energyExportBatch).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 0 {
				break
			}
			for i := range rows {
				if err := writeEnergyRow(sh, &rows[i]); err != nil {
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

// writeEnergyRow 写一行；日期与费用为 nil 时写空单元格。
func writeEnergyRow(sh *excel.Sheet, m *Energy) error {
	var cost any
	if m.Cost != nil {
		cost = *m.Cost
	}
	return sh.WriteRow(m.Warehouse, m.Meter, kindLabel(m.Kind), m.Value, m.Unit, m.PeriodStart, m.PeriodEnd, cost, m.Remark)
}

// exportParamsFrom 取筛选条件：查询参数优先，其次 POST JSON 体；操作者身份在 CreateExport 里补。
func exportParamsFrom(c *gin.Context) exportParams {
	p := exportParams{
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		Kind:      strings.TrimSpace(c.Query("kind")),
		Warehouse: strings.TrimSpace(c.Query("warehouse")),
		From:      strings.TrimSpace(c.Query("from")),
		To:        strings.TrimSpace(c.Query("to")),
	}
	if c.Request.Method == "POST" && c.Request.ContentLength != 0 {
		var b exportParams
		if err := c.ShouldBindJSON(&b); err == nil {
			if p.Keyword == "" {
				p.Keyword = strings.TrimSpace(b.Keyword)
			}
			if p.Kind == "" {
				p.Kind = strings.TrimSpace(b.Kind)
			}
			if p.Warehouse == "" {
				p.Warehouse = strings.TrimSpace(b.Warehouse)
			}
			if p.From == "" {
				p.From = strings.TrimSpace(b.From)
			}
			if p.To == "" {
				p.To = strings.TrimSpace(b.To)
			}
		}
	}
	return p
}

// CreateExport POST /energies/export-async：创建导出任务并立即返回任务 ID。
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
	p := exportParamsFrom(c)
	p.ActorID = actorID
	j, err := m.Submit(c.Request.Context(), job.Submit{Type: jobTypeEnergyExport, Owner: actorID, Params: p})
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
