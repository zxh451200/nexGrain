package graincond

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/point"
)

// Ingest 把采集到的读数批量落库（P0 来源为模拟器）。
// 整批在**同一事务**内写入：中途失败整体回滚，避免留下半批采集数据（与写路径原子化口径一致）。
func (s *Service) Ingest(ctx context.Context, samples []Sample) (int, error) {
	n := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, sm := range samples {
			at := sm.At
			row := Graincond{Name: sm.Device, Warehouse: sm.Warehouse, Metric: sm.Metric, Value: sm.Value, Unit: sm.Unit, CollectedAt: &at}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Ingest POST /grainconds/ingest：触发一次采集并落库。
//
// 可选查询参数 collector 选择采集器（缺省 "simulator"，P0 行为不变）；未知名称返回 400。
// 选择真实驱动时，测点取自「设备点表」（表 device_point）：挑出启用且协议归属该驱动的点表。
func (h *Handler) Ingest(c *gin.Context) {
	ctx := c.Request.Context()
	col, err := h.pickCollector(ctx, strings.TrimSpace(c.Query("collector")))
	if err != nil {
		response.Fail(c, err)
		return
	}
	samples, err := col.Collect(ctx)
	if err != nil {
		response.Fail(c, response.Internal())
		return
	}
	n, err := h.svc.Ingest(ctx, samples)
	respond(c, gin.H{"source": col.Name(), "collected": n}, err)
}

// pickCollector 选择采集器：simulator / 缺省走模拟器；真实驱动则从设备点表装载测点。
// 没有可归属该驱动的启用测点时返回 400（而不是让驱动对着空测点空转）。
func (h *Handler) pickCollector(ctx context.Context, name string) (Collector, error) {
	if name == "" || name == "simulator" {
		return Simulator{}, nil
	}
	rows, err := h.svc.DriverPoints(ctx)
	if err != nil {
		return nil, response.Internal()
	}
	pts := point.ForDriver(rows, name)
	if len(pts) == 0 {
		return nil, response.BadRequest("error.bad_request").WithMsg("采集器 " + name + " 没有可用测点：请先在「设备点表」导入协议归属该驱动的启用测点")
	}
	return NewCollectorWithPoints(name, pts)
}

// Collectors GET /grainconds/collectors：返回可用采集器名列表（"simulator" + 驱动注册表）
// 与各驱动可用测点数（来自设备点表）。
func (h *Handler) Collectors(c *gin.Context) {
	counts, err := h.svc.DriverPointCounts(c.Request.Context())
	if err != nil {
		response.Fail(c, response.Internal())
		return
	}
	response.OK(c, gin.H{"collectors": AvailableCollectors(), "pointCounts": counts})
}
