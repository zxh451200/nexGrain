import { defineMock, mockError, type MockContext } from '@/framework/request/mock'
import type { ThermalField, ThermalSample } from './Thermal3D'
import type { AirflowConfig, AirflowDeadZone, AirflowResult, AirflowVector, DuctKind } from './api'

/** 粮堆网格：8(长) × 6(高) × 4(宽) */
const NX = 8
const NY = 6
const NZ = 4
/** 网格间距（世界坐标） */
const STEP = 1.7

/** 生成温度场：中心柱自热、底层更高，叠加确定性波动，便于发热点集中在粮堆内部。 */
function buildField(): ThermalField {
  const samples: ThermalSample[] = []
  const cx = (NX - 1) / 2
  const cz = (NZ - 1) / 2
  for (let ix = 0; ix < NX; ix += 1) {
    for (let iy = 0; iy < NY; iy += 1) {
      for (let iz = 0; iz < NZ; iz += 1) {
        const px = ix - cx
        const pz = iz - cz
        const radial = Math.exp(-(px * px + pz * pz) / 6)
        const depth = 1 - iy / (NY - 1)
        const ripple = 0.7 * Math.sin(ix * 0.9 + iz * 0.6 + iy * 0.4)
        const temp = 17 + 9 * radial * (0.45 + 0.55 * depth) + ripple
        samples.push({
          x: px * STEP,
          y: (iy - (NY - 1) / 2) * STEP,
          z: pz * STEP,
          temp: Math.round(temp * 10) / 10,
        })
      }
    }
  }
  const temps = samples.map((s) => s.temp)
  const min = Math.round(Math.min(...temps) * 10) / 10
  const max = Math.round(Math.max(...temps) * 10) / 10
  const hot = Math.round((min + (max - min) * 0.8) * 10) / 10
  return { samples, min, max, hot }
}

/** 粮种默认物性（与后端 internal/x/airflow 的预设一致）。 */
const GRAIN_PROPS: Record<string, { porosity: number; bulkDensity: number; particleMM: number }> = {
  paddy: { porosity: 0.52, bulkDensity: 560, particleMM: 7 },
  wheat: { porosity: 0.4, bulkDensity: 760, particleMM: 4 },
  corn: { porosity: 0.45, bulkDensity: 720, particleMM: 8 },
  稻谷: { porosity: 0.52, bulkDensity: 560, particleMM: 7 },
  小麦: { porosity: 0.4, bulkDensity: 760, particleMM: 4 },
  玉米: { porosity: 0.45, bulkDensity: 720, particleMM: 8 },
}
const FALLBACK_PROPS = { porosity: 0.45, bulkDensity: 700, particleMM: 6 }

function clamp(v: number, lo: number, hi: number): number {
  if (Number.isNaN(v)) return lo
  return Math.min(hi, Math.max(lo, v))
}

function round(v: number, digits: number): number {
  if (!Number.isFinite(v)) return 0
  const p = 10 ** digits
  return Math.round(v * p) / p
}

/** 某单元的速度权重与方向单位向量（与后端 ductField 一致）。 */
function ductField(kind: DuctKind, nz: number, radial: number, dx: number, dy: number) {
  switch (kind) {
    case 'surface':
      return { weight: Math.max(0, (0.3 + 0.7 * nz) * (1 - 0.55 * radial)), ux: 0, uy: 0, uz: -1 }
    case 'vertical': {
      const weight = Math.max(0, (1 - 0.8 * radial) * (1 - 0.3 * nz))
      const r = Math.hypot(dx, dy)
      if (r < 1e-9) return { weight, ux: 0, uy: 0, uz: 1 }
      return { weight, ux: dx / r, uy: dy / r, uz: 0 }
    }
    default:
      return { weight: Math.max(0, (1 - 0.7 * nz) * (1 - 0.55 * radial)), ux: 0, uy: 0, uz: 1 }
  }
}

/** 确定性、与后端同量级的通风气流仿真 mock（仅用于前端演示）。 */
function simulateAirflow(body: Partial<AirflowConfig>): AirflowResult {
  const length = Number(body.lengthM)
  const width = Number(body.widthM)
  const height = Number(body.heightM)
  if (!(length > 0) || !(width > 0) || !(height > 0)) mockError(400, 'error.bad_request')
  const fanFlow = Number(body.fanFlowM3H) || 0
  if (fanFlow < 0) mockError(400, 'error.bad_request')

  const props = GRAIN_PROPS[String(body.grain ?? '')] ?? FALLBACK_PROPS
  const porosity = clamp(Number(body.porosity) || props.porosity, 0.05, 0.95)
  const particleMM = Number(body.particleMM) || props.particleMM
  const bulkDensity = Number(body.bulkDensity) || props.bulkDensity
  const duct = (body.duct as DuctKind) || 'floor'

  const mu = 1.8e-5
  const area = length * width
  let flowM3S = fanFlow / 3600
  const dpM = particleMM / 1000
  const oneMinus = 1 - porosity
  let perm = (dpM * dpM * porosity ** 3) / (180 * oneMinus * oneMinus)
  if (!(perm > 0)) perm = 1e-12

  let speed = flowM3S / area
  let drop = (mu * height * speed) / perm
  const fanPressure = Number(body.fanPressurePa) || 0
  const warnings: string[] = []
  let ratio = 1
  if (drop > 0 && fanPressure < drop) {
    ratio = fanPressure <= 0 ? 0 : clamp(fanPressure / drop, 0, 1)
    flowM3S *= ratio
    speed = flowM3S / area
    drop = (mu * height * speed) / perm
    warnings.push('风机全压不足，按可用全压折算风量')
  }

  const gridX = 5
  const gridY = 5
  const gridZ = clamp(Math.round(height / 0.5), 3, 8)
  const invX = 1 / (gridX - 1)
  const invY = 1 / (gridY - 1)
  const invZ = 1 / (gridZ - 1)
  const norm = Math.SQRT2
  const threshold = 0.2 * speed

  const vectors: AirflowVector[] = []
  const deadZones: AirflowDeadZone[] = []
  let sumSpeed = 0
  let maxSpeed = 0
  let deadCount = 0
  for (let ix = 0; ix < gridX; ix += 1) {
    const dx = ix * invX - 0.5
    for (let iy = 0; iy < gridY; iy += 1) {
      const dy = iy * invY - 0.5
      const radial = Math.min(1, Math.hypot(dx, dy) / norm)
      for (let iz = 0; iz < gridZ; iz += 1) {
        const nz = iz * invZ
        const { weight, ux, uy, uz } = ductField(duct, nz, radial, dx, dy)
        const sp = speed * weight
        vectors.push({ x: ix, y: iy, z: iz, vx: round(sp * ux, 4), vy: round(sp * uy, 4), vz: round(sp * uz, 4), speed: round(sp, 4) })
        sumSpeed += sp
        if (sp > maxSpeed) maxSpeed = sp
        if (speed > 0 && sp < threshold) {
          deadCount += 1
          if (deadZones.length < 40) deadZones.push({ x: ix, y: iy, z: iz, speed: round(sp, 4) })
        }
      }
    }
  }
  const total = gridX * gridY * gridZ
  const avgSpeed = total > 0 ? sumSpeed / total : 0
  const efficiency = total > 0 ? clamp(1 - deadCount / total, 0, 1) : 1

  const grainTemp = Number(body.grainTempC) || 0
  const airTemp = Number(body.airTempC) || 0
  const targetTemp = Number(body.targetTempC) || 0
  const durationH = Number(body.durationH) || 0
  const qCool = 1800 * bulkDensity * length * width * height * (grainTemp - targetTemp)
  const qPower = flowM3S * 1.2 * 1005 * (grainTemp - airTemp)
  let coolingHours = 0
  if (flowM3S <= 0) {
    warnings.push('无有效气流，无法降温')
  } else if (!(grainTemp > airTemp)) {
    warnings.push('进风温度不低于粮温，无法降温')
  } else if (qPower > 0) {
    const v = qCool / qPower
    if (v > 0) coolingHours = v
  }
  const tempHi = Math.max(grainTemp, airTemp)
  let predicted = clamp(grainTemp, airTemp, tempHi)
  if (coolingHours > 0) {
    predicted = clamp(airTemp + (grainTemp - airTemp) * Math.exp(-durationH / coolingHours), airTemp, tempHi)
  }
  let front = 0
  if (coolingHours > 0) front = clamp((height * durationH) / coolingHours, 0, height)

  return {
    gridX,
    gridY,
    gridZ,
    avgSpeed: round(avgSpeed, 4),
    maxSpeed: round(maxSpeed, 4),
    airflowM3H: round(flowM3S * 3600, 2),
    pressureDropPa: round(drop, 2),
    fanPressurePa: round(fanPressure, 2),
    achievableFlowRatio: round(ratio, 4),
    efficiency: round(efficiency, 4),
    coolingHours: round(coolingHours, 2),
    predictedTempC: round(predicted, 2),
    frontHeightM: round(front, 2),
    vectors,
    deadZones,
    warnings,
  }
}

defineMock([
  { method: 'GET', url: '/thermal3d/field', handler: () => buildField() },
  { method: 'POST', url: '/grainconds/airflow-sim', handler: ({ body }: MockContext) => simulateAirflow(body) },
])