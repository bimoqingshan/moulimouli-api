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
import { Gauge, HeartPulse, RotateCw, Timer } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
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
      title={
        <span className='flex items-center gap-2'>
          <IconBadge tone='success' size='sm'>
            <HeartPulse />
          </IconBadge>
          {t('Performance health')}
        </span>
      }
      description={t('Performance metrics for the last 24 hours')}
      loading={metricsQuery.isLoading}
      empty={!metricsQuery.data && metricsQuery.isError}
      error={metricsQuery.isError}
      headerActions={
        <Button
          variant='outline'
          size='icon-lg'
          onClick={() => void metricsQuery.refetch()}
          disabled={metricsQuery.isFetching}
          aria-label={t('Refresh')}
          title={t('Refresh')}
        >
          <RotateCw
            className={cn(
              metricsQuery.isFetching && 'motion-safe:animate-spin'
            )}
            aria-hidden
          />
        </Button>
      }
    >
      <div className='@container space-y-4 p-4 sm:p-5'>
        <div className='grid gap-2 @lg:grid-cols-3'>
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
          <div>
            <span className='text-muted-foreground mb-2 block text-xs font-medium'>
              {t('Top models by traffic')}
            </span>
            <div className='grid grid-cols-1 gap-x-6 @xl:grid-cols-2'>
              {topModels.map((model) => (
                <div
                  key={model.model_name}
                  className='flex min-w-0 items-center justify-between gap-3 border-b py-2.5 last:border-0'
                >
                  <span className='min-w-0 flex-1 font-mono text-xs wrap-anywhere'>
                    {model.model_name}
                  </span>
                  <span className='inline-flex shrink-0 items-center gap-1'>
                    <span
                      className={cn(
                        'size-1.5 rounded-full',
                        getSuccessRateDotClass(model.success_rate)
                      )}
                      aria-hidden='true'
                    />
                    <span
                      className={cn(
                        'font-mono text-sm font-semibold tabular-nums',
                        getSuccessRateTextClass(model.success_rate)
                      )}
                    >
                      {formatUptimePct(model.success_rate)}
                    </span>
                  </span>
                </div>
              ))}
            </div>
          </div>
        ) : (
          <p className='text-muted-foreground py-3 text-center text-sm'>
            {t('No performance data available')}
          </p>
        )}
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
    <div className='bg-muted/40 flex min-w-0 items-center justify-between gap-2 rounded-xl px-3 py-3 @lg:flex-col @lg:items-start'>
      <div className='text-muted-foreground flex items-center gap-2 text-xs font-medium wrap-anywhere'>
        <IconBadge tone={props.tone} size='xs'>
          <Icon />
        </IconBadge>
        {props.label}
      </div>
      <div
        className={cn(
          'text-base font-semibold tracking-tight wrap-anywhere tabular-nums @lg:text-xl',
          props.valueClassName
        )}
      >
        {props.value}
      </div>
    </div>
  )
}
