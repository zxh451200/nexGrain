package report

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
)

// templateSourceDefault 是表样取数的默认数据源名：内置 report 台账。
const templateSourceDefault = "report"

// 预览 / 导出的行数上限。
const (
	templatePreviewDefaultLimit = 20
	templatePreviewMaxLimit     = 200
	templateExportRowCap        = 5000
)

// templateRowSource 描述一个内置取数数据源：
// Table 是物理表名；DateCol 是该源的“期间”过滤列（空表示该源不支持按 period 过滤）。
type templateRowSource struct {
	Name    string
	Table   string
	DateCol string
}

// templateRowSources 是内置数据源注册表。官方表样的真实列与跨表口径待甲方，此处提供可用的内置源。
var templateRowSources = map[string]templateRowSource{
	// 台账默认源与基础采集源。
	"report":    {Name: "report", Table: "report"},
	"stock":     {Name: "stock", Table: "stock", DateCol: "in_date"},
	"quantity":  {Name: "quantity", Table: "quantity"},
	"graincond": {Name: "graincond", Table: "graincond", DateCol: "collected_at"},
	// 其余内置源：Table 取各模块 TableName() 的真实值（energy 为 biz_energy），
	// DateCol 取该模块 model.go 里真实存在、语义上最合适的期间/时间列；
	// 无独立业务时间列的模块回退到创建时间 created_at（TenantModel 自带，真实存在）。
	"quality":   {Name: "quality", Table: "quality", DateCol: "sampled_at"},
	"alarm":     {Name: "alarm", Table: "alarm", DateCol: "created_at"},
	"device":    {Name: "device", Table: "device", DateCol: "created_at"},
	"duty":      {Name: "duty", Table: "duty", DateCol: "handover_at"},
	"pesticide": {Name: "pesticide", Table: "pesticide", DateCol: "occurred_at"},
	"calib":     {Name: "calib", Table: "calib", DateCol: "check_date"},
	"patrol":    {Name: "patrol", Table: "patrol", DateCol: "started_at"},
	"door":      {Name: "door", Table: "door", DateCol: "occurred_at"},
	"security":  {Name: "security", Table: "security", DateCol: "created_at"},
	"videoai":   {Name: "videoai", Table: "videoai", DateCol: "occurred_at"},
	"safety":    {Name: "safety", Table: "safety", DateCol: "created_at"},
	"regreport": {Name: "regreport", Table: "regreport", DateCol: "sent_at"},
	"control":   {Name: "control", Table: "control", DateCol: "decided_at"},
	"energy":    {Name: "energy", Table: "biz_energy", DateCol: "period_start"},
	"workflow":  {Name: "workflow", Table: "workflow", DateCol: "created_at"},
}

// TemplateSource 是对外暴露的数据源描述，JSON 键与前端契约一致（dateCol 为空表示该源不支持按 period 过滤）。
type TemplateSource struct {
	Name    string `json:"name"`
	Table   string `json:"table"`
	DateCol string `json:"dateCol"`
}

// TemplateSources 列出全部内置取数源，按 name 升序返回；供前端数据源下拉与校验使用。
func TemplateSources() []TemplateSource {
	out := make([]TemplateSource, 0, len(templateRowSources))
	for name, s := range templateRowSources {
		out = append(out, TemplateSource{Name: name, Table: s.Table, DateCol: s.DateCol})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SourceColumns 返回某个内置取数源在数据库中的真实列名（供前端做映射键提示 / 自动补全）。
// 源名须在内置注册表内，否则 400；列清单由 GORM 迁移器从当前连接的库读取，跨引擎一致、不写死。
// 注意：列清单只用于**提示**，映射值仍是字符串列名（外加通用 row_no），不做强校验（官方表样口径待甲方）。
func (s *Service) SourceColumns(ctx context.Context, name string) ([]string, error) {
	name = strings.TrimSpace(name)
	src, ok := templateRowSources[name]
	if !ok {
		return nil, badReq("暂不支持的取数数据源：" + name)
	}
	lister := s.columns
	if lister == nil {
		lister = s.migratorColumns
	}
	cols, err := lister(ctx, src.Table)
	if err != nil {
		return nil, response.Internal().Wrap(err)
	}
	return cols, nil
}

// parseTemplateColumns 解析 columns_json；非法或空值返回 nil（调用方按“无列定义”处理）。
func parseTemplateColumns(columnsJSON string) []TemplateColumn {
	var cols []TemplateColumn
	if t := strings.TrimSpace(columnsJSON); t != "" && json.Valid([]byte(t)) {
		_ = json.Unmarshal([]byte(t), &cols)
	}
	return cols
}

// parseTemplateMapping 解析 mapping_json：返回「列 key -> 来源标识」与数据源名。
// 根键 _source 指定数据源（须在内置注册表内）；其余键的值必须是字符串来源标识，非字符串忽略。
func parseTemplateMapping(mappingJSON string) (map[string]string, string, error) {
	raw := map[string]json.RawMessage{}
	if t := strings.TrimSpace(mappingJSON); t != "" && json.Valid([]byte(t)) {
		_ = json.Unmarshal([]byte(t), &raw)
	}
	dataset := templateSourceDefault
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if k == "_source" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil || strings.TrimSpace(s) == "" {
				return nil, "", badReq("mapping_json 的 _source 必须是数据源名字符串")
			}
			dataset = strings.TrimSpace(s)
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			continue
		}
		out[k] = strings.TrimSpace(s)
	}
	if _, ok := templateRowSources[dataset]; !ok {
		return nil, "", badReq("暂不支持的取数数据源：" + dataset)
	}
	return out, dataset, nil
}

// resolveCell 解析一个单元格：来源标识取 mapping[colKey]，缺省回退为列 key 本身；未知来源返回空串。
func resolveCell(mapping map[string]string, colKey string, row map[string]string) string {
	src := strings.TrimSpace(mapping[colKey])
	if src == "" {
		src = strings.TrimSpace(colKey)
	}
	if src == "" {
		return ""
	}
	return row[src]
}

// cellString 把数据库列值规整成字符串：时间为 "2006-01-02 15:04:05"，其余用默认格式化。
func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case time.Time:
		return x.Format("2006-01-02 15:04:05")
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", x)
	}
}

// periodRange 把期间（YYYY-MM 或 YYYY-MM-DD）转成 [start, end) 的半开区间字符串；无法解析返回 ok=false。
func periodRange(period string) (string, string, bool) {
	p := strings.TrimSpace(period)
	if p == "" {
		return "", "", false
	}
	if t, err := time.Parse("2006-01", p); err == nil {
		return t.Format("2006-01-02"), t.AddDate(0, 1, 0).Format("2006-01-02"), true
	}
	if t, err := time.Parse("2006-01-02", p); err == nil {
		return t.Format("2006-01-02"), t.AddDate(0, 0, 1).Format("2006-01-02"), true
	}
	return "", "", false
}

// templateRows 从内置数据源取数：report 源按模板 report_kind（非空时）与 period（非空时）过滤；
// 其余源若声明了 DateCol 且 period 可解析为 YYYY-MM / YYYY-MM-DD，则按半开区间过滤。limit > 0 时截断。
// 返回「列 key -> 值」的行与匹配总数（未截断）。
func (s *Service) templateRows(ctx context.Context, t *ReportTemplate, period string, limit int) ([]map[string]string, int64, error) {
	cols := parseTemplateColumns(t.ColumnsJSON)
	if len(cols) == 0 {
		return nil, 0, badReq("表样尚未定义列定义，无法导出")
	}
	mapping, dataset, err := parseTemplateMapping(t.MappingJSON)
	if err != nil {
		return nil, 0, err
	}
	src := templateRowSources[dataset]

	base := s.db.WithContext(ctx).Table(src.Table)
	if dataset == templateSourceDefault {
		if k := strings.TrimSpace(t.ReportKind); k != "" {
			base = base.Where("kind = ?", k)
		}
		if p := strings.TrimSpace(period); p != "" {
			base = base.Where("period = ?", p)
		}
	} else if src.DateCol != "" {
		if start, end, ok := periodRange(period); ok {
			base = base.Where(src.DateCol+" >= ? AND "+src.DateCol+" < ?", start, end)
		}
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	q := base.Order("id ASC")
	if dataset == templateSourceDefault {
		q = base.Order("period ASC").Order("id ASC")
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	var raw []map[string]any
	if err := q.Find(&raw).Error; err != nil {
		return nil, 0, err
	}
	out := make([]map[string]string, len(raw))
	for i, r := range raw {
		cells := make(map[string]string, len(r)+1)
		for k, v := range r {
			cells[k] = cellString(v)
		}
		cells["row_no"] = strconv.Itoa(i + 1)
		row := make(map[string]string, len(cols))
		for _, c := range cols {
			row[c.Key] = resolveCell(mapping, c.Key, cells)
		}
		out[i] = row
	}
	return out, total, nil
}
