// Package airflow 是纯函数式的「通风气流仿真」工程简化模型：给定粮堆尺寸、粮种物性、
// 风道形式与风机参数，估算床层阻力、气流分布、死角与降温进程。
//
// 定位：用于培训 / 演示与趋势研判，非 CFD 替代。不做网格求解，只用工程经验公式
// （Kozeny-Carman 渗透率 + 几何权重）做近似，结论只宜作趋势参考，不作为设计或安全依据。
// 该包不依赖数据库、不依赖框架，全部为确定性纯函数：相同输入必然得到相同输出，
// 任何输入（含 NaN / 负数 / 极大值）都不会 panic。
package airflow

import (
	"errors"
	"math"
	"strings"
)

// DuctKind 是风道形式。
type DuctKind string

const (
	DuctFloor    DuctKind = "floor"    // 地槽：气流自底向上
	DuctSurface  DuctKind = "surface"  // 表面：气流自上向下
	DuctVertical DuctKind = "vertical" // 垂直管：气流沿管径向扩散
)

// ErrBadConfig 表示配置非法（尺寸非正、风量为负等）。
var ErrBadConfig = errors.New("airflow: bad config")

// 工程取值常量。
const (
	muAir      = 1.8e-5 // 空气动力黏度 Pa·s
	rhoAir     = 1.2    // 空气密度 kg/m³
	cpAir      = 1005.0 // 空气比热 J/(kg·K)
	cpGrain    = 1800.0 // 粮堆比热 J/(kg·K)（约 1.8 kJ/(kg·K)）
	gridXY     = 5      // 水平网格（X、Y 方向单元数）
	gridZMin   = 3      // 垂直方向最少单元
	gridZMax   = 8      // 垂直方向最多单元
	deadFactor = 0.2    // 速度低于 0.2*v 记为死角
	maxDead    = 40     // 死角列表上限
	maxCells   = 240    // 总单元数上限
)

// Config 是仿真输入配置。未提供的粮种物性（孔隙率 / 容重 / 等效粒径）由 Default 按粮种补齐。
type Config struct {
	LengthM       float64  `json:"lengthM"`       // 粮堆长度 m
	WidthM        float64  `json:"widthM"`        // 粮堆宽度 m
	HeightM       float64  `json:"heightM"`       // 粮堆高度 m
	Grain         string   `json:"grain"`         // 粮种（稻谷 / 小麦 / 玉米）
	Porosity      float64  `json:"porosity"`      // 孔隙率 ε，0-1
	BulkDensity   float64  `json:"bulkDensity"`   // 容重 kg/m³
	ParticleMM    float64  `json:"particleMM"`    // 等效粒径 mm
	Duct          DuctKind `json:"duct"`          // 风道形式
	DuctCount     int      `json:"ductCount"`     // 风道数量
	FanFlowM3H    float64  `json:"fanFlowM3H"`    // 风机风量 m³/h
	FanPressurePa float64  `json:"fanPressurePa"` // 风机全压 Pa
	AirTempC      float64  `json:"airTempC"`      // 进风温度 ℃
	GrainTempC    float64  `json:"grainTempC"`    // 粮温 ℃
	TargetTempC   float64  `json:"targetTempC"`   // 目标温度 ℃
	MoisturePct   float64  `json:"moisturePct"`   // 水分 %
	DurationH     float64  `json:"durationH"`     // 通风时长 h
}

// Vector 是单个网格单元的气流矢量（X/Y/Z 为网格索引，其余为物理量）。
type Vector struct {
	X     int     `json:"x"`
	Y     int     `json:"y"`
	Z     int     `json:"z"`
	VX    float64 `json:"vx"`
	VY    float64 `json:"vy"`
	VZ    float64 `json:"vz"`
	Speed float64 `json:"speed"`
}

// DeadZone 是低速死角单元。
type DeadZone struct {
	X     int     `json:"x"`
	Y     int     `json:"y"`
	Z     int     `json:"z"`
	Speed float64 `json:"speed"`
}

// Result 是一次仿真的结果。
type Result struct {
	GridX               int        `json:"gridX"`
	GridY               int        `json:"gridY"`
	GridZ               int        `json:"gridZ"`
	AvgSpeed            float64    `json:"avgSpeed"`            // 平均表观风速 m/s
	MaxSpeed            float64    `json:"maxSpeed"`            // 最大风速 m/s
	AirflowM3H          float64    `json:"airflowM3H"`          // 可达风量 m³/h
	PressureDropPa      float64    `json:"pressureDropPa"`      // 床层阻力 Pa
	FanPressurePa       float64    `json:"fanPressurePa"`       // 风机全压 Pa（回显输入）
	AchievableFlowRatio float64    `json:"achievableFlowRatio"` // 可达风量比 0-1
	Efficiency          float64    `json:"efficiency"`          // 气流效率 0-1（1-死角占比）
	CoolingHours        float64    `json:"coolingHours"`        // 预计冷却时长 h
	PredictedTempC      float64    `json:"predictedTempC"`      // 通风后预测粮温 ℃
	FrontHeightM        float64    `json:"frontHeightM"`        // 冷却前沿高度 m
	Vectors             []Vector   `json:"vectors"`             // 速度场
	DeadZones           []DeadZone `json:"deadZones"`           // 低速死角（最多 40 条）
	Warnings            []string   `json:"warnings"`            // 中文提示
}

// grainProps 是粮种默认物性。
type grainProps struct {
	porosity    float64
	bulkDensity float64
	particleMM  float64
}

// grainPresets 按粮种给出默认孔隙率 / 容重 / 等效粒径（工程参考值）。
var grainPresets = map[string]grainProps{
	"稻谷":    {porosity: 0.52, bulkDensity: 560, particleMM: 7.0},
	"小麦":    {porosity: 0.40, bulkDensity: 760, particleMM: 4.0},
	"玉米":    {porosity: 0.45, bulkDensity: 720, particleMM: 8.0},
	"paddy": {porosity: 0.52, bulkDensity: 560, particleMM: 7.0},
	"wheat": {porosity: 0.40, bulkDensity: 760, particleMM: 4.0},
	"corn":  {porosity: 0.45, bulkDensity: 720, particleMM: 8.0},
	"maize": {porosity: 0.45, bulkDensity: 720, particleMM: 8.0},
}

// defaultGrainProps 是未识别粮种时的兜底物性。
var defaultGrainProps = grainProps{porosity: 0.45, bulkDensity: 700, particleMM: 6.0}

// Default 用粮种默认物性补齐未提供的字段（孔隙率 / 容重 / 等效粒径 <= 0 视为未提供），
// 并把未指定的风道形式、风道数量补成合理缺省。只补空值，不覆盖调用方显式给出的值。
func Default(cfg Config) Config {
	p, ok := grainPresets[strings.TrimSpace(cfg.Grain)]
	if !ok {
		p = defaultGrainProps
	}
	if !(cfg.Porosity > 0) {
		cfg.Porosity = p.porosity
	}
	if !(cfg.BulkDensity > 0) {
		cfg.BulkDensity = p.bulkDensity
	}
	if !(cfg.ParticleMM > 0) {
		cfg.ParticleMM = p.particleMM
	}
	if cfg.Duct == "" {
		cfg.Duct = DuctFloor
	}
	if cfg.DuctCount < 1 {
		cfg.DuctCount = 1
	}
	return cfg
}

// Simulate 运行一次通风气流仿真。
//
// 算法（工程简化）：
//  1. 床层面积 A=L*W，表观风速 v=Q/(3600A)；
//  2. Kozeny-Carman 渗透率 k=dp²ε³/(180(1-ε)²)，床层阻力 ΔP=μHv/k；
//  3. ΔP 超过风机全压时按比例折算可达风量（AchievableFlowRatio），重算一次 v/ΔP；
//  4. 按风道形式用几何权重合成速度场，统计均值 / 峰值与死角；
//  5. 用热平衡估算冷却时长、预测粮温与冷却前沿高度。
//
// 配置非法（尺寸非正、风量为负）时返回 ErrBadConfig。
func Simulate(cfg Config) (Result, error) {
	cfg = Default(cfg)
	if !finitePositive(cfg.LengthM) || !finitePositive(cfg.WidthM) || !finitePositive(cfg.HeightM) {
		return Result{}, ErrBadConfig
	}
	if !finiteNonNeg(cfg.FanFlowM3H) {
		return Result{}, ErrBadConfig
	}

	warnings := make([]string, 0, 2)
	length, width, height := cfg.LengthM, cfg.WidthM, cfg.HeightM

	// 床层物性与表观风速。
	area := length * width
	flowM3S := cfg.FanFlowM3H / 3600.0
	porosity := clamp(cfg.Porosity, 0.05, 0.95) // 裁剪到合理开区间，避免除零
	dpM := cfg.ParticleMM / 1000.0
	oneMinus := 1.0 - porosity
	perm := (dpM * dpM) * (porosity * porosity * porosity) / (180.0 * oneMinus * oneMinus)
	if !(perm > 0) {
		perm = 1e-12
	}

	speed := flowM3S / area               // 表观风速 m/s
	drop := muAir * height * speed / perm // 床层阻力 Pa

	// 风机全压不足：按可达比例折算风量并重算一次。
	ratio := 1.0
	if drop > 0 && cfg.FanPressurePa < drop {
		if cfg.FanPressurePa <= 0 {
			ratio = 0
		} else {
			ratio = clamp(cfg.FanPressurePa/drop, 0, 1)
		}
		flowM3S *= ratio
		speed = flowM3S / area
		drop = muAir * height * speed / perm
		warnings = append(warnings, "风机全压不足，按可用全压折算风量")
	}

	// 网格：垂直方向按 0.5m 一档，限制在 3~8；水平方向固定 5×5，总单元不超过上限。
	gridX, gridY := gridXY, gridXY
	gridZ := clampInt(int(math.Round(height/0.5)), gridZMin, gridZMax)
	if gridX*gridY*gridZ > maxCells {
		gridZ = clampInt(maxCells/(gridX*gridY), gridZMin, gridZMax)
	}

	// 逐单元合成速度场。
	total := gridX * gridY * gridZ
	vectors := make([]Vector, 0, total)
	deadZones := make([]DeadZone, 0, maxDead)
	threshold := deadFactor * speed
	deadCount := 0
	var sumSpeed, maxSpeed float64

	invX := 1.0 / float64(gridX-1)
	invY := 1.0 / float64(gridY-1)
	invZ := 1.0 / float64(gridZ-1)
	const normScale = math.Sqrt2 // 归一化角落距离

	for ix := 0; ix < gridX; ix++ {
		dx := float64(ix)*invX - 0.5
		for iy := 0; iy < gridY; iy++ {
			dy := float64(iy)*invY - 0.5
			radial := math.Hypot(dx, dy) / normScale // 0 中心 .. 1 角落
			if radial > 1 {
				radial = 1
			}
			for iz := 0; iz < gridZ; iz++ {
				nz := float64(iz) * invZ
				weight, ux, uy, uz := ductField(cfg.Duct, nz, radial, dx, dy)
				sp := speed * weight
				v := Vector{
					X:     ix,
					Y:     iy,
					Z:     iz,
					VX:    round4(sp * ux),
					VY:    round4(sp * uy),
					VZ:    round4(sp * uz),
					Speed: round4(sp),
				}
				vectors = append(vectors, v)
				sumSpeed += sp
				if sp > maxSpeed {
					maxSpeed = sp
				}
				if speed > 0 && sp < threshold {
					deadCount++
					if len(deadZones) < maxDead {
						deadZones = append(deadZones, DeadZone{X: ix, Y: iy, Z: iz, Speed: round4(sp)})
					}
				}
			}
		}
	}

	avgSpeed := 0.0
	if total > 0 {
		avgSpeed = sumSpeed / float64(total)
	}
	efficiency := 1.0
	if total > 0 {
		efficiency = clamp(1.0-float64(deadCount)/float64(total), 0, 1)
	}

	// 冷却估算：粮堆显热 vs 气流可带走的显热。
	qCool := cpGrain * cfg.BulkDensity * length * width * height * (cfg.GrainTempC - cfg.TargetTempC)
	qPower := flowM3S * rhoAir * cpAir * (cfg.GrainTempC - cfg.AirTempC)
	coolingHours := 0.0
	switch {
	case flowM3S <= 0:
		warnings = append(warnings, "无有效气流，无法降温")
	case !(cfg.GrainTempC > cfg.AirTempC):
		warnings = append(warnings, "进风温度不低于粮温，无法降温")
	case qPower > 0:
		if v := qCool / qPower; v > 0 {
			coolingHours = v
		}
	}

	// 预测粮温：按冷却时长为时间常数的一阶降温，clamp 到 [进风温度, 初始粮温]。
	tempHi := math.Max(cfg.GrainTempC, cfg.AirTempC)
	predicted := clamp(cfg.GrainTempC, cfg.AirTempC, tempHi)
	if coolingHours > 0 {
		decay := math.Exp(-cfg.DurationH / coolingHours)
		predicted = clamp(cfg.AirTempC+(cfg.GrainTempC-cfg.AirTempC)*decay, cfg.AirTempC, tempHi)
	}

	// 冷却前沿高度：按时长 / 冷却时长推进，clamp 到 [0, H]。
	front := 0.0
	if coolingHours > 0 {
		front = clamp(height*cfg.DurationH/coolingHours, 0, height)
	}

	return Result{
		GridX:               gridX,
		GridY:               gridY,
		GridZ:               gridZ,
		AvgSpeed:            round4(avgSpeed),
		MaxSpeed:            round4(maxSpeed),
		AirflowM3H:          round2(flowM3S * 3600),
		PressureDropPa:      round2(drop),
		FanPressurePa:       round2(cfg.FanPressurePa),
		AchievableFlowRatio: round4(ratio),
		Efficiency:          round4(efficiency),
		CoolingHours:        round2(coolingHours),
		PredictedTempC:      round2(predicted),
		FrontHeightM:        round2(front),
		Vectors:             vectors,
		DeadZones:           deadZones,
		Warnings:            warnings,
	}, nil
}

// ductField 返回某单元的速度权重与方向单位向量。
//
//   - floor：自底向上，越高越慢、离风道越远越慢，方向 +Z；
//   - surface：自上向下，越低越慢、离风道越远越慢，方向 -Z；
//   - vertical：沿管径向扩散，离管轴越远越慢、越高略慢，方向由中心向外（中心处向上）。
func ductField(kind DuctKind, nz, radial, dx, dy float64) (weight, ux, uy, uz float64) {
	switch kind {
	case DuctSurface:
		return clampW((0.3 + 0.7*nz) * (1 - 0.55*radial)), 0, 0, -1
	case DuctVertical:
		w := clampW((1 - 0.8*radial) * (1 - 0.3*nz))
		r := math.Hypot(dx, dy)
		if r < 1e-9 {
			return w, 0, 0, 1
		}
		return w, dx / r, dy / r, 0
	default: // DuctFloor 及未知回退
		return clampW((1 - 0.7*nz) * (1 - 0.55*radial)), 0, 0, 1
	}
}

func clampW(w float64) float64 {
	if w < 0 {
		return 0
	}
	return w
}

func finitePositive(v float64) bool { return v > 0 && !math.IsInf(v, 0) }
func finiteNonNeg(v float64) bool   { return v >= 0 && !math.IsInf(v, 0) }

func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round(v float64, digits int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

func round2(v float64) float64 { return round(v, 2) }
func round4(v float64) float64 { return round(v, 4) }
