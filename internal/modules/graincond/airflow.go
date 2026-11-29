package graincond

import (
	"errors"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/airflow"
)

// AirflowSim POST /grainconds/airflow-sim：通风气流仿真（只读干跑，不落库、不下发）。
// 请求体即 airflow.Config；成功返回 airflow.Result。
// 权限沿用 graincond:list；参数绑定失败或配置非法（尺寸非正、风量为负）返回 400。
func (h *Handler) AirflowSim(c *gin.Context) {
	var cfg airflow.Config
	if !response.BindJSON(c, &cfg) {
		return
	}
	res, err := airflow.Simulate(cfg)
	if err != nil {
		if errors.Is(err, airflow.ErrBadConfig) {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}
