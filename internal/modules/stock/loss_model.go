package stock

import (
	"time"

	"nextgrain--git/core/database"
)

// StockLossSurplus 是损溢单：一条货位 / 批次粮食的储存损耗溢余核算与处置记录（表 stock_loss_surplus）。
type StockLossSurplus struct {
	database.TenantModel
	Warehouse         string     `gorm:"column:warehouse"`
	PositionCode      string     `gorm:"column:position_code"`
	BatchNo           string     `gorm:"column:batch_no"`
	GrainType         string     `gorm:"column:grain_type"`
	BizDate           *time.Time `gorm:"column:biz_date"`
	InQty             float64    `gorm:"column:in_qty"`
	OutQty            float64    `gorm:"column:out_qty"`
	FlatQty           float64    `gorm:"column:flat_qty"`
	InMoisture        float64    `gorm:"column:in_moisture"`
	InImpurity        float64    `gorm:"column:in_impurity"`
	FlatMoisture      float64    `gorm:"column:flat_moisture"`
	FlatImpurity      float64    `gorm:"column:flat_impurity"`
	OutMoisture       float64    `gorm:"column:out_moisture"`
	OutImpurity       float64    `gorm:"column:out_impurity"`
	NaturalLossRate   float64    `gorm:"column:natural_loss_rate"`
	WaterImpurityLoss float64    `gorm:"column:water_impurity_loss"`
	WaterImpurityGain float64    `gorm:"column:water_impurity_gain"`
	StorageLoss       float64    `gorm:"column:storage_loss"`
	StorageLossRate   float64    `gorm:"column:storage_loss_rate"`
	ReasonableLoss    float64    `gorm:"column:reasonable_loss"`
	ExcessLoss        float64    `gorm:"column:excess_loss"`
	StorageSurplus    float64    `gorm:"column:storage_surplus"`
	ReasonableSurplus float64    `gorm:"column:reasonable_surplus"`
	ExcessSurplus     float64    `gorm:"column:excess_surplus"`
	Verdict           string     `gorm:"column:verdict"`
	Reason            string     `gorm:"column:reason"`
	Status            string     `gorm:"column:status"`
}

func (StockLossSurplus) TableName() string { return "stock_loss_surplus" }
