package device

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/point"
	"nextgrain--git/pkg/idgen"
)

// PointView 是设备点表的接口表示（ID 一律字符串，与前端约定一致）。
type PointView struct {
	ID         idgen.ID  `json:"id"`
	DeviceCode string    `json:"deviceCode"`
	Zone       string    `json:"zone"`
	Warehouse  string    `json:"warehouse"`
	PointType  string    `json:"pointType"`
	Unit       string    `json:"unit"`
	Protocol   string    `json:"protocol"`
	Address    string    `json:"address"`
	Range      string    `json:"range"`
	Interval   string    `json:"interval"`
	AlarmHigh  *float64  `json:"alarmHigh"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func toPointView(p *point.Point) PointView {
	return PointView{
		ID:         p.ID,
		DeviceCode: p.DeviceCode,
		Zone:       p.Zone,
		Warehouse:  p.Warehouse,
		PointType:  p.PointType,
		Unit:       p.Unit,
		Protocol:   p.Protocol,
		Address:    p.Address,
		Range:      p.ValueRange,
		Interval:   p.Interval,
		AlarmHigh:  p.AlarmHigh,
		Enabled:    p.Enabled,
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
	}
}

// PointQuery 是点表查询条件；各字段来自固定查询参数，不外传列名。
type PointQuery struct {
	Keyword   string
	Zone      string
	Warehouse string
	Protocol  string
	Page      int
	PageSize  int
}

func (q PointQuery) apply(db *gorm.DB) *gorm.DB {
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		db = db.Where("(device_code LIKE ? OR warehouse LIKE ? OR address LIKE ?)", like, like, like)
	}
	if v := strings.TrimSpace(q.Zone); v != "" {
		db = db.Where("zone = ?", v)
	}
	if v := strings.TrimSpace(q.Warehouse); v != "" {
		db = db.Where("warehouse = ?", v)
	}
	if v := strings.TrimSpace(q.Protocol); v != "" {
		db = db.Where("protocol = ?", v)
	}
	return db
}

// ListPoints 分页查询点表，按 device_code 升序（编码有序，便于对照点表文档）。
func (s *Service) ListPoints(ctx context.Context, q PointQuery) ([]PointView, int64, error) {
	base := q.apply(s.db.WithContext(ctx).Model(&point.Point{})).Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []point.Point
	if err := base.Order("device_code ASC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]PointView, len(rows))
	for i := range rows {
		out[i] = toPointView(&rows[i])
	}
	return out, total, nil
}

// ExportPoints 取出符合条件的所有点表（导出 CSV 用，不分页）。
func (s *Service) ExportPoints(ctx context.Context, q PointQuery) ([]point.Point, error) {
	var rows []point.Point
	err := q.apply(s.db.WithContext(ctx).Model(&point.Point{})).Order("device_code ASC").Find(&rows).Error
	return rows, err
}

// ExistingPoints 取指定编码的已有点表（导入前的差异比对）。
func (s *Service) ExistingPoints(ctx context.Context, codes []string) ([]point.Point, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	var rows []point.Point
	err := s.db.WithContext(ctx).Where("device_code IN ?", codes).Find(&rows).Error
	return rows, err
}

// ImportPoints 按 device_code 幂等导入：已存在则整条更新，不存在则新增；返回（新增, 更新）计数。
// 整体在一个事务里完成，避免半程失败留下部分数据。
func (s *Service) ImportPoints(ctx context.Context, rows []point.Point) (int, int, error) {
	codes := make([]string, 0, len(rows))
	for _, r := range rows {
		codes = append(codes, r.DeviceCode)
	}
	existing, err := s.ExistingPoints(ctx, codes)
	if err != nil {
		return 0, 0, err
	}
	byCode := make(map[string]*point.Point, len(existing))
	for i := range existing {
		byCode[existing[i].DeviceCode] = &existing[i]
	}
	created, updated := 0, 0
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, r := range rows {
			cols := map[string]any{
				"zone":            r.Zone,
				"warehouse":       r.Warehouse,
				"point_type":      r.PointType,
				"unit":            r.Unit,
				"protocol":        r.Protocol,
				"address":         r.Address,
				"value_range":     r.ValueRange,
				"sample_interval": r.Interval,
				"alarm_high":      r.AlarmHigh,
				"enabled":         r.Enabled,
			}
			if cur, ok := byCode[r.DeviceCode]; ok {
				if err := tx.Model(&point.Point{}).Where("id = ?", int64(cur.ID)).Updates(cols).Error; err != nil {
					return err
				}
				updated++
				continue
			}
			m := r
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
			created++
		}
		return nil
	})
	return created, updated, err
}

// DeletePoints 批量删除点表（不存在的 ID 忽略）。
func (s *Service) DeletePoints(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&point.Point{}).Error
}

// pointForm 是导入请求体的单条点表；Enabled 用指针以区分「未传 = 启用」。
type pointForm struct {
	DeviceCode string   `json:"deviceCode"`
	Zone       string   `json:"zone"`
	Warehouse  string   `json:"warehouse"`
	PointType  string   `json:"pointType"`
	Unit       string   `json:"unit"`
	Protocol   string   `json:"protocol"`
	Address    string   `json:"address"`
	Range      string   `json:"range"`
	Interval   string   `json:"interval"`
	AlarmHigh  *float64 `json:"alarmHigh"`
	Enabled    *bool    `json:"enabled"`
}

// normalizeForms 校验并归一化导入数据：裁剪空白、必填校验、文件内 device_code 去重。
func normalizeForms(forms []pointForm) ([]point.Point, error) {
	out := make([]point.Point, 0, len(forms))
	seen := make(map[string]int, len(forms))
	for i, f := range forms {
		code := strings.TrimSpace(f.DeviceCode)
		ptype := strings.TrimSpace(f.PointType)
		if code == "" {
			return nil, fmt.Errorf("第 %d 条 device_code 不能为空", i+1)
		}
		if ptype == "" {
			return nil, fmt.Errorf("第 %d 条 point_type 不能为空", i+1)
		}
		if prev, dup := seen[code]; dup {
			return nil, fmt.Errorf("第 %d 条 device_code %q 与第 %d 条重复", i+1, code, prev)
		}
		seen[code] = i + 1
		enabled := true
		if f.Enabled != nil {
			enabled = *f.Enabled
		}
		out = append(out, point.Point{
			DeviceCode: code,
			Zone:       strings.TrimSpace(f.Zone),
			Warehouse:  strings.TrimSpace(f.Warehouse),
			PointType:  ptype,
			Unit:       strings.TrimSpace(f.Unit),
			Protocol:   strings.TrimSpace(f.Protocol),
			Address:    strings.TrimSpace(f.Address),
			ValueRange: strings.TrimSpace(f.Range),
			Interval:   strings.TrimSpace(f.Interval),
			AlarmHigh:  f.AlarmHigh,
			Enabled:    enabled,
		})
	}
	if len(out) == 0 {
		return nil, point.ErrEmpty
	}
	return out, nil
}

// ListPoints GET /devices/points
func (h *Handler) ListPoints(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := PointQuery{
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		Zone:      strings.TrimSpace(c.Query("zone")),
		Warehouse: strings.TrimSpace(c.Query("warehouse")),
		Protocol:  strings.TrimSpace(c.Query("protocol")),
		Page:      page,
		PageSize:  size,
	}
	list, total, err := h.svc.ListPoints(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// ImportPoints POST /devices/points/import
// 请求体二选一：{"csv":"device_code,zone,...\n..."}（点表模板直接粘贴）或 {"points":[{...}]}。
func (h *Handler) ImportPoints(c *gin.Context) {
	var body struct {
		CSV    string      `json:"csv"`
		Points []pointForm `json:"points"`
	}
	if !response.BindJSON(c, &body) {
		return
	}
	var (
		rows []point.Point
		err  error
	)
	if strings.TrimSpace(body.CSV) != "" {
		rows, err = point.ParseCSV(strings.NewReader(body.CSV))
	} else {
		rows, err = normalizeForms(body.Points)
	}
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	created, updated, err := h.svc.ImportPoints(c.Request.Context(), rows)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"created": created, "updated": updated, "total": created + updated})
}

// DeletePoints DELETE /devices/points?ids=1,2
func (h *Handler) DeletePoints(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeletePoints(c.Request.Context(), ids))
}

// PointTemplate GET /devices/points/template：下载点表模板（CSV，含表头与示例行）。
func (h *Handler) PointTemplate(c *gin.Context) {
	writeCSV(c, "device-points-template.csv", point.TemplateCSV())
}

// ExportPoints GET /devices/points/export：按当前筛选导出点表 CSV。
func (h *Handler) ExportPoints(c *gin.Context) {
	q := PointQuery{
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		Zone:      strings.TrimSpace(c.Query("zone")),
		Warehouse: strings.TrimSpace(c.Query("warehouse")),
		Protocol:  strings.TrimSpace(c.Query("protocol")),
	}
	rows, err := h.svc.ExportPoints(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var buf bytes.Buffer
	if err := point.EncodeCSV(&buf, rows); err != nil {
		response.Fail(c, response.Internal())
		return
	}
	writeCSV(c, "device-points.csv", buf.String())
}

// writeCSV 输出 CSV 附件：加 UTF-8 BOM，便于 Excel 直接识别中文。
func writeCSV(c *gin.Context, filename, content string) {
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", append([]byte{0xEF, 0xBB, 0xBF}, []byte(content)...))
}

// PointLibrary GET /devices/points/library：标准点表库（只读样例，依据 LS/T 标准整理，待甲方确认）。
func (h *Handler) PointLibrary(c *gin.Context) {
	lib := point.Library()
	type tplView struct {
		Key    string      `json:"key"`
		Name   string      `json:"name"`
		Basis  string      `json:"basis"`
		Count  int         `json:"count"`
		Points []PointView `json:"points"`
	}
	out := make([]tplView, 0, len(lib))
	total := 0
	for _, tpl := range lib {
		pts := make([]PointView, 0, len(tpl.Points))
		for i := range tpl.Points {
			pts = append(pts, toPointView(&tpl.Points[i]))
		}
		out = append(out, tplView{Key: tpl.Key, Name: tpl.Name, Basis: tpl.Basis, Count: len(pts), Points: pts})
		total += len(pts)
	}
	response.OK(c, gin.H{"templates": out, "total": total})
}

// PointLibraryCSV GET /devices/points/library/export：下载标准点表库 CSV（首列 template 为分组标注）。
func (h *Handler) PointLibraryCSV(c *gin.Context) {
	writeCSV(c, "device-points-library.csv", point.LibraryCSV())
}
