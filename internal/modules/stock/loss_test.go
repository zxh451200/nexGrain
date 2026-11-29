package stock

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func baseInput() LossSurplusInput {
	return LossSurplusInput{
		InQty: 1000000, InMoisture: 14, InImpurity: 1.5,
		FlatMoisture: 12.5, FlatImpurity: 1.0,
		OutMoisture: 12.5, OutImpurity: 1.0,
		OutQty: 970000, NaturalLossRate: 0.2,
	}
}

func TestInProcessWaterImpurityAndFlatQty(t *testing.T) {
	in := baseInput()
	m, im, tot := InProcessWaterImpurity(in)
	if !approx(m, 17142.857) {
		t.Fatalf("入库过程水分减量 = %v", m)
	}
	if !approx(im, 5050.505) {
		t.Fatalf("入库过程杂质减量 = %v", im)
	}
	if !approx(tot, m+im) {
		t.Fatalf("入库过程水杂减量 = %v", tot)
	}
	r := ComputeLossSurplus(in)
	if !approx(r.FlatQty, 977806.638) {
		t.Fatalf("平仓数量 = %v", r.FlatQty)
	}
}

func TestInProcessGainRoundedToZero(t *testing.T) {
	in := LossSurplusInput{InQty: 1000, InMoisture: 12, InImpurity: 1, FlatMoisture: 13, FlatImpurity: 1.2}
	m, im, tot := InProcessWaterImpurity(in)
	if m != 0 || im != 0 || tot != 0 {
		t.Fatalf("增量应按零计，得 %v %v %v", m, im, tot)
	}
}

func TestStorageWaterImpurityGain(t *testing.T) {
	in := LossSurplusInput{FlatMoisture: 12.5, FlatImpurity: 1.0, OutMoisture: 13.5, OutImpurity: 1.3}
	mn, imn, wl, wg := StorageWaterImpurity(500000, in)
	if mn >= 0 {
		t.Fatalf("储存过程水分净额应为增量（负）: %v", mn)
	}
	if imn != 0 {
		t.Fatalf("出库杂质大于平仓杂质时杂质增量按零计: %v", imn)
	}
	if wl != 0 {
		t.Fatalf("水杂减量应为 0: %v", wl)
	}
	if wg <= 0 {
		t.Fatalf("水杂增量应大于 0: %v", wg)
	}
}

func TestOilExcluded(t *testing.T) {
	in := baseInput()
	in.IsOil = true
	r := ComputeLossSurplus(in)
	if r.InProcessWaterImpurityLoss != 0 || r.StorageWaterImpurityLoss != 0 || r.StorageWaterImpurityGain != 0 {
		t.Fatalf("食用植物油不计水杂减增量: %+v", r)
	}
	if !approx(r.FlatQty, in.InQty) {
		t.Fatalf("平仓数量应等于入库数量: %v", r.FlatQty)
	}
}

func TestLossCaseOne(t *testing.T) {
	in := baseInput()
	in.OutMoisture = 11.5
	r := ComputeLossSurplus(in)
	if r.Verdict != "loss" || r.LossClause != "一" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.LossClause)
	}
	if r.ExcessLoss != 0 {
		t.Fatalf("超耗应为 0: %v", r.ExcessLoss)
	}
	if !approx(r.ReasonableLoss, r.StorageLoss) {
		t.Fatalf("合理损耗应等于储存损耗: %v %v", r.ReasonableLoss, r.StorageLoss)
	}
}

func TestLossCaseTwoReasonable(t *testing.T) {
	in := baseInput()
	in.OutQty = 976000
	r := ComputeLossSurplus(in)
	if r.Verdict != "loss" || r.LossClause != "二" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.LossClause)
	}
	if !approx(r.NaturalLoss, r.StorageLoss) || r.NaturalLoss > r.NaturalLossQuota {
		t.Fatalf("naturalLoss=%v quota=%v", r.NaturalLoss, r.NaturalLossQuota)
	}
	if r.ExcessLoss != 0 {
		t.Fatalf("超耗应为 0: %v", r.ExcessLoss)
	}
}

func TestLossCaseTwoExcess(t *testing.T) {
	in := baseInput()
	in.OutQty = 960000
	r := ComputeLossSurplus(in)
	if r.Verdict != "loss" || r.LossClause != "二" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.LossClause)
	}
	want := r.StorageLoss - r.StorageWaterImpurityLoss - r.NaturalLossQuota
	if !approx(r.ExcessLoss, round3(want)) {
		t.Fatalf("超耗 = %v 期望 %v", r.ExcessLoss, want)
	}
}

func TestLossCaseThreeWithWaterGain(t *testing.T) {
	in := baseInput()
	in.OutMoisture = 13.5
	in.OutQty = 970000
	r := ComputeLossSurplus(in)
	if r.Verdict != "loss" || r.LossClause != "三" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.LossClause)
	}
	if !approx(r.NaturalLoss, r.StorageLoss) {
		t.Fatalf("情形三应把储存损耗全部认定为保管自然损耗: %v %v", r.NaturalLoss, r.StorageLoss)
	}
	want := r.StorageLoss - r.NaturalLossQuota
	if !approx(r.ExcessLoss, round3(want)) {
		t.Fatalf("超耗 = %v 期望 %v", r.ExcessLoss, want)
	}
}

func TestSurplusCaseOne(t *testing.T) {
	in := baseInput()
	in.OutMoisture = 13.5
	in.OutQty = 985000
	r := ComputeLossSurplus(in)
	if r.Verdict != "surplus" || r.SurplusClause != "一" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.SurplusClause)
	}
	if r.ExcessSurplus != 0 {
		t.Fatalf("超合理溢余应为 0: %v", r.ExcessSurplus)
	}
}

func TestSurplusCaseTwo(t *testing.T) {
	in := baseInput()
	in.OutMoisture = 13.5
	in.OutQty = 995000
	r := ComputeLossSurplus(in)
	if r.Verdict != "surplus" || r.SurplusClause != "二" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.SurplusClause)
	}
	want := r.StorageSurplus - r.StorageWaterImpurityGain
	if !approx(r.ExcessSurplus, round3(want)) {
		t.Fatalf("超合理溢余 = %v 期望 %v", r.ExcessSurplus, want)
	}
}

func TestSurplusCaseThreeWithWaterLoss(t *testing.T) {
	in := baseInput()
	in.OutMoisture = 11.5
	in.OutQty = 990000
	r := ComputeLossSurplus(in)
	if r.Verdict != "surplus" || r.SurplusClause != "三" {
		t.Fatalf("verdict=%s clause=%s", r.Verdict, r.SurplusClause)
	}
	if !approx(r.ExcessSurplus, r.StorageSurplus) || r.ReasonableSurplus != 0 {
		t.Fatalf("溢余但出现水杂减量应全部为超合理溢余: %v", r.ExcessSurplus)
	}
}

func TestNaturalLossQuotaAndStandardQty(t *testing.T) {
	if !approx(NaturalLossQuota(1000000, 0.2), 2000) {
		t.Fatalf("保管自然损耗定额 = %v", NaturalLossQuota(1000000, 0.2))
	}
	if !approx(StandardQty(1000, 13.5, 12.5), 988.571) {
		t.Fatalf("折算标准品数量 = %v", StandardQty(1000, 13.5, 12.5))
	}
}

func TestRateBandsComplete(t *testing.T) {
	bands := rateBands()
	if len(bands) != 4 {
		t.Fatalf("参考定额分段应为 4 段: %d", len(bands))
	}
	for _, b := range bands {
		if b.Label == "" || b.Rate <= 0 {
			t.Fatalf("分段非法: %+v", b)
		}
	}
}
