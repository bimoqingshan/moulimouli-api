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
import { Activity, CircleAlert, CircleDashed, LoaderCircle } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { Progress } from '@/components/ui/progress'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type { RouteMetricsState } from '@/features/performance-metrics/lib/route-metrics'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatCompactNumber,
  formatNumber,
  formatTimestampToDate,
} from '@/lib/format'
import { cn } from '@/lib/utils'

export interface ModelPerfStripProps {
  perf?: PerfModelSummary
  state?: RouteMetricsState
  variant?: 'strip' | 'compact' | 'inline' | 'trend'
  windowStart?: number
  className?: string
}

export const ModelPerfStrip = memo(function ModelPerfStrip({
  perf,
  state = 'ready',
  variant = 'strip',
  windowStart,
  className,
}: ModelPerfStripProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const label = t('7-day success rate')
  const full = variant === 'strip'
  const compact = variant === 'compact'
  const rate = perf?.success_rate
  if (
    state !== 'ready' ||
    !perf ||
    rate == null ||
    !Number.isFinite(rate) ||
    rate < 0 ||
    rate > 100 ||
    !perf.request_count
  ) {
    const Icon = {
      error: CircleAlert,
      loading: LoaderCircle,
      disabled: CircleDashed,
      ready: CircleDashed,
    }[state]
    const message = {
      loading: t('Loading metrics'),
      error: t('Metrics unavailable'),
      disabled: t('Metrics disabled'),
      ready: full ? t('No requests in the last 7 days') : t('No samples'),
    }[state]
    return (
      <span
        role='group'
        aria-label={label}
        className={cn(
          'text-muted-foreground inline-flex min-w-0 items-center gap-1.5 text-xs font-normal',
          state === 'error' && 'text-amber-700 dark:text-amber-400',
          className
        )}
      >
        <Icon
          aria-hidden='true'
          className={cn(
            'size-3.5 shrink-0',
            state === 'loading' && 'motion-safe:animate-spin'
          )}
        />
        {full && <span>{t('Success rate')} ·</span>}
        <span>{message}</span>
      </span>
    )
  }

  const rateClass = getSuccessRateTextClass(rate)
  const requests =
    perf.request_count === 1
      ? t('1 request')
      : t('{{amount}} requests', {
          amount: formatCompactNumber(perf.request_count, locale),
        })
  const latency = formatLatency(perf.avg_latency_ms)
  const ttft = formatLatency(perf.avg_ttft_ms ?? 0)
  const tps = formatThroughput(perf.avg_tps)
  const indicator = (
    <span
      className='inline-flex shrink-0 items-center gap-1.5'
      title={t(
        'Success rate excludes business rejections and includes the current partial hour.'
      )}
    >
      <span
        aria-hidden='true'
        className={cn('size-2 rounded-full', getSuccessRateDotClass(rate))}
      />
      {full && <span className='text-muted-foreground'>{label}</span>}
      <span className={cn('font-mono text-[13px] font-semibold', rateClass)}>
        {formatUptimePct(rate)}
      </span>
    </span>
  )
  const count = (
    <span
      title={formatNumber(perf.request_count, locale)}
      className='text-muted-foreground whitespace-nowrap'
    >
      {requests}
    </span>
  )
  const progress = (
    <Progress
      value={rate}
      max={100}
      aria-label={label}
      className={cn(
        '[&_[data-slot=progress-indicator]]:bg-current [&_[data-slot=progress-track]]:bg-muted-foreground/15',
        full ? 'w-20' : 'w-full',
        rateClass
      )}
    />
  )

  const trend = variant === 'trend'
  const dailyRates = (full || trend) && perf.days && (
    <span
      className={cn(
        'inline-flex items-stretch gap-0.5',
        trend ? 'h-3.5' : 'h-4'
      )}
      role='img'
      aria-label={t('Daily success rate, oldest to newest')}
    >
      {perf.days.map((day, i) => {
        const dayStart = (windowStart ?? 0) + i * 86400
        const start = windowStart
          ? formatTimestampToDate(dayStart).slice(0, 16)
          : ''
        const description = day
          ? [
              formatUptimePct(day.success_rate),
              t('{{amount}} requests', {
                amount: formatNumber(day.request_count, locale),
              }),
            ].join(' · ')
          : t('No samples')
        return (
          <span
            key={dayStart}
            title={[start, description].filter(Boolean).join(' · ')}
            aria-hidden='true'
            className={cn(
              'rounded-xs',
              trend ? 'w-1.5' : 'w-2',
              day
                ? getSuccessRateDotClass(day.success_rate)
                : 'bg-muted-foreground/15'
            )}
          />
        )
      })}
    </span>
  )

  if (trend) {
    return (
      <span
        role='group'
        aria-label={label}
        className={cn(
          'inline-flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-xs font-normal tabular-nums',
          className
        )}
      >
        <span className='text-foreground text-[13px] font-semibold'>
          {formatUptimePct(rate)}
        </span>
        {dailyRates}
        {count}
      </span>
    )
  }

  if (variant === 'inline') {
    return (
      <span
        role='group'
        aria-label={label}
        className={cn(
          'inline-flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs tabular-nums',
          className
        )}
      >
        {indicator}
        {count}
      </span>
    )
  }

  if (compact) {
    return (
      <div
        role='group'
        aria-label={label}
        className={cn(
          'w-full max-w-44 min-w-0 space-y-1 text-xs tabular-nums',
          className
        )}
      >
        <div className='flex flex-wrap items-center gap-x-2'>
          {indicator}
          {count}
        </div>
        {progress}
        {(latency !== '—' || ttft !== '—') && (
          <div className='text-muted-foreground flex flex-wrap gap-x-2'>
            {latency !== '—' && (
              <span title={t('Average latency')}>{latency}</span>
            )}
            {ttft !== '—' && (
              <span title={t('Time to first token')}>TTFT {ttft}</span>
            )}
          </div>
        )}
      </div>
    )
  }

  return (
    <div
      role='group'
      aria-label={label}
      className={cn(
        'flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2 text-xs tabular-nums',
        className
      )}
    >
      <div className='flex flex-wrap items-center gap-2'>
        {indicator}
        {progress}
      </div>
      {dailyRates}
      {count}
      {latency !== '—' && (
        <span
          className='flex items-center gap-1.5'
          title={t('Average latency')}
        >
          <Activity
            aria-hidden='true'
            className='text-muted-foreground size-3.5'
          />
          <span className='text-muted-foreground'>{t('Latency short')}</span>
          {latency}
        </span>
      )}
      {ttft !== '—' && (
        <span title={t('Time to first token')}>TTFT {ttft}</span>
      )}
      {tps !== '—' && <span title={t('Throughput')}>{tps}</span>}
      {!!perf.unassigned_count && (
        <span className='text-muted-foreground'>
          {t('{{amount}} requests cannot be attributed to a current route', {
            amount: formatNumber(perf.unassigned_count, locale),
          })}
        </span>
      )}
    </div>
  )
})
