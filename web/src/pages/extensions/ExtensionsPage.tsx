import { useMemo, useState } from 'react'
import { Info, Package } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Badge } from '@/framework/ui/badge'
import { Card, CardContent } from '@/framework/ui/card'
import { Input } from '@/framework/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import {
  banned,
  components,
  xc,
  type BannedItem,
  type Commercial,
  type ComponentStatus,
  type OpenComponent,
  type XcItem,
} from './data'

function commercialVariant(c: Commercial): 'success' | 'warning' | 'destructive' {
  if (c === 'yes') return 'success'
  if (c === 'caution') return 'warning'
  return 'destructive'
}

function statusVariant(s: ComponentStatus): 'success' | 'info' | 'destructive' {
  if (s === 'adopted') return 'success'
  if (s === 'evaluating') return 'info'
  return 'destructive'
}

export default function ExtensionsPage() {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')

  const kw = keyword.trim().toLowerCase()

  const filteredComponents = useMemo(
    () =>
      components.filter(
        (c) =>
          !kw ||
          c.name.toLowerCase().includes(kw) ||
          c.license.toLowerCase().includes(kw) ||
          c.spdx.toLowerCase().includes(kw),
      ),
    [kw],
  )

  const filteredBanned = useMemo(
    () =>
      banned.filter(
        (b) => !kw || b.name.toLowerCase().includes(kw) || b.license.toLowerCase().includes(kw),
      ),
    [kw],
  )

  const componentColumns: Column<OpenComponent>[] = [
    {
      key: 'name',
      title: t('extensions.column.name'),
      mobile: 'title',
      render: (r) => (
        <div className="flex flex-col gap-0.5">
          <span className="font-medium text-foreground">{r.name}</span>
          {r.note ? <span className="text-xs text-muted-foreground">{r.note}</span> : null}
        </div>
      ),
    },
    {
      key: 'kind',
      title: t('extensions.column.kind'),
      mobile: 'sub',
      render: (r) => t(`extensions.kind.${r.kind}`),
    },
    {
      key: 'purpose',
      title: t('extensions.column.purpose'),
      render: (r) => <span className="block max-w-md whitespace-normal">{r.purpose}</span>,
    },
    {
      key: 'license',
      title: t('extensions.column.license'),
      render: (r) => (
        <div className="flex flex-col gap-0.5">
          <span>{r.license}</span>
          <span className="text-xs text-muted-foreground">
            {r.spdx === '待核' ? t('extensions.license.pending') : r.spdx}
          </span>
        </div>
      ),
    },
    {
      key: 'commercial',
      title: t('extensions.column.commercial'),
      render: (r) => (
        <Badge variant={commercialVariant(r.commercial)}>
          {t(`extensions.commercial.${r.commercial}`)}
        </Badge>
      ),
    },
    {
      key: 'stars',
      title: t('extensions.column.stars'),
      align: 'end',
      render: (r) => (r.stars ? `≈ ${r.stars}` : '—'),
    },
    {
      key: 'status',
      title: t('extensions.column.status'),
      render: (r) => (
        <Badge variant={statusVariant(r.status)}>{t(`extensions.status.${r.status}`)}</Badge>
      ),
    },
    {
      key: 'repo',
      title: t('extensions.column.repo'),
      render: (r) =>
        r.repo.startsWith('http') ? (
          <a
            className="text-primary underline-offset-4 hover:underline"
            href={r.repo}
            target="_blank"
            rel="noreferrer"
          >
            {r.repo.replace('https://github.com/', '')}
          </a>
        ) : (
          <span className="text-muted-foreground">{r.repo}</span>
        ),
    },
  ]

  const bannedColumns: Column<BannedItem>[] = [
    {
      key: 'name',
      title: t('extensions.column.name'),
      mobile: 'title',
      render: (r) => <span className="font-medium text-foreground">{r.name}</span>,
    },
    {
      key: 'license',
      title: t('extensions.column.license'),
      mobile: 'sub',
    },
    {
      key: 'reason',
      title: t('extensions.column.reason'),
      render: (r) => <span className="block max-w-md whitespace-normal">{r.reason}</span>,
    },
    {
      key: 'alternative',
      title: t('extensions.column.alternative'),
      render: (r) => <Badge variant="warning">{r.alternative}</Badge>,
    },
  ]

  const xcColumns: Column<XcItem>[] = [
    {
      key: 'item',
      title: t('extensions.column.item'),
      mobile: 'title',
      render: (r) => <span className="font-medium text-foreground">{r.item}</span>,
    },
    { key: 'target', title: t('extensions.column.target'), mobile: 'sub' },
    {
      key: 'responsibility',
      title: t('extensions.column.responsibility'),
      render: (r) => (
        <Badge variant={r.responsibility === 'framework' ? 'info' : 'secondary'}>
          {t(`extensions.resp.${r.responsibility}`)}
        </Badge>
      ),
    },
    {
      key: 'current',
      title: t('extensions.column.current'),
      render: (r) => <span className="block max-w-md whitespace-normal">{r.current}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('extensions.menu')} description={t('extensions.description')} />

      <Card>
        <CardContent className="flex items-start gap-2 p-3 text-sm text-muted-foreground md:p-4">
          <Info className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <span>{t('extensions.hint')}</span>
        </CardContent>
      </Card>

      <div className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <div className="flex items-center gap-2">
          <Input
            className="md:w-72"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder={t('extensions.searchPlaceholder')}
            aria-label={t('extensions.searchLabel')}
          />
        </div>
        <span className="text-xs text-muted-foreground">
          {t('extensions.summary', { c: components.length, b: banned.length })}
        </span>
      </div>

      <Tabs defaultValue="components" className="flex flex-col gap-3">
        <TabsList>
          <TabsTrigger value="components">{t('extensions.tab.components')}</TabsTrigger>
          <TabsTrigger value="banned">{t('extensions.tab.banned')}</TabsTrigger>
          <TabsTrigger value="xc">{t('extensions.tab.xc')}</TabsTrigger>
        </TabsList>

        <TabsContent value="components">
          <DataTable
            columns={componentColumns}
            data={filteredComponents}
            rowKey={(r) => r.name}
            columnSettingsKey="extensions-components"
            emptyText={t('extensions.empty')}
          />
        </TabsContent>

        <TabsContent value="banned">
          <DataTable
            columns={bannedColumns}
            data={filteredBanned}
            rowKey={(r) => r.name}
            columnSettingsKey="extensions-banned"
            emptyText={t('extensions.empty')}
          />
        </TabsContent>

        <TabsContent value="xc">
          <DataTable
            columns={xcColumns}
            data={xc}
            rowKey={(r) => r.item}
            columnSettingsKey="extensions-xc"
            emptyText={t('extensions.empty')}
          />
        </TabsContent>
      </Tabs>

      <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <Package className="size-3.5 shrink-0" aria-hidden="true" />
        {t('extensions.sourceNote')}
      </p>
    </PageContainer>
  )
}