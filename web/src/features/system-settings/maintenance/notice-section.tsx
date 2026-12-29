/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { zodResolver } from '@hookform/resolvers/zod'
import { lazy, Suspense, useDeferredValue, useEffect } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { Badge } from '@/components/ui/badge'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

// Keep Markdown and math rendering out of the settings navigation bundle.
const PinnedNotice = lazy(() =>
  import('@/components/notification-popover').then((module) => ({
    default: module.PinnedNotice,
  }))
)

const noticeSchema = z.object({
  Notice: z.string().optional(),
})

type NoticeFormValues = z.infer<typeof noticeSchema>

type NoticeSectionProps = {
  defaultValue: string
}

export function NoticeSection({ defaultValue }: NoticeSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<NoticeFormValues>({
    resolver: zodResolver(noticeSchema),
    defaultValues: {
      Notice: defaultValue ?? '',
    },
  })

  const notice = useWatch({ control: form.control, name: 'Notice' }) ?? ''
  const preview = useDeferredValue(notice.trim())
  const changed = notice !== (defaultValue ?? '')

  useEffect(() => {
    form.reset({ Notice: defaultValue ?? '' })
  }, [defaultValue, form])

  const onSubmit = async (values: NoticeFormValues) => {
    const normalized = values.Notice ?? ''
    if (normalized === (defaultValue ?? '')) {
      return
    }
    await updateOption.mutateAsync({
      key: 'Notice',
      value: normalized,
    })
  }

  return (
    <SettingsSection title={t('System Notice')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            isSaveDisabled={!changed}
            saveLabel='Save notice'
          />
          <div className='@container/notice min-w-0'>
            <div className='grid items-start gap-6 @3xl/notice:grid-cols-2'>
              <FormField
                control={form.control}
                name='Notice'
                render={({ field }) => (
                  <FormItem>
                    <div className='flex min-h-6 flex-wrap items-center justify-between gap-2'>
                      <FormLabel>{t('Announcement content')}</FormLabel>
                      {changed && (
                        <Badge
                          variant='outline'
                          className='text-brand-accent-ink'
                        >
                          {t('Unsaved changes')}
                        </Badge>
                      )}
                    </div>
                    <FormControl>
                      <Textarea
                        rows={8}
                        readOnly={updateOption.isPending}
                        className='bg-card min-h-48 resize-y px-4 py-3 text-sm leading-6'
                        placeholder={t(
                          'Planned maintenance on Friday at 22:00 UTC...'
                        )}
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <div className='min-w-0 space-y-2'>
                <h4 className='flex min-h-6 items-center text-sm font-medium'>
                  {t('Preview')}
                </h4>
                {preview ? (
                  <Suspense
                    fallback={<Skeleton className='h-28 w-full rounded-xl' />}
                  >
                    <PinnedNotice notice={preview} />
                  </Suspense>
                ) : (
                  <p className='text-muted-foreground grid min-h-28 place-items-center rounded-xl border border-dashed px-5 text-center text-sm'>
                    {t('No announcements at this time')}
                  </p>
                )}
              </div>
            </div>
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
