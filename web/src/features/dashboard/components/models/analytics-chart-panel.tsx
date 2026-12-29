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
import { ChartNoAxesColumn, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

interface AnalyticsChartPanelProps<T extends string> {
  title: string
  icon: LucideIcon
  tone: IconBadgeTone
  total: string
  options: readonly { value: T; labelKey: string }[]
  icons?: Record<T, LucideIcon>
  value: T
  onChange: (value: T) => void
  loading: boolean
  empty: boolean
  children: ReactNode
}

export function AnalyticsChartPanel<T extends string>(
  props: AnalyticsChartPanelProps<T>
) {
  const { t } = useTranslation()
  const Icon = props.icon
  let chart: ReactNode
  if (props.loading) {
    chart = (
      <div role='status' className='p-4'>
        <span className='sr-only'>{t('Loading')}</span>
        <Skeleton className='h-64 w-full sm:h-80' />
      </div>
    )
  } else if (props.empty) {
    chart = (
      <EmptyState
        icon={ChartNoAxesColumn}
        title={t('No data available')}
        className='text-muted-foreground min-h-40 p-5 md:p-6'
      />
    )
  } else {
    chart = (
      <div className='h-[300px] min-w-0 p-1.5 sm:h-96 sm:p-2'>
        {props.children}
      </div>
    )
  }

  return (
    <Tabs
      value={props.value}
      onValueChange={(value) => {
        const option = props.options.find((item) => item.value === value)
        if (option) props.onChange(option.value)
      }}
      className='bg-card @container min-w-0 gap-0 overflow-hidden rounded-2xl border shadow-xs sm:rounded-3xl'
    >
      <div className='border-border/65 flex min-w-0 flex-wrap items-center justify-between gap-3 border-b p-4 sm:px-5'>
        <div className='flex min-w-0 items-center gap-3'>
          <IconBadge tone={props.tone} size='title' className='rounded-xl'>
            <Icon />
          </IconBadge>
          <div className='min-w-0 space-y-0.5'>
            <h2 className='text-base font-semibold tracking-tight wrap-anywhere'>
              {props.title}
            </h2>
            {!props.loading && !props.empty && (
              <p className='text-muted-foreground text-xs leading-relaxed wrap-anywhere'>
                {t('Total:')}{' '}
                <span className='text-foreground font-medium tabular-nums'>
                  {props.total}
                </span>
              </p>
            )}
          </div>
        </div>
        <TabsList
          aria-label={props.title}
          className='w-full max-w-full flex-wrap rounded-xl group-data-horizontal/tabs:h-auto @xl:w-fit'
        >
          {props.options.map((option) => {
            const OptionIcon: LucideIcon | undefined =
              props.icons?.[option.value]
            return (
              <TabsTrigger
                key={option.value}
                value={option.value}
                className='data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-auto min-h-9 min-w-0 flex-auto rounded-lg px-3 text-xs wrap-anywhere whitespace-normal sm:text-sm'
              >
                {OptionIcon && (
                  <OptionIcon aria-hidden data-icon='inline-start' />
                )}
                {t(option.labelKey)}
              </TabsTrigger>
            )
          })}
        </TabsList>
      </div>
      <TabsContent
        aria-busy={props.loading}
        value={props.value}
        className='min-w-0'
      >
        {chart}
      </TabsContent>
    </Tabs>
  )
}
