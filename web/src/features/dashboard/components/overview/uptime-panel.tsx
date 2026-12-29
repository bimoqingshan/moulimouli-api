import { useQuery } from '@tanstack/react-query'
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
import { Activity, RotateCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { getUptimeStatus } from '@/features/dashboard/api'
import { formatUptimePct } from '@/features/performance-metrics/lib/format'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { PanelWrapper } from '../ui/panel-wrapper'

export function UptimePanel() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const {
    data: groups = [],
    isLoading,
    isFetching,
    isError,
    refetch,
  } = useQuery({
    queryKey: ['dashboard', 'uptime'],
    queryFn: async () =>
      requireServerSuccess(await getUptimeStatus()).data ?? [],
    staleTime: 60_000,
    retry: false,
    meta: { errorToast: false },
  })
  const states: Record<number, { color: string; label: string }> = {
    1: { color: 'bg-success', label: t('Online') },
    0: { color: 'bg-destructive', label: t('Offline') },
    2: { color: 'bg-warning', label: t('Pending') },
    3: { color: 'bg-info', label: t('Maintenance') },
  }
  return (
    <PanelWrapper
      title={
        <span className='flex items-center gap-2'>
          <IconBadge tone='success' size='sm'>
            <Activity />
          </IconBadge>
          {t('Uptime')}
        </span>
      }
      description={t('Grouped monitor status from Uptime Kuma')}
      loading={isLoading}
      error={isError}
      empty={!groups.length}
      emptyMessage={t('No uptime monitoring configured')}
      headerActions={
        <Button
          variant='outline'
          size='icon-lg'
          onClick={() => void refetch()}
          disabled={isFetching}
          aria-label={t('Refresh')}
          title={t('Refresh')}
        >
          <RotateCw
            className={cn(isFetching && 'motion-safe:animate-spin')}
            aria-hidden='true'
          />
        </Button>
      }
    >
      <ScrollArea className='[&_[data-slot=scroll-area-viewport]]:max-h-80'>
        {groups.map((group) => (
          <div key={group.categoryName}>
            <div className='bg-muted/40 text-muted-foreground flex items-center gap-2 px-4 py-2 text-xs sm:px-5'>
              <h4 className='font-medium wrap-anywhere'>
                {group.categoryName}
              </h4>
              <span className='font-mono tabular-nums'>
                {formatNumber(group.monitors?.length ?? 0, locale)}
              </span>
            </div>
            {!group.monitors?.length && (
              <p className='text-muted-foreground px-4 py-3 text-sm sm:px-5'>
                {t('No data available')}
              </p>
            )}
            <ul className='divide-y'>
              {group.monitors?.map((monitor) => {
                const state = states[monitor.status]
                const hasUptime =
                  Number.isFinite(monitor.uptime) &&
                  monitor.uptime >= 0 &&
                  monitor.uptime <= 1
                return (
                  <li
                    key={`${monitor.group ?? ''}-${monitor.name}`}
                    className='flex items-center justify-between gap-3 px-4 py-3 sm:px-5'
                  >
                    <div className='flex min-w-0 items-start gap-2.5'>
                      <span
                        className={cn(
                          'mt-1.5 size-2 shrink-0 rounded-full',
                          state?.color ?? 'bg-muted-foreground'
                        )}
                        aria-hidden='true'
                      />
                      <div className='min-w-0 wrap-anywhere'>
                        <div className='text-sm font-medium'>
                          {monitor.name}
                        </div>
                        <div className='text-muted-foreground text-xs'>
                          {state?.label ?? t('Unknown')}
                          {monitor.group && <span> · {monitor.group}</span>}
                        </div>
                      </div>
                    </div>
                    <span className='shrink-0 font-mono text-sm font-semibold tabular-nums'>
                      {formatUptimePct(
                        hasUptime ? monitor.uptime * 100 : Number.NaN
                      )}
                    </span>
                  </li>
                )
              })}
            </ul>
          </div>
        ))}
      </ScrollArea>
    </PanelWrapper>
  )
}
