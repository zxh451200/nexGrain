import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Separator } from '@/framework/ui/separator'
import type { Kb } from './api'

export interface KbDetailDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Kb | null
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  )
}

/** 文档详情：查看分类、标签与完整正文。 */
export function KbDetailDialog({ open, onOpenChange, record }: KbDetailDialogProps) {
  const { t } = useTranslation()
  const tags = record?.tags ? record.tags.split(/[,，;；\s]+/).filter(Boolean) : []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={record?.title || t('kb.detail.title')}
      description={t('kb.detail.description')}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      {record ? (
        <div className="flex flex-col gap-4">
          <Field label={t('kb.field.category')}>
            <span className="text-sm text-foreground">{record.category || '-'}</span>
          </Field>
          <Separator />
          <Field label={t('kb.field.tags')}>
            {tags.length > 0 ? (
              <div className="flex flex-wrap gap-2">
                {tags.map((tag) => (
                  <Badge key={tag} variant="secondary">
                    {tag}
                  </Badge>
                ))}
              </div>
            ) : (
              <span className="text-sm text-muted-foreground">-</span>
            )}
          </Field>
          <Separator />
          <Field label={t('kb.field.content')}>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">{record.content || '-'}</p>
          </Field>
        </div>
      ) : null}
    </ResponsiveDialog>
  )
}