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
import { Gauge, HeartPulse, Timer } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { getDashboardPerfMetricsSummary } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { PanelWrapper } from '../ui/panel-wrapper'

const PERFORMANCE_WINDOW_HOURS = 24
const TOP_MODEL_LIMIT = 6

export function PerformanceHealthPanel() {
  const { t } = useTranslation()
  const metricsQuery = useQuery({
    queryKey: ['dashboard-perf-metrics-summary', PERFORMANCE_WINDOW_HOURS],
    queryFn: async () =>
      requireServerSuccess(
        await getDashboardPerfMetricsSummary(PERFORMANCE_WINDOW_HOURS)
      ),
    staleTime: 60 * 1000,
    retry: false,
    meta: { errorToast: false },
  })

  const models = useMemo(
    () => metricsQuery.data?.data.models ?? [],
    [metricsQuery.data]
  )

  const summary = metricsQuery.data?.data.summary

  const topModels = useMemo(() => models.slice(0, TOP_MODEL_LIMIT), [models])
  return (
    <PanelWrapper
      title={t('Performance health')}
      icon={HeartPulse}
      tone='success'
      description={t('Performance metrics for the last 24 hours')}
      loading={metricsQuery.isLoading}
      empty={!metricsQuery.data && metricsQuery.isError}
      error={metricsQuery.isError}
      refreshing={metricsQuery.isFetching}
      onRefresh={() => void metricsQuery.refetch()}
    >
      <div className='@container/health p-4 sm:p-5'>
        <div className='grid min-w-0 items-center gap-4 @5xl/health:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] @5xl/health:gap-6'>
          <div className='bg-muted/45 border-border/50 grid min-w-0 divide-y rounded-2xl border px-4 py-1 @lg/health:grid-cols-3 @lg/health:divide-x @lg/health:divide-y-0 @lg/health:px-1 @lg/health:py-4'>
            <MetricCell
              icon={HeartPulse}
              label={t('Success rate')}
              value={formatUptimePct(summary?.success_rate ?? Number.NaN)}
              valueClassName={getSuccessRateTextClass(
                summary?.success_rate ?? Number.NaN
              )}
              tone='success'
            />
            <MetricCell
              icon={Timer}
              label={t('Average latency')}
              value={formatLatency(summary?.avg_latency_ms ?? 0)}
              tone='warning'
            />
            <MetricCell
              icon={Gauge}
              label={t('Throughput')}
              value={formatThroughput(summary?.avg_tps ?? 0)}
              tone='info'
            />
          </div>

          {topModels.length ? (
            <div className='min-w-0'>
              <span className='text-muted-foreground mb-1.5 block text-xs font-medium'>
                {t('Top models by traffic')}
              </span>
              <ul className='grid grid-cols-1 gap-x-6 @xl/health:grid-cols-2'>
                {topModels.map((model) => (
                  <li
                    key={model.model_name}
                    className='border-border/55 flex min-w-0 items-center justify-between gap-3 border-b py-2 last:border-0 @xl/health:[&:nth-last-child(2):odd]:border-0'
                  >
                    <span className='min-w-0 flex-1 font-mono text-xs wrap-anywhere'>
                      {model.model_name}
                    </span>
                    <span className='inline-flex shrink-0 items-center gap-1.5'>
                      <span
                        className={cn(
                          'size-1.5 rounded-full',
                          getSuccessRateDotClass(model.success_rate)
                        )}
                        aria-hidden='true'
                      />
                      <span
                        className={cn(
                          'text-sm font-semibold tabular-nums',
                          getSuccessRateTextClass(model.success_rate)
                        )}
                      >
                        {formatUptimePct(model.success_rate)}
                      </span>
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <p className='text-muted-foreground text-center text-sm'>
              {t('No performance data available')}
            </p>
          )}
        </div>
      </div>
    </PanelWrapper>
  )
}

function MetricCell(props: {
  icon: React.ComponentType<{ className?: string }>
  label: string
  value: string
  valueClassName?: string
  tone: IconBadgeTone
}) {
  const Icon = props.icon
  return (
    <div className='border-border/70 flex min-w-0 items-center justify-between gap-2 py-3 @lg/health:flex-col @lg/health:items-start @lg/health:px-3 @lg/health:py-0 @7xl/health:px-5'>
      <div className='text-muted-foreground flex items-center gap-2 text-xs font-medium wrap-anywhere'>
        <IconBadge tone={props.tone} size='xs'>
          <Icon />
        </IconBadge>
        {props.label}
      </div>
      <div
        className={cn(
          'text-base font-semibold tracking-tight wrap-anywhere tabular-nums @lg/health:text-xl @7xl/health:text-2xl',
          props.valueClassName
        )}
      >
        {props.value}
      </div>
    </div>
  )
}
