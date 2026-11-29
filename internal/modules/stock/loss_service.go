package stock

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"nextgrain--git/pkg/idgen"
)

// NaturalLossRateBand 是保管定额自然损耗率参考分段。296 号仅规定「按《粮油仓储管理办法》
// 《政府储备粮食仓储管理办法》等规定执行」，归档原文未给出具体数值，故此处为参考口径，
// Confirmed=false，需甲方 / 属地确认，验收以属地最新办法为准。
type NaturalLossRateBand struct {
	Label     string  `json:"label"`
	Rate      float64 `json:"rate"`
	Confirmed bool    `json:"confirmed"`
}

// LossSurplusSpec 是核算口径说明（来源 / 公式 / 参考定额率 / 符号约定）。
type LossSurplusSpec struct {
	Source         string                `json:"source"`
	Formula        []string              `json:"formula"`
	RateBands      []NaturalLossRateBand `json:"rateBands"`
	SignConvention string                `json:"signConvention"`
	OilExcluded    string                `json:"oilExcluded"`
	Disclaimer     string                `json:"disclaimer"`
}

func lossSurplusSpec() LossSurplusSpec {
	return LossSurplusSpec{
		Source: "国粮仓规〔2025〕296 号《政策性粮食损耗溢余管理办法》（2026-01-01 施行）",
		Formula: []string{
			"入库过程水分减量 = 入库数量 ×（入库水分 − 平仓水分）/（1 − 平仓水分）",
			"入库过程杂质减量 = 入库数量 ×（入库杂质 − 平仓杂质）/（1 − 平仓杂质）",
			"粮食平仓数量 = 入库数量 − 入库过程水杂减量",
			"储存过程水分减量 = 平仓数量 ×（平仓水分 − 出库水分）/（1 − 出库水分）",
			"粮食储存损耗 = 平仓数量 − 出库数量",
			"粮食储存损耗率 =（平仓数量 − 出库数量）/ 平仓数量 × 100%",
			"粮食储存溢余 = 出库数量 − 平仓数量",
			"保管自然损耗定额 = 平仓数量 × 保管定额自然损耗率",
		},
		RateBands:      rateBands(),
		SignConvention: "损溢数量：损耗为正数、溢余为负数（与 2020 数据互通共享规范 1208 损溢单一致）",
		OilExcluded:    "食用植物油不计水杂减（增）量（第十一条）；定量包装成品粮油原则上不计储存损耗和溢余（第三十一条）",
		Disclaimer:     "保管定额自然损耗率按《粮油仓储管理办法》《政府储备粮食仓储管理办法》及属地规定执行，本参考值待甲方 / 属地确认",
	}
}

func rateBands() []NaturalLossRateBand {
	return []NaturalLossRateBand{
		{Label: "储存 6 个月以内", Rate: 0.1, Confirmed: false},
		{Label: "储存 6 至 12 个月", Rate: 0.15, Confirmed: false},
		{Label: "储存 12 至 24 个月", Rate: 0.2, Confirmed: false},
		{Label: "储存 24 个月以上", Rate: 0.3, Confirmed: false},
	}
}

func lossToView(m *StockLossSurplus) LossSurplusView {
	return LossSurplusView{
		ID:                m.ID,
		Warehouse:         m.Warehouse,
		PositionCode:      m.PositionCode,
		BatchNo:           m.BatchNo,
		GrainType:         m.GrainType,
		BizDate:           m.BizDate,
		InQty:             m.InQty,
		OutQty:            m.OutQty,
		FlatQty:           m.FlatQty,
		WaterImpurityLoss: m.WaterImpurityLoss,
		WaterImpurityGain: m.WaterImpurityGain,
		StorageLoss:       m.StorageLoss,
		StorageLossRate:   m.StorageLossRate,
		ReasonableLoss:    m.ReasonableLoss,
		ExcessLoss:        m.ExcessLoss,
		StorageSurplus:    m.StorageSurplus,
		ReasonableSurplus: m.ReasonableSurplus,
		ExcessSurplus:     m.ExcessSurplus,
		Verdict:           m.Verdict,
		Reason:            m.Reason,
		Status:            m.Status,
		CreatedAt:         m.CreatedAt,
		UpdatedAt:         m.UpdatedAt,
	}
}

// LossSurplusSpec 返回核算口径（只读）。
func (s *Service) LossSurplusSpec(ctx context.Context) LossSurplusSpec { return lossSurplusSpec() }

// CreateLossSurplus 核算并落库生成损溢单。
func (s *Service) CreateLossSurplus(ctx context.Context, f LossSurplusForm) (*LossSurplusView, error) {
	r := ComputeLossSurplus(f.LossSurplusInput)
	t, err := parseTime(f.BizDate)
	if err != nil {
		return nil, badReq("invalid bizDate")
	}
	m := StockLossSurplus{
		Warehouse:         strings.TrimSpace(f.Warehouse),
		PositionCode:      strings.TrimSpace(f.PositionCode),
		BatchNo:           strings.TrimSpace(f.BatchNo),
		GrainType:         strings.TrimSpace(f.GrainType),
		Reason:            strings.TrimSpace(f.Reason),
		Status:            "confirmed",
		BizDate:           t,
		InQty:             f.InQty,
		OutQty:            f.OutQty,
		FlatQty:           r.FlatQty,
		InMoisture:        f.InMoisture,
		InImpurity:        f.InImpurity,
		FlatMoisture:      f.FlatMoisture,
		FlatImpurity:      f.FlatImpurity,
		OutMoisture:       f.OutMoisture,
		OutImpurity:       f.OutImpurity,
		NaturalLossRate:   f.NaturalLossRate,
		WaterImpurityLoss: r.StorageWaterImpurityLoss,
		WaterImpurityGain: r.StorageWaterImpurityGain,
		StorageLoss:       r.StorageLoss,
		StorageLossRate:   r.StorageLossRate,
		ReasonableLoss:    r.ReasonableLoss,
		ExcessLoss:        r.ExcessLoss,
		StorageSurplus:    r.StorageSurplus,
		ReasonableSurplus: r.ReasonableSurplus,
		ExcessSurplus:     r.ExcessSurplus,
		Verdict:           r.Verdict,
	}
	if err := s.db.WithContext(ctx).Create(&m).Error; err != nil {
		return nil, err
	}
	v := lossToView(&m)
	return &v, nil
}

// ListLossSurplus 分页列表，按 id 倒序。
func (s *Service) ListLossSurplus(ctx context.Context, q ListQuery) ([]LossSurplusView, int64, error) {
	base := s.db.WithContext(ctx).Model(&StockLossSurplus{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(warehouse LIKE ? OR grain_type LIKE ? OR batch_no LIKE ? OR position_code LIKE ?)", like, like, like, like)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []StockLossSurplus
	if err := base.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]LossSurplusView, len(rows))
	for i := range rows {
		out[i] = lossToView(&rows[i])
	}
	return out, total, nil
}

// DeleteLossSurplus 删除（不存在的 ID 忽略）。
func (s *Service) DeleteLossSurplus(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&StockLossSurplus{}).Error
}
