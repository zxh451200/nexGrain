// Package modules 汇总业务模块。每个业务模块在自己包的 init() 里调用 core.RegisterBuiltin，
// 标记行之间的空导入由 `nexadmin add module` 维护，请勿手改；cmd/server/main.go 已空导入本包。
package modules

import (
	// nexadmin:modules:begin
	_ "nextgrain--git/internal/modules/alarm"
	_ "nextgrain--git/internal/modules/base"
	_ "nextgrain--git/internal/modules/calib"
	_ "nextgrain--git/internal/modules/control"
	_ "nextgrain--git/internal/modules/device"
	_ "nextgrain--git/internal/modules/docseal"
	_ "nextgrain--git/internal/modules/door"
	_ "nextgrain--git/internal/modules/duty"
	_ "nextgrain--git/internal/modules/emergency"
	_ "nextgrain--git/internal/modules/energy"
	_ "nextgrain--git/internal/modules/graincond"
	_ "nextgrain--git/internal/modules/grainqa"
	_ "nextgrain--git/internal/modules/kb"
	_ "nextgrain--git/internal/modules/masterdata"
	_ "nextgrain--git/internal/modules/monitor"
	_ "nextgrain--git/internal/modules/patrol"
	_ "nextgrain--git/internal/modules/pesticide"
	_ "nextgrain--git/internal/modules/quality"
	_ "nextgrain--git/internal/modules/quantity"
	_ "nextgrain--git/internal/modules/regreport"
	_ "nextgrain--git/internal/modules/report"
	_ "nextgrain--git/internal/modules/safety"
	_ "nextgrain--git/internal/modules/scheduler"
	_ "nextgrain--git/internal/modules/security"
	_ "nextgrain--git/internal/modules/stock"
	_ "nextgrain--git/internal/modules/stockio"
	_ "nextgrain--git/internal/modules/videoai"
	_ "nextgrain--git/internal/modules/videolink"
	_ "nextgrain--git/internal/modules/workbench"
	_ "nextgrain--git/internal/modules/workflow"
	// nexadmin:modules:end
)
