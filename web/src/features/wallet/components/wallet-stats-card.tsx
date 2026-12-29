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

import walletScene from '@/assets/scenes/wallet-cutout.webp'
import { buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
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
      tone: 'info',
    },
    {
      label: t('API Requests'),
      value: formatNumber(props.user?.request_count ?? 0),
      icon: Activity,
      tone: 'success',
    },
  ] as const
  return (
    <Card
      data-card-hover='false'
      aria-busy={props.loading}
      className='grid min-w-0 gap-0 rounded-3xl p-0 shadow-xs @min-[56rem]/wallet:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]'
    >
      <div className='from-card relative isolate flex min-w-0 flex-col justify-center gap-5 overflow-hidden bg-linear-to-r via-emerald-50 to-emerald-100 py-5 ps-5 pe-[42%] @lg/wallet:min-h-52 @lg/wallet:py-7 @lg/wallet:ps-7 @lg/wallet:pe-[min(42%,17rem)] dark:via-emerald-950/30 dark:to-emerald-900/55'>
        <div className='min-w-0'>
          <h2 className='flex items-center gap-2 text-sm font-medium wrap-anywhere'>
            <WalletCards
              className='text-brand-accent-ink size-4 shrink-0'
              aria-hidden='true'
            />
            {t('Current Balance')}
          </h2>
          {props.loading ? (
            <Skeleton className='mt-2 h-10 w-36 max-w-full' />
          ) : (
            <strong className='console-page-title mt-2 block text-4xl leading-tight wrap-anywhere tabular-nums @lg/wallet:text-[2.75rem]'>
              {formatQuota(props.user?.quota ?? 0)}
            </strong>
          )}
        </div>
        <img
          src={walletScene}
          alt=''
          width={448}
          height={448}
          className='pointer-events-none absolute end-[6%] top-1/2 -z-10 h-auto w-[34%] max-w-36 -translate-y-1/2 object-contain drop-shadow-lg motion-safe:transition-transform motion-safe:duration-500 motion-safe:group-focus-within/card:scale-[1.04] motion-safe:group-hover/card:-rotate-3 @lg/wallet:end-[min(9%,5rem)] @lg/wallet:w-[31%] @lg/wallet:max-w-44 dark:brightness-90'
        />
        <div className='flex max-w-full flex-wrap items-center gap-2'>
          <a
            href='#wallet-add-funds'
            className={cn(
              buttonVariants(),
              'gateway-action h-auto min-h-11 max-w-full gap-1.5 rounded-xl px-4 py-2 text-sm font-semibold whitespace-normal'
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
                'h-auto min-h-11 max-w-full gap-1.5 rounded-xl px-3 py-2 whitespace-normal'
              )}
            >
              {t('Subscription Plans')}
              <ArrowDown
                aria-hidden='true'
                className='motion-safe:transition-transform motion-safe:group-hover/button:translate-y-0.5'
              />
            </a>
          )}
        </div>
      </div>
      <dl className='grid min-w-0 grid-cols-2 items-center divide-x border-t py-5 @min-[56rem]/wallet:border-s @min-[56rem]/wallet:border-t-0'>
        {stats.map((item) => (
          <div
            key={item.label}
            className='min-w-0 space-y-3 px-5 @lg/wallet:px-6'
          >
            <dt className='text-muted-foreground flex items-center gap-2 text-xs font-medium wrap-anywhere @lg/wallet:text-sm'>
              <IconBadge tone={item.tone} size='stat'>
                <item.icon />
              </IconBadge>
              {item.label}
            </dt>
            <dd className='console-page-title text-xl wrap-anywhere tabular-nums @lg/wallet:text-3xl'>
              {props.loading ? <Skeleton className='h-7 w-4/5' /> : item.value}
            </dd>
          </div>
        ))}
      </dl>
    </Card>
  )
}
