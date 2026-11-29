import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Skeleton } from '@/framework/ui/skeleton'
import { useVideolinkParams, type VideolinkDialParam } from './api'

export interface VideolinkParamsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** 按 group 保序分组（后端按组序返回，前端只做稳定分组、不改顺序）。 */
function groupParams(items: VideolinkDialParam[]) {
  const groups: { group: string; items: VideolinkDialParam[] }[] = []
  for (const item of items) {
    const found = groups.find((g) => g.group === item.group)
    if (found) found.items.push(item)
    else groups.push({ group: item.group, items: [item] })
  }
  return groups
}

/** GB/T 28181 平台对接参数清单（只读）：按组展示内置参数（必填徽标 + 依据 / 示例），全部待甲方确认。 */
export function VideolinkParamsDialog({ open, onOpenChange }: VideolinkParamsDialogProps) {
  const { t } = useTranslation()
  const { data, isLoading } = useVideolinkParams(open)
  const groups = groupParams(data?.params ?? [])

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('videolink.params.title')}
      description={t('videolink.params.description')}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      {isLoading ? (
        <div className="flex flex-col gap-4">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-2/3" />
        </div>
      ) : groups.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('videolink.params.empty')}</p>
      ) : (
        <div className="flex flex-col gap-4">
          {groups.map((g, gi) => (
            <section key={g.group || gi} className="flex flex-col gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-semibold text-foreground">{g.group}</h3>
                <Badge variant="secondary">{t('videolink.params.count', { count: g.items.length })}</Badge>
              </div>
              <div className="flex flex-col divide-y rounded-md border">
                {g.items.map((p) => (
                  <div key={p.key} className="flex flex-col gap-1.5 p-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-medium text-foreground">{p.name}</span>
                      <Badge variant={p.required ? 'default' : 'outline'}>{p.required ? t('videolink.params.required') : t('videolink.params.optional')}</Badge>
                      <Badge variant="outline" className="border-border text-muted-foreground">
                        {p.confirmed ? t('videolink.params.confirmed') : t('videolink.params.unconfirmed')}
                      </Badge>
                    </div>
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                      <span>
                        {t('videolink.params.field.key')}: {p.key}
                      </span>
                    </div>
                    <p className="text-xs text-muted-foreground">
                      {t('videolink.params.field.basis')}: {p.basis}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {t('videolink.params.field.example')}: {p.example}
                    </p>
                  </div>
                ))}
              </div>
            </section>
          ))}
          {data?.note ? <p className="text-xs text-muted-foreground">{data.note}</p> : null}
        </div>
      )}
    </ResponsiveDialog>
  )
}
