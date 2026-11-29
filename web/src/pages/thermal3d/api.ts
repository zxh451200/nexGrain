import { useMutation } from '@tanstack/react-query'
import { api } from '@/framework/request/http'

/** 风道形式：与后端 internal/x/airflow/airflow.go 的 DuctKind 常量一致。 */
export const DUCT_KINDS = ['floor', 'surface', 'vertical'] as const
export type DuctKind = (typeof DUCT_KINDS)[number]

/** 粮种：与后端的物性预设键一致（后端同时接受中文粮种名）。 */
export const GRAIN_KINDS = ['paddy', 'wheat', 'corn'] as const
export type GrainKind = (typeof GRAIN_KINDS)[number]

/** 与后端 airflow.Config 一一对应。未提供的物性（孔隙率/容重/等效粒径）由后端按粮种补齐。 */
export interface AirflowConfig {
  lengthM: number
  widthM: number
  heightM: number
  grain: string
  porosity: number
  bulkDensity: number
  particleMM: number
  duct: DuctKind
  ductCount: number
  fanFlowM3H: number
  fanPressurePa: number
  airTempC: number
  grainTempC: number
  targetTempC: number
  moisturePct: number
  durationH: number
}

/** 单个网格单元的气流矢量。 */
export interface AirflowVector {
  x: number
  y: number
  z: number
  vx: number
  vy: number
  vz: number
  speed: number
}

/** 低速死角单元。 */
export interface AirflowDeadZone {
  x: number
  y: number
  z: number
  speed: number
}

/** 与后端 airflow.Result 一一对应。 */
export interface AirflowResult {
  gridX: number
  gridY: number
  gridZ: number
  avgSpeed: number
  maxSpeed: number
  airflowM3H: number
  pressureDropPa: number
  fanPressurePa: number
  achievableFlowRatio: number
  efficiency: number
  coolingHours: number
  predictedTempC: number
  frontHeightM: number
  vectors: AirflowVector[]
  deadZones: AirflowDeadZone[]
  warnings: string[]
}

/** 通风气流仿真（只读干跑）：POST /grainconds/airflow-sim。 */
export function useAirflowSim() {
  return useMutation({
    mutationFn: (config: AirflowConfig) => api.post<AirflowResult>('/grainconds/airflow-sim', config),
  })
}