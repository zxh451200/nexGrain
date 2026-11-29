import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveVideolink, type Videolink, type VideolinkForm } from './api'

export interface VideolinkFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Videolink | null
}

interface FormValues {
  platform: string
  channelNo: string
  onlineRate: string
  status: string
  platformIp: string
  platformPort: string
  platformId: string
  deviceId: string
  deviceUser: string
  devicePassword: string
}

const empty: FormValues = {
  platform: '',
  channelNo: '',
  onlineRate: '',
  status: '',
  platformIp: '',
  platformPort: '',
  platformId: '',
  deviceId: '',
  deviceUser: '',
  devicePassword: '',
}

function toValues(r: Videolink): FormValues {
  return {
    platform: r.platform,
    channelNo: r.channelNo,
    onlineRate: String(r.onlineRate),
    status: r.status,
    platformIp: r.platformIp,
    platformPort: r.platformPort ? String(r.platformPort) : '',
    platformId: r.platformId,
    deviceId: r.deviceId,
    deviceUser: r.deviceUser,
    // 密码为写敏感项：后端不回传，编辑时留空表示不修改。
    devicePassword: '',
  }
}

function toBody(v: FormValues): VideolinkForm {
  return {
    platform: v.platform.trim(),
    channelNo: v.channelNo.trim(),
    onlineRate: Number(v.onlineRate) || 0,
    status: v.status.trim(),
    platformIp: v.platformIp.trim(),
    platformPort: Number(v.platformPort) || 0,
    platformId: v.platformId.trim(),
    deviceId: v.deviceId.trim(),
    deviceUser: v.deviceUser.trim(),
    devicePassword: v.devicePassword,
  }
}

export function VideolinkFormDialog({ open, onOpenChange, editing }: VideolinkFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveVideolink()

  const schema = useMemo(
    () =>
      z.object({
        platform: z.string().trim().max(255).min(1, t('videolink.validation.platformRequired')),
        channelNo: z.string().trim().max(255),
        onlineRate: z.string().regex(/^-?\d*\.?\d*$/),
        status: z.string().trim().max(255),
        platformIp: z.string().trim().max(64),
        platformPort: z.string().regex(/^\d*$/),
        platformId: z.string().trim().max(64),
        deviceId: z.string().trim().max(64),
        deviceUser: z.string().trim().max(64),
        devicePassword: z.string().max(128),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) form.reset(editing ? toValues(editing) : empty)
  }, [open, editing, form])

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await save.mutateAsync({ id: editing?.id, data: toBody(v) })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'videolink-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('videolink.action.edit') : t('videolink.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={1}>
            <FormField
              control={form.control}
              name="platform"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.platform')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="channelNo"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.channelNo')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="onlineRate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.onlineRate')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="status"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.status')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="platformIp"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.platformIp')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} inputMode="url" placeholder="10.20.30.11" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="platformPort"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.platformPort')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="numeric" placeholder="5060" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="platformId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.platformId')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="deviceId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.deviceId')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="deviceUser"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.deviceUser')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} autoComplete="off" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="devicePassword"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('videolink.field.devicePassword')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="password" autoComplete="new-password" />
                  </FormControl>
                  <FormDescription>{t('videolink.field.devicePasswordHint')}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
