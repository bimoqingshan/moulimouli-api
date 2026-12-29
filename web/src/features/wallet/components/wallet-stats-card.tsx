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
import { Activity, ArrowDown, BarChart3, Plus, WalletCards } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { formatNumber, formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { UserWalletData } from '../types'

interface WalletStatsCardProps {
  user: UserWalletData | null
  loading?: boolean
  showPlans?: boolean
}

export function WalletStatsCard(props: WalletStatsCardProps) {
  const { t } = useTranslation()
  const stats = [
    {
      label: t('Total Usage'),
      value: formatQuota(props.user?.used_quota ?? 0),
      icon: BarChart3,
    },
    {
      label: t('API Requests'),
      value: formatNumber(props.user?.request_count ?? 0),
      icon: Activity,
    },
  ]
  return (
    <Card
      data-card-hover='false'
      aria-busy={props.loading}
      className='grid min-w-0 gap-0 p-0 @min-[46rem]/wallet:grid-cols-[minmax(0,1.15fr)_minmax(0,1.5fr)]'
    >
      <div className='bg-foreground text-background dark:bg-muted/55 dark:text-foreground flex min-w-0 flex-col items-start gap-3 px-5 py-5 sm:px-6 sm:py-6'>
        <h3 className='inline-flex items-center gap-2 text-sm font-medium'>
          <WalletCards className='size-4' aria-hidden='true' />
          {t('Current Balance')}
        </h3>
        {props.loading ? (
          <Skeleton className='h-10 w-36 bg-current/20' />
        ) : (
          <strong className='max-w-full text-3xl leading-tight font-semibold tracking-tight wrap-anywhere tabular-nums sm:text-4xl'>
            {formatQuota(props.user?.quota ?? 0)}
          </strong>
        )}
        <div className='mt-1 flex max-w-full flex-wrap items-center gap-2'>
          <a
            href='#wallet-add-funds'
            className={cn(
              buttonVariants(),
              'gateway-action h-10 max-w-full gap-1.5 px-4 text-sm font-semibold'
            )}
          >
            <Plus aria-hidden='true' />
            {t('Recharge')}
          </a>
          {props.showPlans && (
            <a
              href='#wallet-plans'
              className={cn(
                buttonVariants({ variant: 'ghost' }),
                'h-auto min-h-10 max-w-full gap-1.5 px-3 py-2 whitespace-normal hover:bg-current/10 hover:text-inherit'
              )}
            >
              {t('Subscription Plans')}
              <ArrowDown aria-hidden='true' />
            </a>
          )}
        </div>
      </div>
      <dl className='grid min-w-0 grid-cols-2 items-center divide-x py-5'>
        {stats.map((item) => (
          <div key={item.label} className='min-w-0 space-y-2 px-4 sm:px-6'>
            <dt className='text-muted-foreground flex items-center gap-1.5 text-xs font-medium wrap-anywhere sm:text-sm'>
              <item.icon className='size-4 shrink-0' aria-hidden='true' />
              {item.label}
            </dt>
            <dd className='text-lg font-semibold tracking-tight wrap-anywhere tabular-nums sm:text-2xl'>
              {props.loading ? <Skeleton className='h-7 w-4/5' /> : item.value}
            </dd>
          </div>
        ))}
      </dl>
    </Card>
  )
}
