import { useMemo, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import {
  ClipboardCheck,
  DoorOpen,
  FileCheck2,
  FlaskConical,
  Gauge,
  Package,
  ScrollText,
  Siren,
  Warehouse,
  Wifi,
} from 'lucide-react'
import { useAuth } from '@/framework/auth/useAuth'
import { checkPerm } from '@/framework/auth/usePermission'
import { buildMenuTree } from '@/framework/router/discover'
import type { MenuNode } from '@/framework/router/types'
import { EmptyState } from '@/framework/components/EmptyState'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { StatCard } from '@/framework/components/StatCard'
import { Badge } from '@/framework/ui/badge'
import { Card, CardContent } from '@/framework/ui/card'
import { useCounts, useOverview, type CountSpec } from './api'

/** 一个待办卡片：权限码决定是否出现，url 复用该模块既有列表接口。 */
interface TaskCard extends CountSpec {
  perm: string
  icon: ReactNode
  to: string
}

const CATALOG: TaskCard[] = [
  { key: 'alarm', perm: 'alarm:list', url: '/alarms', icon: <Siren className="size-4" aria-hidden="true" />, to: '/alarm' },
  { key: 'patrolPending', perm: 'patrol:list', url: '/patrols', query: { status: 'pending' }, icon: <ClipboardCheck className="size-4" aria-hidden="true" />, to: '/patrol' },
  { key: 'patrolRunning', perm: 'patrol:list', url: '/patrols', query: { status: 'in_progress' }, icon: <ClipboardCheck className="size-4" aria-hidden="true" />, to: '/patrol' },
  { key: 'workflow', perm: 'workflow:list', url: '/workflows', icon: <ScrollText className="size-4" aria-hidden="true" />, to: '/workflow' },
  { key: 'regreport', perm: 'regreport:list', url: '/regreports', icon: <FileCheck2 className="size-4" aria-hidden="true" />, to: '/regreport' },
  { key: 'quality', perm: 'quality:list', url: '/qualities', icon: <FlaskConical className="size-4" aria-hidden="true" />, to: '/quality' },
  { key: 'quantity', perm: 'quantity:list', url: '/quantities', icon: <Gauge className="size-4" aria-hidden="true" />, to: '/quantity' },
  { key: 'pesticide', perm: 'pesticide:list', url: '/pesticides', icon: <Package className="size-4" aria-hidden="true" />, to: '/pesticide' },
  { key: 'door', perm: 'door:list', url: '/doors', icon: <DoorOpen className="size-4" aria-hidden="true" />, to: '/door' },
]

/** 按当前时间给问候语 key（凌晨/上午/中午/下午/晚上）。 */
function greetingKey(): string {
  const h = new Date().getHours()
  if (h < 6) return 'workbench.greeting.night'
  if (h < 12) return 'workbench.greeting.morning'
  if (h < 14) return 'workbench.greeting.noon'
  if (h < 18) return 'workbench.greeting.afternoon'
  return 'workbench.greeting.evening'
}

export default function WorkbenchPage() {
  const { t } = useTranslation()
  const user = useAuth((s) => s.user)
  const perms = useAuth((s) => s.perms)

  // 角色自适应：只保留当前用户有权访问的模块卡片，未授权模块自动不出现。
  const tasks = useMemo(() => CATALOG.filter((c) => checkPerm(perms, c.perm)), [perms])
  const counts = useCounts(tasks)
  const overview = useOverview(checkPerm(perms, 'report:list'))
  const menuTree = useMemo(() => buildMenuTree(perms), [perms])

  const roles = user?.roles ?? []
  const name = user?.nickname || user?.username || ''

  return (
    <PageContainer>
      <PageHeader title={t('workbench.title')} description={t('workbench.description')} />

      <Card>
        <CardContent className="flex flex-col gap-3 p-4 md:flex-row md:items-center md:justify-between md:p-5">
          <div className="min-w-0">
            <p className="text-base font-semibold text-foreground md:text-lg">
              {t('workbench.welcome', { greeting: t(greetingKey()), name })}
            </p>
            <p className="mt-0.5 text-xs text-muted-foreground md:text-sm">{t('workbench.welcomeSub')}</p>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-xs text-muted-foreground">{t('workbench.roles')}</span>
            {roles.length > 0 ? (
              roles.map((r) => (
                <Badge key={r} variant="secondary">
                  {r}
                </Badge>
              ))
            ) : (
              <Badge variant="secondary">{t('workbench.noRole')}</Badge>
            )}
          </div>
        </CardContent>
      </Card>

      {checkPerm(perms, 'report:list') ? (
        <section className="flex flex-col gap-2 md:gap-3">
          <h2 className="text-sm font-medium text-foreground md:text-base">{t('workbench.overview.title')}</h2>
          <div className="grid grid-cols-2 gap-2 md:grid-cols-3 md:gap-3 lg:grid-cols-6">
            <StatCard title={t('workbench.overview.warehouses')} value={overview.data?.warehouses ?? 0} icon={<Warehouse aria-hidden="true" />} />
            <StatCard title={t('workbench.overview.devices')} value={overview.data?.devices ?? 0} icon={<Wifi aria-hidden="true" />} />
            <StatCard title={t('workbench.overview.onlineDevices')} value={overview.data?.onlineDevices ?? 0} />
            <StatCard title={t('workbench.overview.alarmsToday')} value={overview.data?.alarmsToday ?? 0} icon={<Siren aria-hidden="true" />} />
            <StatCard title={t('workbench.overview.stockTotal')} value={overview.data?.stockTotal ?? 0} />
            <StatCard title={t('workbench.overview.avgGrainTemp')} value={overview.data?.avgGrainTemp ?? '—'} />
          </div>
        </section>
      ) : null}

      <section className="flex flex-col gap-2 md:gap-3">
        <h2 className="text-sm font-medium text-foreground md:text-base">{t('workbench.board.title')}</h2>
        {tasks.length === 0 ? (
          <Card>
            <CardContent className="p-0">
              <EmptyState title={t('workbench.board.empty')} description={t('workbench.board.emptyDesc')} />
            </CardContent>
          </Card>
        ) : (
          <div className="grid grid-cols-2 gap-2 md:grid-cols-4 md:gap-3">
            {tasks.map((c, i) => (
              <Link key={c.key} to={c.to} className="group">
                <Card className="h-full transition-colors group-hover:border-primary/40">
                  <CardContent className="flex items-center gap-3 p-3 md:p-4">
                    <div className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-muted text-foreground">{c.icon}</div>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-xs text-muted-foreground md:text-sm">{t(`workbench.card.${c.key}`)}</p>
                      <p className="num text-lg font-semibold text-foreground md:text-2xl">{counts[i]?.data?.total ?? '—'}</p>
                    </div>
                  </CardContent>
                </Card>
              </Link>
            ))}
          </div>
        )}
      </section>

      <section className="flex flex-col gap-2 md:gap-3">
        <h2 className="text-sm font-medium text-foreground md:text-base">{t('workbench.quick.title')}</h2>
        <div className="flex flex-col gap-3">
          {menuTree.map((group) => {
            const children = (group.children ?? []).filter(
              (c): c is MenuNode & { path: string } => !!c.path && c.path !== '/workbench',
            )
            if (children.length === 0) return null
            return (
              <div key={group.key} className="flex flex-col gap-1.5">
                {group.title ? <p className="text-xs text-muted-foreground">{t(group.title)}</p> : null}
                <div className="flex flex-wrap gap-2">
                  {children.map((c) => (
                    <Link
                      key={c.key}
                      to={c.path}
                      className="inline-flex min-h-[44px] items-center rounded-md border bg-background px-3 py-2 text-sm text-foreground transition-colors hover:border-primary/40 hover:text-primary"
                    >
                      {t(c.title)}
                    </Link>
                  ))}
                </div>
              </div>
            )
          })}
        </div>
      </section>
    </PageContainer>
  )
}
