package graincond

import (
	"context"

	"nextgrain--git/internal/x/point"
)

// DriverPoints 读取当前租户内启用的测点（点表），供采集侧装载寻址。
// 点表的录入 / 导入 / 导出由 device 模块负责（业务表 device_point）。
func (s *Service) DriverPoints(ctx context.Context) ([]point.Point, error) {
	var rows []point.Point
	err := s.db.WithContext(ctx).Where("enabled = ?", true).Order("device_code ASC").Find(&rows).Error
	return rows, err
}

// DriverPointCounts 统计各驱动可用测点数（采集器枚举接口展示用）。
func (s *Service) DriverPointCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.DriverPoints(ctx)
	if err != nil {
		return nil, err
	}
	return point.CountByDriver(rows), nil
}
