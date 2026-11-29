import { useEffect, useRef } from 'react'
import * as THREE from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import { cn } from '@/lib/utils'

/** 单个采样点：世界坐标 + 温度（℃） */
export interface ThermalSample {
  x: number
  y: number
  z: number
  temp: number
}

/** 温度场数据（由 mock / 后端返回） */
export interface ThermalField {
  samples: ThermalSample[]
  min: number
  max: number
  /** 过热阈值（℃），达到或超过即用警示色 */
  hot: number
}

export interface Thermal3DProps {
  field: ThermalField
  className?: string
}

const RAMP_TOKENS = ['--chart-1', '--chart-2', '--chart-3', '--chart-4', '--chart-5']
const HOT_TOKEN = '--destructive'
const LINE_TOKEN = '--border'

/** 从语义 token（HSL 通道 'H S% L%'）构造 THREE.Color；token 缺失返回 null。禁止硬编码色值。 */
function tokenColor(styles: CSSStyleDeclaration, name: string): THREE.Color | null {
  const raw = styles.getPropertyValue(name).trim()
  const parts = raw.split(/\s+/)
  if (parts.length < 3) return null
  const h = Number.parseFloat(parts[0])
  const s = Number.parseFloat(parts[1])
  const l = Number.parseFloat(parts[2])
  if ([h, s, l].some((v) => Number.isNaN(v))) return null
  return new THREE.Color().setHSL(h / 360, s / 100, l / 100)
}

/** 在颜色梯度上按 0..1 取色，结果写入 out */
function sampleRamp(ramp: THREE.Color[], t: number, out: THREE.Color): THREE.Color {
  if (ramp.length === 0) return out
  if (ramp.length === 1) return out.copy(ramp[0])
  const clamped = Math.min(Math.max(t, 0), 1)
  const scaled = clamped * (ramp.length - 1)
  const i = Math.min(Math.floor(scaled), ramp.length - 2)
  return out.copy(ramp[i]).lerp(ramp[i + 1], scaled - i)
}

/**
 * 粮堆温度场三维点云：8×6×4 网格点按温度映射颜色。
 * 颜色全部来自 CSS 语义 token（--chart-1..5 / --destructive），随主题切换。
 */
export function Thermal3D({ field, className }: Thermal3DProps) {
  const box = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    const mount = box.current
    if (!mount) return

    const styles = getComputedStyle(document.documentElement)
    const ramp = RAMP_TOKENS.map((token) => tokenColor(styles, token)).filter((c): c is THREE.Color => c !== null)
    const hotColor = tokenColor(styles, HOT_TOKEN)
    const lineColor = tokenColor(styles, LINE_TOKEN)

    const scene = new THREE.Scene()

    const width = mount.clientWidth || 1
    const height = mount.clientHeight || 1
    const camera = new THREE.PerspectiveCamera(45, width / height, 0.1, 500)
    camera.position.set(14, 11, 16)

    let renderer: THREE.WebGLRenderer
    try {
      renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true })
    } catch {
      return
    }
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
    renderer.setSize(width, height)
    renderer.domElement.style.display = 'block'
    renderer.domElement.style.width = '100%'
    renderer.domElement.style.height = '100%'
    mount.appendChild(renderer.domElement)

    const controls = new OrbitControls(camera, renderer.domElement)
    controls.enableDamping = true
    controls.dampingFactor = 0.08
    controls.enablePan = false
    controls.minDistance = 8
    controls.maxDistance = 48
    controls.autoRotate = true
    controls.autoRotateSpeed = 0.5
    controls.target.set(0, 0, 0)
    controls.update()

    const positions = new Float32Array(field.samples.length * 3)
    const colors = new Float32Array(field.samples.length * 3)
    const span = Math.max(field.max - field.min, 1e-6)
    const tmp = new THREE.Color()
    field.samples.forEach((sample, i) => {
      positions[i * 3] = sample.x
      positions[i * 3 + 1] = sample.y
      positions[i * 3 + 2] = sample.z
      const color = hotColor && sample.temp >= field.hot
        ? tmp.copy(hotColor)
        : sampleRamp(ramp, (sample.temp - field.min) / span, tmp)
      colors[i * 3] = color.r
      colors[i * 3 + 1] = color.g
      colors[i * 3 + 2] = color.b
    })

    const geometry = new THREE.BufferGeometry()
    geometry.setAttribute('position', new THREE.BufferAttribute(positions, 3))
    geometry.setAttribute('color', new THREE.BufferAttribute(colors, 3))
    geometry.computeBoundingBox()
    scene.add(new THREE.Points(
      geometry,
      new THREE.PointsMaterial({ size: 0.7, vertexColors: true, sizeAttenuation: true, transparent: true, opacity: 0.96 }),
    ))

    const size = new THREE.Vector3()
    geometry.boundingBox?.getSize(size)
    size.addScaledVector(new THREE.Vector3(1, 1, 1), 1.2)
    const boxGeometry = new THREE.BoxGeometry(size.x, size.y, size.z)
    const edgesGeometry = new THREE.EdgesGeometry(boxGeometry)
    const edgesMaterial = new THREE.LineBasicMaterial({ color: lineColor ?? undefined, transparent: true, opacity: 0.35 })
    scene.add(new THREE.LineSegments(edgesGeometry, edgesMaterial))

    const floorY = (geometry.boundingBox?.min.y ?? 0) - 0.6
    const grid = new THREE.GridHelper(24, 12, lineColor ?? undefined, lineColor ?? undefined)
    grid.position.set(0, floorY, 0)
    scene.add(grid)

    const resize = () => {
      const w = mount.clientWidth || 1
      const h = mount.clientHeight || 1
      camera.aspect = w / h
      camera.updateProjectionMatrix()
      renderer.setSize(w, h)
    }
    const observer = new ResizeObserver(resize)
    observer.observe(mount)

    let raf = 0
    const render = () => {
      raf = requestAnimationFrame(render)
      controls.update()
      renderer.render(scene, camera)
    }
    render()

    return () => {
      cancelAnimationFrame(raf)
      observer.disconnect()
      controls.dispose()
      geometry.dispose()
      edgesGeometry.dispose()
      boxGeometry.dispose()
      edgesMaterial.dispose()
      grid.geometry.dispose()
      const gridMaterial = grid.material
      if (Array.isArray(gridMaterial)) gridMaterial.forEach((m) => m.dispose())
      else gridMaterial.dispose()
      renderer.dispose()
      renderer.forceContextLoss()
      if (renderer.domElement.parentNode === mount) mount.removeChild(renderer.domElement)
    }
  }, [field])

  return <div ref={box} className={cn('h-full w-full', className)} />
}