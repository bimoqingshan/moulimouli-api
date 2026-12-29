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
import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { getUserQuotaDates } from '@/features/dashboard/api'
import { useModelStatCardsConfig } from '@/features/dashboard/hooks/use-dashboard-config'
import {
  buildQueryParams,
  calculateDashboardStats,
  getDefaultDays,
} from '@/features/dashboard/lib'
import type {
  QuotaDataItem,
  DashboardFilters,
} from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatNumber, formatQuota } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { computeTimeRange } from '@/lib/time'
import { useAuthStore } from '@/stores/auth-store'

import { StatCard } from '../ui/stat-card'

interface LogStatCardsProps {
  filters?: DashboardFilters
  onDataUpdate?: (
    data: QuotaDataItem[],
    loading: boolean,
    error: boolean
  ) => void
}

const MAX_INLINE_STAT_CHARS = 7

function formatStatNumber(value: number, locale: Intl.LocalesArgument) {
  const fullValue = formatNumber(value, locale)
  const displayValue =
    fullValue.length > MAX_INLINE_STAT_CHARS
      ? formatCompactNumber(value, locale)
      : fullValue

  return {
    displayValue,
    fullValue,
  }
}

export function LogStatCards(props: LogStatCardsProps) {
  const { t, i18n } = useTranslation()
  const statCardsConfig = useModelStatCardsConfig()
  const user = useAuthStore((state) => state.auth.user)
  const isAdmin = Boolean(user?.role && user.role >= ROLE.ADMIN)
  const { filters, onDataUpdate } = props
  const params = useMemo(() => {
    const timeRange = computeTimeRange(
      getDefaultDays(filters?.time_granularity),
      filters?.start_timestamp,
      filters?.end_timestamp
    )
    return buildQueryParams(timeRange, filters)
  }, [filters])

  const { data, isPending, isError, refetch } = useQuery({
    queryKey: ['dashboard', 'models', user?.id, isAdmin, params],
    queryFn: async () =>
      requireServerSuccess(await getUserQuotaDates(params, isAdmin)).data ?? [],
    enabled: Boolean(user),
    retry: false,
    meta: { errorToast: false },
  })

  useEffect(() => {
    onDataUpdate?.(data ?? [], isPending, isError)
  }, [data, isPending, isError, onDataUpdate])

  const stats = useMemo(() => calculateDashboardStats(data ?? []), [data])
  const timeRangeMinutes = (params.end_timestamp - params.start_timestamp) / 60
  if (isError) {
    return (
      <ErrorState
        title={t('Failed to load')}
        onRetry={() => void refetch()}
        className='bg-card min-h-40 rounded-2xl border border-solid p-4'
      />
    )
  }
  const adaptedStats = {
    rpm: stats.totalCount,
    quota: stats.totalQuota,
    tpm: stats.totalTokens,
    cacheRead: stats.totalCacheReadTokens,
    cacheCreation: stats.totalCacheCreationTokens,
  }

  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const items = statCardsConfig.map((config) => {
    const rawValue = config.getValue(adaptedStats, timeRangeMinutes)
    const formatted =
      config.key === 'quota'
        ? {
            displayValue: formatQuota(rawValue),
            fullValue: formatQuota(rawValue),
          }
        : formatStatNumber(rawValue, locale)

    return {
      key: config.key,
      title: config.title,
      value: formatted.displayValue,
      fullValue: formatted.fullValue,
      desc: config.description,
      icon: config.icon,
      iconTone: config.iconTone,
    }
  })

  return (
    <div className='@container min-w-0 overflow-hidden rounded-2xl border shadow-xs sm:rounded-3xl'>
      <div className='bg-border grid grid-cols-2 gap-px @2xl:grid-cols-4 @min-[68rem]:grid-cols-7'>
        {items.map((it) => (
          <div
            key={it.key}
            className='bg-card hover:bg-muted/95 min-w-0 p-3 last:col-span-2 motion-safe:transition-colors @xl:p-4 @min-[68rem]:last:col-span-1 @7xl:p-5'
          >
            <StatCard
              compact
              title={it.title}
              value={it.value}
              fullValue={it.fullValue}
              description={it.desc}
              icon={it.icon}
              iconTone={it.iconTone}
              loading={isPending}
            />
          </div>
        ))}
      </div>
    </div>
  )
}
