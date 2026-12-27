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
import { memo, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Progress } from '@/components/ui/progress'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

const STATUS_SAMPLE_LIMIT = 24

export interface ModelPerfStripProps {
  perf?: PerfModelSummary
  variant?: 'strip' | 'compact'
  className?: string
}

export const ModelPerfStrip = memo(function ModelPerfStrip(
  props: ModelPerfStripProps
) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const variant = props.variant ?? 'strip'
  const successRate = props.perf?.success_rate
  const hasSuccessRate =
    successRate != null &&
    Number.isFinite(successRate) &&
    successRate >= 0 &&
    successRate <= 100
  const clampedRate = hasSuccessRate
    ? Math.min(100, Math.max(0, successRate))
    : 0

  const statusSamples = useMemo(
    () =>
      (props.perf?.recent_success_series ?? [])
        .filter(
          (point) =>
            Number.isFinite(point.ts) &&
            Number.isFinite(point.success_rate) &&
            point.success_rate >= 0 &&
            point.success_rate <= 100
        )
        .sort((a, b) => a.ts - b.ts)
        .slice(-STATUS_SAMPLE_LIMIT),
    [props.perf?.recent_success_series]
  )

  const latencyText = formatLatency(props.perf?.avg_latency_ms ?? 0)
  const throughputText = formatThroughput(props.perf?.avg_tps ?? 0)
  const rawRequests = props.perf?.request_count
  const hasRequests =
    rawRequests != null && Number.isFinite(rawRequests) && rawRequests > 0
  const requestText = hasRequests
    ? formatCompactNumber(rawRequests, locale)
    : '—'
  const rateText = hasSuccessRate ? formatUptimePct(clampedRate) : '—'
  const rateColorClass = hasSuccessRate
    ? getSuccessRateTextClass(clampedRate)
    : 'text-muted-foreground'
  const dotColorClass = getSuccessRateDotClass(
    hasSuccessRate ? clampedRate : Number.NaN
  )

  if (variant === 'compact') {
    const showFooterMeta = throughputText !== '—' || hasRequests
    return (
      <div
        role='group'
        aria-label={t('Performance metrics for the last 24 hours')}
        className={cn(
          'min-w-[144px] space-y-1.5 text-xs tabular-nums',
          props.className
        )}
      >
        <div className='flex items-center justify-between gap-2'>
          <span className='flex min-w-0 items-center gap-1.5'>
            <span
              aria-hidden='true'
              className={cn('size-2 shrink-0 rounded-full', dotColorClass)}
            />
            <span
              title={
                hasSuccessRate
                  ? t(
                      'Success rate excludes business rejections and includes the current partial hour.'
                    )
                  : t('No performance data available')
              }
              className={cn('font-mono font-semibold', rateColorClass)}
            >
              {rateText}
            </span>
          </span>
          {latencyText !== '—' && (
            <span
              title={t('Average latency')}
              className='text-muted-foreground shrink-0 font-mono text-[11px]'
            >
              {latencyText}
            </span>
          )}
        </div>

        {hasSuccessRate ? (
          <Progress
            value={clampedRate}
            max={100}
            aria-label={t('24h success rate')}
            className={cn(
              'w-full [&_[data-slot=progress-indicator]]:bg-current [&_[data-slot=progress-track]]:h-1.5',
              rateColorClass
            )}
          />
        ) : (
          <div
            aria-hidden='true'
            className='bg-muted h-1.5 w-full rounded-full'
          />
        )}

        {showFooterMeta && (
          <div className='text-muted-foreground flex items-center gap-2 font-mono text-[11px]'>
            {throughputText !== '—' && (
              <span title={t('Throughput')}>{throughputText}</span>
            )}
            {hasRequests && (
              <span title={t('Requests (24h)')}>{requestText}</span>
            )}
          </div>
        )}
      </div>
    )
  }

  return (
    <div
      role='group'
      aria-label={t('Performance metrics for the last 24 hours')}
      className={cn(
        'border-border/60 bg-muted/20 flex flex-wrap items-center justify-between gap-x-5 gap-y-2 border-t px-4 py-2.5 text-xs sm:px-5',
        props.className
      )}
    >
      <div className='flex min-w-0 flex-wrap items-center gap-2.5'>
        <span
          aria-hidden='true'
          className={cn('size-2 shrink-0 rounded-full', dotColorClass)}
        />
        <span
          title={t(
            'Success rate excludes business rejections and includes the current partial hour.'
          )}
          className='text-muted-foreground shrink-0'
        >
          {t('Success rate')}
        </span>

        {hasSuccessRate ? (
          <Progress
            value={clampedRate}
            max={100}
            aria-label={t('24h success rate')}
            className={cn(
              'w-24 sm:w-28 [&_[data-slot=progress-indicator]]:bg-current [&_[data-slot=progress-track]]:h-1.5',
              rateColorClass
            )}
          />
        ) : (
          <div
            aria-hidden='true'
            className='bg-muted h-1.5 w-24 rounded-full sm:w-28'
          />
        )}

        <span
          title={
            hasSuccessRate ? undefined : t('No performance data available')
          }
          className={cn('font-mono font-semibold tabular-nums', rateColorClass)}
        >
          {rateText}
        </span>

        {statusSamples.length > 0 && (
          <div
            role='img'
            aria-label={t('24h success rate')}
            className='hidden h-3 items-center gap-px sm:flex'
          >
            {statusSamples.map((sample) => (
              <span
                key={sample.ts}
                aria-hidden='true'
                className={cn(
                  'h-full w-[3px] shrink-0 rounded-xs',
                  getSuccessRateDotClass(sample.success_rate)
                )}
              />
            ))}
          </div>
        )}
      </div>

      <dl className='flex flex-wrap items-center gap-x-4 gap-y-1 tabular-nums'>
        <div
          title={t('Average latency')}
          className='flex items-baseline gap-1.5'
        >
          <dt className='text-muted-foreground'>{t('Latency short')}</dt>
          <dd className='text-foreground font-mono whitespace-nowrap'>
            {latencyText}
          </dd>
        </div>
        <div title={t('Throughput')} className='flex items-baseline gap-1.5'>
          <dt className='text-muted-foreground'>{t('Throughput short')}</dt>
          <dd className='text-foreground font-mono whitespace-nowrap'>
            {throughputText}
          </dd>
        </div>
        <div className='flex items-baseline gap-1.5'>
          <dt className='text-muted-foreground'>{t('Requests (24h)')}</dt>
          <dd className='text-foreground font-mono whitespace-nowrap'>
            {requestText}
          </dd>
        </div>
      </dl>
    </div>
  )
})
