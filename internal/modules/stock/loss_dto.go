package stock

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// LossSurplusView 是损溢单列表 / 详情的返回表示（ID 为字符串）。
type LossSurplusView struct {
	ID                idgen.ID   `json:"id"`
	Warehouse         string     `json:"warehouse"`
	PositionCode      string     `json:"positionCode"`
	BatchNo           string     `json:"batchNo"`
	GrainType         string     `json:"grainType"`
	BizDate           *time.Time `json:"bizDate"`
	InQty             float64    `json:"inQty"`
	OutQty            float64    `json:"outQty"`
	FlatQty           float64    `json:"flatQty"`
	WaterImpurityLoss float64    `json:"waterImpurityLoss"`
	WaterImpurityGain float64    `json:"waterImpurityGain"`
	StorageLoss       float64    `json:"storageLoss"`
	StorageLossRate   float64    `json:"storageLossRate"`
	ReasonableLoss    float64    `json:"reasonableLoss"`
	ExcessLoss        float64    `json:"excessLoss"`
	StorageSurplus    float64    `json:"storageSurplus"`
	ReasonableSurplus float64    `json:"reasonableSurplus"`
	ExcessSurplus     float64    `json:"excessSurplus"`
	Verdict           string     `json:"verdict"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// LossSurplusForm 是生成损溢单的请求体：核算输入（内嵌）+ 单据头。
type LossSurplusForm struct {
	LossSurplusInput
	Warehouse    string  `json:"warehouse" binding:"required,max=255"`
	GrainType    string  `json:"grainType" binding:"max=255"`
	PositionCode string  `json:"positionCode" binding:"max=64"`
	BatchNo      string  `json:"batchNo" binding:"max=64"`
	BizDate      *string `json:"bizDate"`
	Reason       string  `json:"reason" binding:"max=400"`
}
