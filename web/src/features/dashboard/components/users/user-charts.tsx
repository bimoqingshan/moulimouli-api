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
import { useQuery } from '@tanstack/react-query'
import { VChart } from '@visactor/react-vchart'
import { Users, Loader2 } from 'lucide-react'
import { useEffect, useMemo, useState, useRef, useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { IconBadge } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useTheme } from '@/context/theme-provider'
import { getUserQuotaDataByUsers } from '@/features/dashboard/api'
import {
  TIME_GRANULARITY_OPTIONS,
  TIME_RANGE_PRESETS,
} from '@/features/dashboard/constants'
import {
  getDefaultDays,
  saveGranularity,
  processUserChartData,
} from '@/features/dashboard/lib'
import type {
  ProcessedUserChartData,
  UserChartsFilters,
} from '@/features/dashboard/types'
import { requireServerSuccess } from '@/lib/server-error-message'
import { getRollingDateRange, type TimeGranularity } from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'

let themeManagerPromise: Promise<
  (typeof import('@visactor/vchart'))['ThemeManager']
> | null = null

const USER_CHARTS: {
  value: string
  labelKey: string
  specKey: keyof ProcessedUserChartData
}[] = [
  {
    value: 'rank',
    labelKey: 'User Consumption Ranking',
    specKey: 'spec_user_rank',
  },
  {
    value: 'trend',
    labelKey: 'User Consumption Trend',
    specKey: 'spec_user_trend',
  },
]

const TOP_USER_LIMIT_OPTIONS = [5, 10, 20, 50]

interface UserChartsProps {
  filters: UserChartsFilters
  onFiltersChange: (filters: UserChartsFilters) => void
}

export function UserCharts(props: UserChartsProps) {
  const { t } = useTranslation()
  const { resolvedTheme } = useTheme()
  const [themeReady, setThemeReady] = useState(false)
  const themeManagerRef = useRef<
    (typeof import('@visactor/vchart'))['ThemeManager'] | null
  >(null)

  // The selection is owned by the dashboard parent so it persists across
  // sub-section switches; the rolling window is derived from the chosen range.
  const timeGranularity = props.filters.timeGranularity
  const selectedRange = props.filters.selectedRange
  const topUserLimit = props.filters.topUserLimit
  const onFiltersChange = props.onFiltersChange

  const timeRange = useMemo(() => {
    const { start, end } = getRollingDateRange(selectedRange)
    return {
      start_timestamp: Math.floor(start.getTime() / 1000),
      end_timestamp: Math.floor(end.getTime() / 1000),
    }
  }, [selectedRange])

  const handleRangeChange = useCallback(
    (days: number) => {
      onFiltersChange({ ...props.filters, selectedRange: days })
    },
    [onFiltersChange, props.filters]
  )

  const handleGranularityChange = useCallback(
    (g: TimeGranularity) => {
      saveGranularity(g)
      onFiltersChange({
        ...props.filters,
        timeGranularity: g,
        selectedRange: getDefaultDays(g),
      })
    },
    [onFiltersChange, props.filters]
  )

  const handleTopUserLimitChange = useCallback(
    (limit: number) => {
      onFiltersChange({ ...props.filters, topUserLimit: limit })
    },
    [onFiltersChange, props.filters]
  )

  useEffect(() => {
    const updateTheme = async () => {
      setThemeReady(false)
      if (!themeManagerPromise) {
        themeManagerPromise = import('@visactor/vchart').then(
          (m) => m.ThemeManager
        )
      }
      const ThemeManager = await themeManagerPromise
      themeManagerRef.current = ThemeManager
      ThemeManager.setCurrentTheme(resolvedTheme === 'dark' ? 'dark' : 'light')
      setThemeReady(true)
    }
    updateTheme()
  }, [resolvedTheme])

  const {
    data: userData,
    isLoading,
    isError,
    refetch,
  } = useQuery({
    queryKey: ['dashboard', 'user-quota', timeRange],
    queryFn: async () =>
      requireServerSuccess(await getUserQuotaDataByUsers(timeRange)),
    select: (res) => (res.success ? res.data : []),
    staleTime: 60_000,
    retry: false,
    meta: { errorToast: false },
  })

  const chartData = useMemo(
    () =>
      processUserChartData(
        isLoading ? [] : (userData ?? []),
        timeGranularity,
        t,
        topUserLimit
      ),
    [userData, isLoading, timeGranularity, t, topUserLimit]
  )

  return (
    <div className='min-w-0 space-y-4'>
      <div className='bg-card flex min-w-0 flex-wrap items-center gap-3 rounded-2xl border p-3 shadow-xs sm:rounded-3xl sm:p-4'>
        <Tabs
          value={String(selectedRange)}
          onValueChange={(value) => handleRangeChange(Number(value))}
          className='w-full max-w-full min-w-0 @xl:w-auto'
        >
          <TabsList
            aria-label={t('Time range')}
            className='w-full max-w-full flex-wrap rounded-xl group-data-horizontal/tabs:h-auto @xl:w-fit'
          >
            {TIME_RANGE_PRESETS.map((preset) => (
              <TabsTrigger
                key={preset.days}
                value={String(preset.days)}
                className='data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-auto min-h-9 min-w-0 flex-auto rounded-lg px-2.5 text-xs wrap-anywhere whitespace-normal'
              >
                {t(preset.label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        <Tabs
          value={timeGranularity}
          onValueChange={(value) =>
            handleGranularityChange(value as TimeGranularity)
          }
          className='w-full max-w-full min-w-0 @xl:w-auto'
        >
          <TabsList
            aria-label={t('Time Granularity')}
            className='w-full max-w-full flex-wrap rounded-xl group-data-horizontal/tabs:h-auto @xl:w-fit'
          >
            {TIME_GRANULARITY_OPTIONS.map((opt) => (
              <TabsTrigger
                key={opt.value}
                value={opt.value}
                className='data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-auto min-h-9 min-w-0 flex-auto rounded-lg px-2.5 text-xs wrap-anywhere whitespace-normal'
              >
                {t(opt.label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        <Tabs
          value={String(topUserLimit)}
          onValueChange={(value) => handleTopUserLimitChange(Number(value))}
          className='w-full max-w-full min-w-0 @xl:w-auto'
        >
          <TabsList
            aria-label={t('Top Users')}
            className='w-full max-w-full flex-wrap rounded-xl group-data-horizontal/tabs:h-auto @xl:w-fit'
          >
            <span className='text-muted-foreground px-2 text-xs font-medium whitespace-nowrap'>
              {t('Top Users')}
            </span>
            {TOP_USER_LIMIT_OPTIONS.map((limit) => (
              <TabsTrigger
                key={limit}
                value={String(limit)}
                className='data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-auto min-h-9 min-w-0 flex-auto rounded-lg px-2.5 text-xs wrap-anywhere whitespace-normal'
              >
                {t('Top {{count}}', { count: limit })}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        {isLoading && (
          <Loader2
            aria-label={t('Loading')}
            className='text-muted-foreground size-4 motion-safe:animate-spin'
          />
        )}
      </div>

      {isError && (
        <ErrorState
          title={t('Failed to load')}
          onRetry={() => void refetch()}
          className='bg-card min-h-48 rounded-2xl border border-solid p-5'
        />
      )}
      {!isError && !isLoading && !userData?.length && (
        <EmptyState
          icon={Users}
          title={t('No data available')}
          className='bg-card min-h-48 rounded-2xl border border-solid p-5'
        />
      )}
      {!isError && (isLoading || Boolean(userData?.length)) && (
        <div className='grid gap-4'>
          {USER_CHARTS.map((chart) => {
            const spec = chartData[chart.specKey]

            return (
              <div
                key={chart.value}
                className='bg-card min-w-0 overflow-hidden rounded-2xl border shadow-xs sm:rounded-3xl'
              >
                <div className='border-border/65 flex w-full items-center gap-3 border-b p-4 sm:px-5'>
                  <IconBadge tone='info' size='title' className='rounded-xl'>
                    <Users />
                  </IconBadge>
                  <h2 className='text-base font-semibold tracking-tight wrap-anywhere'>
                    {t(chart.labelKey)}
                  </h2>
                </div>

                <div
                  aria-busy={isLoading || !themeReady}
                  className='h-[300px] min-w-0 p-1.5 sm:h-96 sm:p-2'
                >
                  {isLoading || !themeReady ? (
                    <Skeleton className='h-full w-full' />
                  ) : (
                    spec && (
                      <VChart
                        key={`user-${chart.value}-${topUserLimit}-${resolvedTheme}`}
                        spec={{
                          ...spec,
                          theme: resolvedTheme === 'dark' ? 'dark' : 'light',
                          background: 'transparent',
                        }}
                        option={VCHART_OPTION}
                      />
                    )
                  )}
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
