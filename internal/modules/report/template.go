package report

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/database"
	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// ReportTemplate 对应表 report_template：官方表样报表的「表样模板」。
// columns_json 存列定义数组（每项 {key,title,type,width,unit,required}），
// mapping_json 存「模板列 key -> 数据来源标识」映射（来源标识为占位字符串）。
// 表样内容（真实列与取数口径）待甲方提供，本文件只落地机制。
type ReportTemplate struct {
	database.TenantModel
	Name        string `gorm:"column:name"`
	Code        string `gorm:"column:code"`
	ReportKind  string `gorm:"column:report_kind"`
	PeriodScope string `gorm:"column:period_scope"`
	Version     string `gorm:"column:version"`
	ColumnsJSON string `gorm:"column:columns_json"`
	MappingJSON string `gorm:"column:mapping_json"`
	Enabled     bool   `gorm:"column:enabled"`
	Remark      string `gorm:"column:remark"`
}

// TableName 业务表不使用 sys_ / plg_ 前缀（AGENTS.md 第 5 节）。
func (ReportTemplate) TableName() string { return "report_template" }

// templateColumnTypes 是列定义允许的 type 取值（与表样约定一致）。
var templateColumnTypes = map[string]bool{"string": true, "number": true, "date": true, "datetime": true}

// TemplateColumn 是 columns_json 数组中的一项；只声明取表头 / 校验用得到的字段，其余字段原样保留在 columns_json 文本里。
type TemplateColumn struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
	Unit  string `json:"unit"`
}

// TemplateView 是表样模板的接口表示（ID 一律字符串；columns / mapping 是解析后的 JSON）。
type TemplateView struct {
	ID          idgen.ID        `json:"id"`
	Name        string          `json:"name"`
	Code        string          `json:"code"`
	ReportKind  string          `json:"reportKind"`
	PeriodScope string          `json:"periodScope"`
	Version     string          `json:"version"`
	Columns     json.RawMessage `json:"columns"`
	Mapping     json.RawMessage `json:"mapping"`
	Enabled     bool            `json:"enabled"`
	Remark      string          `json:"remark"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// TemplateForm 是新增 / 修改的请求体。columns_json / mapping_json 既接受 JSON 文本字符串，
// 也接受直接内联的数组 / 对象（见 jsonTextValue），最终都以文本入库。
type TemplateForm struct {
	Name        string          `json:"name" binding:"required,max=255"`
	Code        string          `json:"code" binding:"required,max=128"`
	ReportKind  string          `json:"report_kind" binding:"required,max=64"`
	PeriodScope string          `json:"period_scope" binding:"max=64"`
	Version     string          `json:"version" binding:"max=64"`
	ColumnsJSON json.RawMessage `json:"columns_json"`
	MappingJSON json.RawMessage `json:"mapping_json"`
	Enabled     *bool           `json:"enabled"`
	Remark      string          `json:"remark" binding:"max=255"`
}

// TemplateQuery 是列表查询条件；各字段来自固定查询参数，不外传列名。
type TemplateQuery struct {
	Keyword    string
	ReportKind string
	Enabled    *bool
	Page       int
	PageSize   int
}

// TemplatePreview 是 POST /report-templates/:id/preview 的返回体。
// rows 是「内置 report 台账取数」的实际结果（按 mapping_json 解析单元格）；count 为匹配总数（未按 limit 截断）。
// 表样真实列与官方取数口径仍待甲方提供。
type TemplatePreview struct {
	Columns json.RawMessage     `json:"columns"`
	Mapping json.RawMessage     `json:"mapping"`
	Rows    []map[string]string `json:"rows"`
	Count   int64               `json:"count"`
	Period  string              `json:"period"`
}

// templateCodeExists 是表样编码租户内重复的统一错误（400 中文提示）。
func templateCodeExists() error { return badReq("表样编码已存在，请更换后重试") }

// jsonTextValue 归一化一个「JSON 文本字段」的入参：
// 空值 / null 返回 emptyDefault；JSON 字符串取其内容；其余（数组 / 对象）原样返回文本。
func jsonTextValue(raw json.RawMessage, emptyDefault string) (string, error) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || string(b) == "null" {
		return emptyDefault, nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return "", err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return emptyDefault, nil
		}
		if !json.Valid([]byte(s)) {
			return "", fmt.Errorf("invalid JSON text")
		}
		return s, nil
	}
	if !json.Valid(b) {
		return "", fmt.Errorf("invalid JSON")
	}
	return string(b), nil
}

// normalizeColumns 校验 columns_json：必须是合法 JSON 数组，每项含非空 key，type 属于允许集合；空值归一为 []。
func normalizeColumns(raw json.RawMessage) (string, error) {
	text, err := jsonTextValue(raw, "[]")
	if err != nil {
		return "", badReq("columns_json 必须是合法 JSON 数组")
	}
	var cols []TemplateColumn
	if err := json.Unmarshal([]byte(text), &cols); err != nil {
		return "", badReq("columns_json 必须是合法 JSON 数组")
	}
	for i, col := range cols {
		if strings.TrimSpace(col.Key) == "" {
			return "", badReq(fmt.Sprintf("columns_json 第 %d 列缺少 key", i+1))
		}
		if t := strings.TrimSpace(col.Type); t != "" && !templateColumnTypes[t] {
			return "", badReq(fmt.Sprintf("columns_json 第 %d 列 type 非法（应为 string/number/date/datetime）", i+1))
		}
	}
	return text, nil
}

// normalizeMapping 校验 mapping_json：必须是合法 JSON 对象；空值归一为 {}。
func normalizeMapping(raw json.RawMessage) (string, error) {
	text, err := jsonTextValue(raw, "{}")
	if err != nil {
		return "", badReq("mapping_json 必须是合法 JSON 对象")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return "", badReq("mapping_json 必须是合法 JSON 对象")
	}
	return text, nil
}

// templateJSONOr 把库里的文本还原为接口 JSON；非法或空时退化为 def。
func templateJSONOr(s, def string) json.RawMessage {
	if t := strings.TrimSpace(s); t != "" && json.Valid([]byte(t)) {
		return json.RawMessage(t)
	}
	return json.RawMessage(def)
}

func toTemplateView(m *ReportTemplate) TemplateView {
	return TemplateView{
		ID:          m.ID,
		Name:        m.Name,
		Code:        m.Code,
		ReportKind:  m.ReportKind,
		PeriodScope: m.PeriodScope,
		Version:     m.Version,
		Columns:     templateJSONOr(m.ColumnsJSON, "[]"),
		Mapping:     templateJSONOr(m.MappingJSON, "{}"),
		Enabled:     m.Enabled,
		Remark:      m.Remark,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

// templateCSVWithRows 按列定义生成 CSV：第一行表头（列 title，缺省回退 key），其后每行 = 一条取数结果，带 UTF-8 BOM。
// rows 为空时只输出表头（合法 CSV）；无列定义时报 400。
func templateCSVWithRows(columnsJSON string, rows []map[string]string) (string, error) {
	cols := parseTemplateColumns(columnsJSON)
	if len(cols) == 0 {
		return "", badReq("表样尚未定义列定义，无法导出")
	}
	header := make([]string, len(cols))
	for i := range cols {
		if title := strings.TrimSpace(cols[i].Title); title != "" {
			header[i] = title
		} else {
			header[i] = strings.TrimSpace(cols[i].Key)
		}
	}
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM，便于 Excel 识别中文
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, r := range rows {
		rec := make([]string, len(cols))
		for i := range cols {
			rec[i] = r[cols[i].Key]
		}
		if err := w.Write(rec); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// isDuplicateTemplateCode 判定底层唯一索引冲突（uk_report_template_code）。
func isDuplicateTemplateCode(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "duplicate") || strings.Contains(s, "uk_report_template_code") || strings.Contains(s, "unique")
}

func (s *Service) getTemplate(ctx context.Context, id idgen.ID) (*ReportTemplate, error) {
	var m ReportTemplate
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// ensureTemplateCodeUnique 校验 code 在租户内唯一（更新时排除自身）。
func (s *Service) ensureTemplateCodeUnique(ctx context.Context, id idgen.ID, code string) error {
	q := s.db.WithContext(ctx).Model(&ReportTemplate{}).Where("code = ?", code)
	if id != 0 {
		q = q.Where("id <> ?", int64(id))
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return templateCodeExists()
	}
	return nil
}

// ListTemplates 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) ListTemplates(ctx context.Context, q TemplateQuery) ([]TemplateView, int64, error) {
	base := s.db.WithContext(ctx).Model(&ReportTemplate{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(name LIKE ? OR code LIKE ?)", like, like)
	}
	if v := strings.TrimSpace(q.ReportKind); v != "" {
		base = base.Where("report_kind = ?", v)
	}
	if q.Enabled != nil {
		base = base.Where("enabled = ?", *q.Enabled)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ReportTemplate
	err := base.Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]TemplateView, len(rows))
	for i := range rows {
		out[i] = toTemplateView(&rows[i])
	}
	return out, total, nil
}

// GetTemplate 返回详情。
func (s *Service) GetTemplate(ctx context.Context, id idgen.ID) (*TemplateView, error) {
	m, err := s.getTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	v := toTemplateView(m)
	return &v, nil
}

// SaveTemplate 新增（id 为 0）或修改：校验必填、JSON 合法性并保证 code 租户内唯一。
func (s *Service) SaveTemplate(ctx context.Context, id idgen.ID, f TemplateForm) (*TemplateView, error) {
	name := strings.TrimSpace(f.Name)
	code := strings.TrimSpace(f.Code)
	kind := strings.TrimSpace(f.ReportKind)
	if name == "" || code == "" || kind == "" {
		return nil, badReq("表样名称、编码与适用报表类型不能为空")
	}
	columns, err := normalizeColumns(f.ColumnsJSON)
	if err != nil {
		return nil, err
	}
	mapping, err := normalizeMapping(f.MappingJSON)
	if err != nil {
		return nil, err
	}

	var m ReportTemplate
	if id != 0 {
		cur, err := s.getTemplate(ctx, id)
		if err != nil {
			return nil, err
		}
		m = *cur
	}
	if err := s.ensureTemplateCodeUnique(ctx, id, code); err != nil {
		return nil, err
	}

	m.Name = name
	m.Code = code
	m.ReportKind = kind
	m.PeriodScope = strings.TrimSpace(f.PeriodScope)
	m.Version = strings.TrimSpace(f.Version)
	m.ColumnsJSON = columns
	m.MappingJSON = mapping
	m.Remark = strings.TrimSpace(f.Remark)
	switch {
	case f.Enabled != nil:
		m.Enabled = *f.Enabled
	case id == 0:
		m.Enabled = true
	}

	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&m).Error; err != nil {
			if isDuplicateTemplateCode(err) {
				return nil, templateCodeExists()
			}
			return nil, err
		}
	} else if err := db.Save(&m).Error; err != nil {
		if isDuplicateTemplateCode(err) {
			return nil, templateCodeExists()
		}
		return nil, err
	}
	v := toTemplateView(&m)
	return &v, nil
}

// DeleteTemplates 删除（不存在的 ID 忽略）。
func (s *Service) DeleteTemplates(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&ReportTemplate{}).Error
}

// PreviewTemplate 返回解析后的列定义、映射与「内置 report 台账取数」的前 limit 行（limit 缺省 20、上限 200）。
// count 为匹配的台账行总数（未按 limit 截断）。表样真实列与官方取数口径仍待甲方提供。
func (s *Service) PreviewTemplate(ctx context.Context, id idgen.ID, period string, limit int) (*TemplatePreview, error) {
	m, err := s.getTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = templatePreviewDefaultLimit
	}
	if limit > templatePreviewMaxLimit {
		limit = templatePreviewMaxLimit
	}
	rows, total, err := s.templateRows(ctx, m, period, limit)
	if err != nil {
		return nil, err
	}
	return &TemplatePreview{
		Columns: templateJSONOr(m.ColumnsJSON, "[]"),
		Mapping: templateJSONOr(m.MappingJSON, "{}"),
		Rows:    rows,
		Count:   total,
		Period:  strings.TrimSpace(period),
	}, nil
}

// TemplateCSV 生成 CSV 附件内容（filename 为 <code>.csv）：表头 + 按 period 过滤的内置台账数据行，最多 templateExportRowCap 行。
func (s *Service) TemplateCSV(ctx context.Context, id idgen.ID, period string) (string, string, error) {
	m, err := s.getTemplate(ctx, id)
	if err != nil {
		return "", "", err
	}
	rows, _, err := s.templateRows(ctx, m, period, templateExportRowCap)
	if err != nil {
		return "", "", err
	}
	content, err := templateCSVWithRows(m.ColumnsJSON, rows)
	if err != nil {
		return "", "", err
	}
	return m.Code + ".csv", content, nil
}
