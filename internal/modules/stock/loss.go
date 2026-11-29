package stock

import "math"

// 本文件实现政策性粮食储存损耗溢余核算，口径与公式依据：
// 国粮仓规〔2025〕296 号《政策性粮食损耗溢余管理办法》（2026-01-01 施行）。
// 归档原文见 docs-biz/references/78_国粮仓规2025-296号_政策性粮食损耗溢余管理办法.doc；
// 摘录见 docs-biz/10 §6 与本模块测试。所有公式为纯函数，便于单测与跨端一致。

// LossSurplusInput 是一条货位 / 批次粮食的出入库检斤计量与水杂检验值（数量单位公斤，水杂单位 %）。
type LossSurplusInput struct {
	InQty           float64 `json:"inQty"`
	InMoisture      float64 `json:"inMoisture"`
	InImpurity      float64 `json:"inImpurity"`
	FlatMoisture    float64 `json:"flatMoisture"`
	FlatImpurity    float64 `json:"flatImpurity"`
	OutMoisture     float64 `json:"outMoisture"`
	OutImpurity     float64 `json:"outImpurity"`
	OutQty          float64 `json:"outQty"`
	IsOil           bool    `json:"isOil"`
	NaturalLossRate float64 `json:"naturalLossRate"`
}

// LossSurplusResult 是核算结果（数量单位公斤，比率单位 %）。
type LossSurplusResult struct {
	InProcessMoistureLoss      float64 `json:"inProcessMoistureLoss"`
	InProcessImpurityLoss      float64 `json:"inProcessImpurityLoss"`
	InProcessWaterImpurityLoss float64 `json:"inProcessWaterImpurityLoss"`
	FlatQty                    float64 `json:"flatQty"`
	StorageMoistureNet         float64 `json:"storageMoistureNet"`
	StorageImpurityNet         float64 `json:"storageImpurityNet"`
	StorageWaterImpurityLoss   float64 `json:"storageWaterImpurityLoss"`
	StorageWaterImpurityGain   float64 `json:"storageWaterImpurityGain"`
	StorageLoss                float64 `json:"storageLoss"`
	StorageLossRate            float64 `json:"storageLossRate"`
	NaturalLoss                float64 `json:"naturalLoss"`
	NaturalLossQuota           float64 `json:"naturalLossQuota"`
	ReasonableLoss             float64 `json:"reasonableLoss"`
	ExcessLoss                 float64 `json:"excessLoss"`
	StorageSurplus             float64 `json:"storageSurplus"`
	ReasonableSurplus          float64 `json:"reasonableSurplus"`
	ExcessSurplus              float64 `json:"excessSurplus"`
	Verdict                    string  `json:"verdict"`
	LossClause                 string  `json:"lossClause"`
	SurplusClause              string  `json:"surplusClause"`
}

// waterImpurityDelta 计算「数量 ×（a% − b%）/（1 − b%）」形式的水分或杂质减量（第七、八条）。
// a 为初始检验值、b 为后续检验值；返回值 >0 为减量、<0 为增量。
func waterImpurityDelta(qty, a, b float64) float64 {
	den := 1 - b/100
	if den == 0 {
		return 0
	}
	return qty * (a - b) / 100 / den
}

// InProcessWaterImpurity 计算入库过程水分 / 杂质减量与合计（第七、九、十一条）。
func InProcessWaterImpurity(in LossSurplusInput) (moisture, impurity, total float64) {
	if in.IsOil {
		return 0, 0, 0
	}
	moisture = waterImpurityDelta(in.InQty, in.InMoisture, in.FlatMoisture)
	if moisture < 0 {
		moisture = 0
	}
	impurity = waterImpurityDelta(in.InQty, in.InImpurity, in.FlatImpurity)
	if impurity < 0 {
		impurity = 0
	}
	return moisture, impurity, moisture + impurity
}

// StorageWaterImpurity 计算储存过程水分 / 杂质净额与水杂减量 / 增量（第八、九、十一条）。
// 净额 >0 为减量、<0 为增量；出库杂质大于平仓杂质时杂质增量按零计。
func StorageWaterImpurity(flatQty float64, in LossSurplusInput) (moisture, impurity, loss, gain float64) {
	if in.IsOil {
		return 0, 0, 0, 0
	}
	moisture = waterImpurityDelta(flatQty, in.FlatMoisture, in.OutMoisture)
	impurity = waterImpurityDelta(flatQty, in.FlatImpurity, in.OutImpurity)
	if in.OutImpurity > in.FlatImpurity {
		impurity = 0
	}
	net := moisture + impurity
	if net >= 0 {
		loss = net
	} else {
		gain = -net
	}
	return moisture, impurity, loss, gain
}

// NaturalLossQuota 保管自然损耗定额 = 粮食平仓数量 × 保管定额自然损耗率（附件第 8 条）。
func NaturalLossQuota(flatQty, ratePercent float64) float64 {
	return flatQty * ratePercent / 100
}

// StandardQty 折算成标准品数量 = 检斤计量实物数量 ×（1 − 实测水杂%）/（1 − 标准水杂%）（附件第 9 条）。
func StandardQty(qty, actualWaterImpurity, standardWaterImpurity float64) float64 {
	den := 1 - standardWaterImpurity/100
	if den == 0 {
		return 0
	}
	return qty * (1 - actualWaterImpurity/100) / den
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// ComputeLossSurplus 按 296 号第七至二十一条完成一次储存损耗溢余核算。
func ComputeLossSurplus(in LossSurplusInput) LossSurplusResult {
	var r LossSurplusResult
	ml, il, tot := InProcessWaterImpurity(in)
	r.InProcessMoistureLoss = round3(ml)
	r.InProcessImpurityLoss = round3(il)
	r.InProcessWaterImpurityLoss = round3(tot)
	r.FlatQty = round3(in.InQty - tot)

	mn, imn, wl, wg := StorageWaterImpurity(r.FlatQty, in)
	r.StorageMoistureNet = round3(mn)
	r.StorageImpurityNet = round3(imn)
	r.StorageWaterImpurityLoss = round3(wl)
	r.StorageWaterImpurityGain = round3(wg)

	diff := r.FlatQty - in.OutQty
	if r.FlatQty > 0 {
		r.StorageLossRate = round3(diff / r.FlatQty * 100)
	}
	r.NaturalLossQuota = round3(NaturalLossQuota(r.FlatQty, in.NaturalLossRate))

	switch {
	case diff > 0:
		r.Verdict = "loss"
		r.StorageLoss = round3(diff)
		judgeLoss(&r, diff)
	case diff < 0:
		r.Verdict = "surplus"
		r.StorageSurplus = round3(-diff)
		judgeSurplus(&r)
	default:
		r.Verdict = "balanced"
	}
	return r
}

// judgeLoss 按第十四条判定储存损耗（情形一 / 二 / 三）。
func judgeLoss(r *LossSurplusResult, diff float64) {
	switch {
	case diff <= r.StorageWaterImpurityLoss:
		r.LossClause = "一"
		r.ReasonableLoss = r.StorageLoss
	case r.StorageWaterImpurityGain > 0:
		r.LossClause = "三"
		r.NaturalLoss = r.StorageLoss
		if r.NaturalLoss <= r.NaturalLossQuota {
			r.ReasonableLoss = r.StorageLoss
		} else {
			r.ReasonableLoss = r.NaturalLossQuota
			r.ExcessLoss = round3(diff - r.NaturalLossQuota)
		}
	default:
		r.LossClause = "二"
		r.NaturalLoss = round3(diff - r.StorageWaterImpurityLoss)
		if r.NaturalLoss <= r.NaturalLossQuota {
			r.ReasonableLoss = r.StorageLoss
		} else {
			r.ReasonableLoss = round3(r.StorageWaterImpurityLoss + r.NaturalLossQuota)
			r.ExcessLoss = round3(diff - r.StorageWaterImpurityLoss - r.NaturalLossQuota)
		}
	}
}

// judgeSurplus 按第二十一条判定储存溢余（情形一 / 二 / 三）。
func judgeSurplus(r *LossSurplusResult) {
	switch {
	case r.StorageWaterImpurityLoss > 0:
		r.SurplusClause = "三"
		r.ExcessSurplus = r.StorageSurplus
	case r.StorageSurplus <= r.StorageWaterImpurityGain:
		r.SurplusClause = "一"
		r.ReasonableSurplus = r.StorageSurplus
	default:
		r.SurplusClause = "二"
		r.ReasonableSurplus = r.StorageWaterImpurityGain
		r.ExcessSurplus = round3(r.StorageSurplus - r.StorageWaterImpurityGain)
	}
}
