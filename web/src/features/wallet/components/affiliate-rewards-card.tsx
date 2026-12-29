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
import { Share2 } from 'lucide-react'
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
      <Card data-card-hover='false' className='py-0'>
        <CardContent className='grid min-w-0 gap-4 p-4 sm:p-5 @min-[50rem]/wallet:grid-cols-2'>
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
    <Card data-card-hover='false' className='py-0'>
      <CardContent className='grid min-w-0 gap-4 p-4 sm:p-5 @min-[50rem]/wallet:grid-cols-2 @min-[50rem]/wallet:items-center'>
        <div className='flex min-w-0 items-start gap-3'>
          <IconBadge
            size='title'
            className='bg-brand-accent/10 text-brand-accent-ink'
          >
            <Share2 />
          </IconBadge>
          <div className='min-w-0'>
            <h3 className='text-base font-semibold'>{t('Referral Program')}</h3>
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

        <div className='bg-muted/40 grid min-w-0 grid-cols-3 divide-x rounded-xl py-3 text-center'>
          {[
            [t('Pending'), formatQuota(user?.aff_quota ?? 0)],
            [t('Total Earned'), formatQuota(user?.aff_history_quota ?? 0)],
            [t('Invites'), String(user?.aff_count ?? 0)],
          ].map(([label, value]) => (
            <div className='min-w-0 px-1.5' key={label}>
              <div className='text-muted-foreground text-xs font-medium wrap-anywhere'>
                {label}
              </div>
              <div className='mt-1 text-sm font-semibold wrap-anywhere tabular-nums sm:text-base'>
                {value}
              </div>
            </div>
          ))}
        </div>

        <div className='col-span-full flex min-w-0 flex-wrap items-center gap-2'>
          <Input
            aria-label={t('Your Referral Link')}
            value={affiliateLink}
            readOnly
            className='h-10 min-w-0 flex-1 basis-44 font-mono text-sm'
          />
          <CopyButton
            value={affiliateLink}
            variant='outline'
            className='bg-background size-10 shrink-0'
            iconClassName='size-4'
            tooltip={t('Copy referral link')}
            aria-label={t('Copy referral link')}
          />
          {hasRewards && (
            <Button
              onClick={onTransfer}
              disabled={!complianceConfirmed}
              className='h-10 shrink-0 px-4 max-sm:w-full'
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
