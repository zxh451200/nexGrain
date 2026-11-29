import { useState } from 'react'
import { Link2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { useDocSealList, type DocSealQuery, type DocSummary } from './api'
import { DocSealChainDialog } from './DocSealChainDialog'
import { SigBadge } from './SigBadge'

function fmt(v: string, lang: string) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(d)
}

function short(h: string) {
  return h ? h.slice(0, 16) + '…' : '—'
}

export default function DocSealPage() {
  const { t, i18n } = useTranslation()
  const [draft, setDraft] = useState<DocSealQuery>({})
  const [filters, setFilters] = useState<DocSealQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useDocSealList({ ...filters, page, pageSize })
  const [current, setCurrent] = useState<DocSummary | null>(null)

  const columns: Column<DocSummary>[] = [
    {
      key: 'module',
      title: t('docseal.field.module'),
      mobile: 'title',
    },
    {
      key: 'docKey',
      title: t('docseal.field.docKey'),
      mobile: 'sub',
      render: (r) => <span className="num">{r.docKey}</span>,
    },
    {
      key: 'versions',
      title: t('docseal.field.versions'),
      render: (r) => <span className="num">{r.versions}</span>,
    },
    {
      key: 'algorithm',
      title: t('docseal.field.algorithm'),
      render: (r) => <Badge variant="secondary">{r.algorithm}</Badge>,
    },
    {
      key: 'headHash',
      title: t('docseal.field.headHash'),
      render: (r) => <span className="num" title={r.headHash}>{short(r.headHash)}</span>,
    },
    {
      key: 'sigState',
      title: t('docseal.field.signature'),
      render: (r) => <SigBadge state={r.sigState} alg={r.sigAlg} />,
    },
    {
      key: 'chainOk',
      title: t('docseal.field.chainOk'),
      render: (r) => <Badge variant={r.chainOk ? 'success' : 'destructive'}>{t(r.chainOk ? 'docseal.chainOk' : 'docseal.chainBroken')}</Badge>,
    },
    {
      key: 'updatedAt',
      title: t('docseal.field.updatedAt'),
      render: (r) => <span className="num">{fmt(r.updatedAt, i18n.language)}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('docseal.menu')} description={t('docseal.description')} />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('docseal.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey={(r) => r.module + '/' + r.docKey}
        loading={isLoading}
        columnSettingsKey="docseal-list"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('docseal.empty')}
        rowActions={(r) => (
          <Button variant="ghost" size="icon" aria-label={t('docseal.viewChain')} onClick={() => setCurrent(r)}>
            <Link2 aria-hidden="true" />
          </Button>
        )}
      />

      <DocSealChainDialog open={!!current} onOpenChange={(o) => { if (!o) setCurrent(null) }} row={current} />
    </PageContainer>
  )
}
