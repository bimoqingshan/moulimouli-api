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
import { Link2, Share2 } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { formatQuota } from '@/lib/format'

import type { UserWalletData } from '../types'

interface AffiliateRewardsCardProps {
  benefits?: ReactNode
  user: UserWalletData | null
  affiliateLink: string
  onTransfer: () => void
  complianceConfirmed?: boolean
  loading?: boolean
}

export function AffiliateRewardsCard({
  benefits,
  user,
  affiliateLink,
  onTransfer,
  complianceConfirmed = true,
  loading,
}: AffiliateRewardsCardProps) {
  const { t } = useTranslation()
  if (loading) {
    return (
      <Card data-card-hover='false' className='rounded-3xl py-0'>
        <CardContent className='grid min-w-0 gap-5 p-4 sm:p-6 @min-[50rem]/wallet:grid-cols-2'>
          <div>
            <Skeleton className='h-5 w-32' />
            <Skeleton className='mt-2 h-4 w-48' />
          </div>
          <Skeleton className='h-14 rounded-lg' />
          <Skeleton className='h-10 rounded-lg' />
        </CardContent>
      </Card>
    )
  }

  const hasRewards = (user?.aff_quota ?? 0) > 0

  return (
    <Card data-card-hover='false' className='rounded-3xl py-0'>
      <CardContent className='grid min-w-0 gap-5 p-4 sm:p-6 @min-[50rem]/wallet:grid-cols-2 @min-[50rem]/wallet:items-center'>
        <div className='flex min-w-0 items-start gap-3'>
          <IconBadge
            size='title'
            className='rounded-xl bg-violet-500/10 text-violet-700 dark:text-violet-300'
          >
            <Share2 />
          </IconBadge>
          <div className='min-w-0'>
            <h3 className='console-page-title text-lg sm:text-xl'>
              {t('Referral Program')}
            </h3>
            <p className='text-muted-foreground mt-1 text-sm leading-relaxed'>
              {t(
                'Earn rewards when users join through your referral link. Transfer accumulated rewards to your balance anytime.'
              )}
            </p>
            <div className='text-brand-accent-ink mt-2 text-sm font-medium empty:hidden'>
              {benefits}
            </div>
          </div>
        </div>

        <div className='grid min-w-0 grid-cols-3 divide-x rounded-2xl bg-violet-500/5 py-4 text-center'>
          {[
            [t('Pending'), formatQuota(user?.aff_quota ?? 0)],
            [t('Total Earned'), formatQuota(user?.aff_history_quota ?? 0)],
            [t('Invites'), String(user?.aff_count ?? 0)],
          ].map(([label, value]) => (
            <div className='min-w-0 px-1.5' key={label}>
              <div className='text-muted-foreground text-xs font-medium wrap-anywhere'>
                {label}
              </div>
              <div className='console-page-title mt-1.5 text-lg wrap-anywhere tabular-nums sm:text-xl'>
                {value}
              </div>
            </div>
          ))}
        </div>

        <div className='col-span-full flex min-w-0 flex-wrap items-center gap-3'>
          <div className='bg-muted/25 focus-within:border-brand-accent/60 flex min-w-0 flex-1 basis-56 items-center gap-2 rounded-2xl border p-1.5 ps-3.5 motion-safe:transition-colors'>
            <Link2
              aria-hidden='true'
              className='text-muted-foreground size-4 shrink-0'
            />
            <Input
              aria-label={t('Your Referral Link')}
              value={affiliateLink}
              readOnly
              className='h-10 min-w-0 flex-1 rounded-lg border-transparent bg-transparent px-1 font-mono text-sm shadow-none'
            />
            <CopyButton
              value={affiliateLink}
              variant='outline'
              className='bg-card size-10 shrink-0 rounded-xl shadow-xs'
              iconClassName='size-4'
              tooltip={t('Copy referral link')}
              aria-label={t('Copy referral link')}
            />
          </div>
          {hasRewards && (
            <Button
              onClick={onTransfer}
              disabled={!complianceConfirmed}
              className='h-auto min-h-11 shrink-0 rounded-xl px-4 py-2 whitespace-normal max-sm:w-full'
              size='sm'
            >
              {t('Transfer to Balance')}
            </Button>
          )}
        </div>
        {!complianceConfirmed ? (
          <p className='text-muted-foreground col-span-full text-xs'>
            {t(
              'Referral reward transfer is disabled until the administrator confirms compliance terms.'
            )}
          </p>
        ) : null}
      </CardContent>
    </Card>
  )
}
