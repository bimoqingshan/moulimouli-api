import { Activity, BarChart3, WalletCards } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import profileScene from '@/assets/scenes/profile-cutout.webp'
import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { getUserAvatarFallback, getUserAvatarStyle } from '@/lib/avatar'
import { formatCompactNumber, formatQuota } from '@/lib/format'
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
import { getRoleLabel } from '@/lib/roles'

import { getDisplayName } from '../lib'
import type { UserProfile } from '../types'

// ============================================================================
// Profile Header Component
// ============================================================================

interface ProfileHeaderProps {
  profile: UserProfile | null
  loading: boolean
}

export function ProfileHeader({ profile, loading }: ProfileHeaderProps) {
  const { t } = useTranslation()

  if (loading) {
    return (
      <Card
        data-card-hover='false'
        aria-busy='true'
        className='@container gap-0 rounded-3xl py-0'
      >
        <CardContent className='flex min-h-40 items-center gap-4 p-5 sm:p-7'>
          <Skeleton className='size-14 shrink-0 rounded-2xl sm:size-16' />
          <div className='min-w-0 flex-1 space-y-3'>
            <Skeleton className='h-8 w-44 max-w-full' />
            <Skeleton className='h-4 w-64 max-w-full' />
          </div>
        </CardContent>
        <div className='divide-border/60 grid divide-y border-t @xl:grid-cols-3 @xl:divide-x @xl:divide-y-0'>
          {['balance', 'usage', 'requests'].map((key) => (
            <div
              key={key}
              className='flex items-center justify-between gap-2 px-5 py-4 @xl:grid @xl:p-6'
            >
              <Skeleton className='h-5 w-24' />
              <Skeleton className='h-6 w-24 @xl:h-8' />
              <Skeleton className='hidden h-4 w-28 @xl:block' />
            </div>
          ))}
        </div>
      </Card>
    )
  }

  if (!profile) return null

  const displayName = getDisplayName(profile)
  const avatarName = profile.username || displayName
  const avatarFallback = getUserAvatarFallback(avatarName)
  const avatarFallbackStyle = getUserAvatarStyle(avatarName)
  const roleLabel = getRoleLabel(profile.role)
  const stats: {
    label: string
    value: string
    description: string
    icon: typeof WalletCards
    tone: IconBadgeTone
  }[] = [
    {
      label: t('Current Balance'),
      value: formatQuota(profile.quota),
      description: t('Remaining quota'),
      icon: WalletCards,
      tone: 'success',
    },
    {
      label: t('Total Usage'),
      value: formatQuota(profile.used_quota),
      description: t('Total consumed quota'),
      icon: BarChart3,
      tone: 'info',
    },
    {
      label: t('API Requests'),
      value: formatCompactNumber(profile.request_count),
      description: t('Total requests made'),
      icon: Activity,
      tone: 'warning',
    },
  ]

  return (
    <Card
      data-card-hover='false'
      className='@container gap-0 rounded-3xl py-0 shadow-xs'
    >
      <CardContent className='from-card via-brand-accent-wash/60 relative isolate flex min-h-40 items-center overflow-hidden bg-linear-to-r to-orange-100 py-5 ps-5 pe-4 @min-[17rem]:pe-[35%] @xl:ps-7 @xl:pe-[min(36%,17rem)] dark:to-orange-900/35'>
        <img
          alt=''
          src={profileScene}
          width={448}
          height={448}
          className='pointer-events-none absolute end-[4%] top-1/2 -z-10 hidden h-auto w-[30%] max-w-36 -translate-y-1/2 object-contain drop-shadow-lg motion-safe:transition-transform motion-safe:duration-500 motion-safe:group-focus-within/card:scale-[1.04] motion-safe:group-hover/card:rotate-3 @min-[17rem]:block @xl:end-[min(8%,6rem)] @xl:max-w-40 dark:brightness-90'
        />
        <div className='flex w-full min-w-0 items-start gap-3 @xl:items-center @xl:gap-5'>
          <Avatar className='ring-card size-11 rounded-2xl shadow-sm ring-4 after:rounded-2xl @xl:size-16'>
            <AvatarFallback
              className='rounded-2xl text-lg font-semibold text-white sm:text-xl'
              style={avatarFallbackStyle}
            >
              {avatarFallback}
            </AvatarFallback>
          </Avatar>
          <div className='min-w-0 flex-1 space-y-2'>
            <div className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1'>
              <h1 className='console-page-title me-1 text-xl wrap-anywhere @xl:text-3xl'>
                {displayName}
              </h1>
              <StatusBadge
                label={roleLabel}
                variant='neutral'
                copyable={false}
              />
              <CopyButton
                size='sm'
                variant='outline'
                className='h-auto min-h-8 max-w-full flex-row-reverse rounded-lg px-2 py-1 text-xs whitespace-normal'
                value={String(profile.id)}
                aria-label={`${t('Copy to clipboard')} ${t('User ID')} ${profile.id}`}
              >
                <span className='wrap-anywhere'>
                  {t('User ID')} {profile.id}
                </span>
              </CopyButton>
            </div>
            <div className='text-muted-foreground flex flex-col flex-wrap gap-x-5 gap-y-1 text-xs wrap-anywhere @xl:flex-row @xl:text-sm'>
              <span className='font-mono'>@{profile.username}</span>
              {profile.email && <span>{profile.email}</span>}
            </div>
          </div>
        </div>
      </CardContent>
      <dl className='divide-border/60 grid divide-y border-t @xl:grid-cols-3 @xl:divide-x @xl:divide-y-0'>
        {stats.map((item) => (
          <div
            key={item.label}
            className='flex min-w-0 flex-wrap items-center justify-between gap-2 px-5 py-3 @xl:block @xl:p-6'
          >
            <dt className='text-muted-foreground flex items-center gap-2 text-sm font-medium wrap-anywhere'>
              <IconBadge tone={item.tone} size='stat'>
                <item.icon />
              </IconBadge>
              {item.label}
            </dt>
            <dd className='min-w-0 @xl:mt-2'>
              <div className='console-page-title text-lg wrap-anywhere tabular-nums @xl:text-2xl @3xl:text-3xl'>
                {item.value}
              </div>
              <div className='text-muted-foreground mt-1 hidden text-xs @xl:block'>
                {item.description}
              </div>
            </dd>
          </div>
        ))}
      </dl>
    </Card>
  )
}
