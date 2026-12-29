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
import { Link } from '@tanstack/react-router'
import { ArrowUpRight, RotateCw, Wallet } from 'lucide-react'
import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { StaggerContainer, StaggerItem } from '@/components/page-transition'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getUserQuotaDates } from '@/features/dashboard/api'
import { useSummaryCardsConfig } from '@/features/dashboard/hooks/use-dashboard-config'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { getCurrencyLabel, isCurrencyDisplayEnabled } from '@/lib/currency'
import { formatNumber, formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { computeTimeRange } from '@/lib/time'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { StatCard } from '../ui/stat-card'

const SUMMARY_SPARKLINE_BUCKETS = 12

function getBucketIndex(
  timestamp: number,
  start: number,
  end: number,
  bucketCount: number
): number {
  if (end <= start) return 0
  const ratio = (timestamp - start) / (end - start)
  return Math.min(bucketCount - 1, Math.max(0, Math.floor(ratio * bucketCount)))
}

function buildSummarySparklines(
  data: QuotaDataItem[],
  start: number,
  end: number
) {
  const usage = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)
  const requests = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)

  for (const item of data) {
    const timestamp = Number(item.created_at) || start
    const index = getBucketIndex(
      timestamp,
      start,
      end,
      SUMMARY_SPARKLINE_BUCKETS
    )
    usage[index] += Number(item.quota) || 0
    requests[index] += Number(item.count) || 0
  }

  return { usage, requests }
}

function getRunwayDays(
  remainQuota: number,
  recentUsage: number
): number | null {
  if (remainQuota <= 0 || recentUsage <= 0) return null
  const days = remainQuota / recentUsage
  if (!Number.isFinite(days)) return null
  return days
}

type HealthLevel = 'healthy' | 'caution' | 'critical'

function getHealthLevel(remainQuota: number, recentUsage: number): HealthLevel {
  if (remainQuota <= 0) return 'critical'
  const days = getRunwayDays(remainQuota, recentUsage)
  if (days !== null && days < 3) return 'caution'
  return 'healthy'
}

const HEALTH_CONFIG: Record<
  HealthLevel,
  { dotClass: string; labelKey: string }
> = {
  healthy: {
    dotClass: 'bg-success',
    labelKey: 'Healthy',
  },
  caution: {
    dotClass: 'bg-warning',
    labelKey: 'Low balance',
  },
  critical: {
    dotClass: 'bg-destructive',
    labelKey: 'Balance depleted',
  },
}

export function SummaryCards() {
  const { t, i18n } = useTranslation()
  const titleId = useId()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const showWallet = useIsSidebarModuleVisible('/wallet')
  const user = useAuthStore((state) => state.auth.user)
  const { status, loading } = useStatus()

  const summaryTimeRange = useMemo(() => computeTimeRange(1), [])
  const remainQuota = Number(user?.quota ?? 0)
  const usedQuota = Number(user?.used_quota ?? 0)
  const requestCount = Number(user?.request_count ?? 0)

  const usageTrendQuery = useQuery({
    queryKey: [
      'dashboard',
      'overview',
      'summary-sparklines',
      user?.id,
      summaryTimeRange.start_timestamp,
      summaryTimeRange.end_timestamp,
    ],
    queryFn: async () =>
      requireServerSuccess(
        await getUserQuotaDates({
          start_timestamp: summaryTimeRange.start_timestamp,
          end_timestamp: summaryTimeRange.end_timestamp,
          default_time: 'hour',
        })
      ),
    enabled: Boolean(user),
    staleTime: 60_000,
    retry: false,
    meta: { errorToast: false },
  })

  const summaryLoading = !user || loading
  const hasUsageData = usageTrendQuery.isSuccess
  const currencyEnabledFromStore = isCurrencyDisplayEnabled()
  const statusCurrencyFlag =
    typeof status?.display_in_currency === 'boolean'
      ? Boolean(status.display_in_currency)
      : undefined
  const currencyEnabled =
    statusCurrencyFlag !== undefined
      ? statusCurrencyFlag
      : currencyEnabledFromStore
  const currencyLabel = currencyEnabled ? getCurrencyLabel() : 'Tokens'

  const sparklineData = useMemo(
    () =>
      buildSummarySparklines(
        usageTrendQuery.data?.data ?? [],
        summaryTimeRange.start_timestamp,
        summaryTimeRange.end_timestamp
      ),
    [
      summaryTimeRange.end_timestamp,
      summaryTimeRange.start_timestamp,
      usageTrendQuery.data?.data,
    ]
  )

  const recentUsage = useMemo(
    () =>
      (usageTrendQuery.data?.data ?? []).reduce(
        (total, item) => total + (Number(item.quota) || 0),
        0
      ),
    [usageTrendQuery.data?.data]
  )

  const healthLevel = getHealthLevel(remainQuota, recentUsage)
  const healthCfg = HEALTH_CONFIG[healthLevel]
  const runwayDays = getRunwayDays(remainQuota, recentUsage)

  const todayUsageDisplay = formatQuota(recentUsage)
  let runwayDisplay: string
  if (runwayDays !== null) {
    if (runwayDays < 1) {
      runwayDisplay = t('Less than 1 day left')
    } else if (runwayDays > 999) {
      runwayDisplay = `999+ ${t('days')}`
    } else {
      runwayDisplay = `~${formatNumber(Math.floor(runwayDays), locale)} ${t('days')}`
    }
  } else {
    runwayDisplay = t('No recent usage')
  }

  const items = useSummaryCardsConfig({
    usedDisplay: formatQuota(usedQuota),
    requestCountDisplay: formatNumber(requestCount, locale),
    todayUsageDisplay,
    currencyEnabled,
    currencyLabel,
  })

  return (
    <section aria-labelledby={titleId} className='@container min-w-0 space-y-3'>
      <div>
        <h3 id={titleId} className='text-lg font-semibold tracking-tight'>
          {t('Usage at a glance')}
        </h3>
        <p className='text-muted-foreground mt-1 text-sm'>
          {t('Monitor balance, usage, and request volume')}
        </p>
      </div>
      <StaggerContainer className='grid grid-cols-2 gap-2.5 @xl:gap-3 @4xl:grid-cols-4'>
        <StaggerItem className='bg-foreground text-background dark:bg-card dark:text-card-foreground flex min-w-0 flex-col gap-3 rounded-2xl border p-3.5 shadow-xs @xl:p-5'>
          <div className='flex flex-wrap items-center justify-between gap-1.5 text-xs font-medium @xl:text-sm'>
            <span className='flex items-center gap-2'>
              <Wallet aria-hidden className='size-4 shrink-0' />
              {t('Credit remaining')}
            </span>
            {!summaryLoading && (hasUsageData || remainQuota <= 0) && (
              <span className='flex items-center gap-1.5 text-xs'>
                <span
                  className={cn(
                    'size-1.5 shrink-0 rounded-full',
                    healthCfg.dotClass
                  )}
                  aria-hidden
                />
                {t(healthCfg.labelKey)}
              </span>
            )}
          </div>
          {summaryLoading ? (
            <Skeleton className='bg-muted/25 h-8 w-2/3' />
          ) : (
            <div className='text-xl font-semibold tracking-tight wrap-anywhere tabular-nums @xl:text-2xl'>
              {formatQuota(remainQuota)}
            </div>
          )}
          {!summaryLoading && hasUsageData && remainQuota > 0 && (
            <div className='flex flex-wrap items-center gap-x-1.5 text-xs leading-relaxed opacity-85'>
              {runwayDays !== null && <span>{t('Runway')}</span>}
              <span className='tabular-nums'>{runwayDisplay}</span>
            </div>
          )}
          {showWallet && (
            <Link
              to='/wallet'
              className={cn(
                buttonVariants({ size: 'lg' }),
                'gateway-action mt-auto h-auto min-h-9 w-full justify-between py-2 whitespace-normal'
              )}
            >
              {t('Wallet')}
              <ArrowUpRight aria-hidden data-icon='inline-end' />
            </Link>
          )}
        </StaggerItem>
        {items.map((item) => {
          const isRecent = item.key === 'todayUsage'
          const failed = isRecent && usageTrendQuery.isError
          let sparkline: number[] | undefined
          if (hasUsageData && recentUsage > 0 && isRecent) {
            sparkline = sparklineData.usage
          } else if (
            hasUsageData &&
            item.key === 'requests' &&
            sparklineData.requests.some(Boolean)
          ) {
            sparkline = sparklineData.requests
          }
          return (
            <StaggerItem
              key={item.key}
              className='bg-card min-w-0 rounded-2xl border p-3.5 shadow-xs @xl:p-5'
            >
              <StatCard
                title={item.title}
                value={item.value}
                description={failed ? t('Failed to load') : item.description}
                icon={item.icon}
                tone={isRecent ? 'accent-1' : 'accent-3'}
                iconTone='neutral'
                sparkline={sparkline}
                sparklineVariant={isRecent ? 'line' : 'bars'}
                sparklineLabel={
                  item.key === 'requests' ? t('Requests (24h)') : undefined
                }
                loading={
                  summaryLoading || (isRecent && usageTrendQuery.isPending)
                }
                error={failed}
                action={
                  failed && (
                    <Button
                      variant='outline'
                      className='h-auto min-h-9 w-fit max-w-full py-2 whitespace-normal'
                      onClick={() => void usageTrendQuery.refetch()}
                      disabled={usageTrendQuery.isFetching}
                    >
                      <RotateCw data-icon='inline-start' aria-hidden />
                      {t('Retry')}
                    </Button>
                  )
                }
              />
            </StaggerItem>
          )
        })}
      </StaggerContainer>
    </section>
  )
}
