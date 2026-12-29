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
import { Bell, Megaphone, Pin, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { EmptyState } from '@/components/empty-state'
import { LoadingState } from '@/components/loading-state'
import { RichContent } from '@/components/rich-content'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { CampaignCards } from '@/features/pricing/components/Campaigns'
import type { Campaign } from '@/features/pricing/lib/promotion'
import {
  getAnnouncementKey,
  type AnnouncementItem,
} from '@/hooks/use-notifications'
import { toIntlLocale } from '@/i18n/languages'
import { getAnnouncementColorClass } from '@/lib/colors'
import { formatNumber, formatTimestampRelative } from '@/lib/format'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

export interface NotificationPopoverProps {
  campaigns?: Campaign[]
  open: boolean
  onOpenChange: (open: boolean) => void
  unreadCount: number
  activeTab: 'notice' | 'announcements'
  onTabChange: (tab: 'notice' | 'announcements') => void
  notice: string
  announcements: AnnouncementItem[]
  loading: boolean
  className?: string
}

const messageClass =
  'min-w-0 text-sm leading-6 wrap-anywhere [&_a]:text-brand-accent-ink [&_h1]:text-lg [&_h2]:text-base [&_img]:mx-auto [&_img]:max-h-72 [&_img]:object-contain [&_p]:leading-6 [&_pre]:max-w-full'

export function PinnedNotice(props: { notice: string }) {
  const { t } = useTranslation()
  if (!props.notice) return null

  return (
    <section className='border-brand-accent/30 bg-brand-accent/5 min-w-0 rounded-xl border px-4 pt-2 pb-4'>
      <div className='mb-1.5 flex items-center justify-between gap-2'>
        <h3 className='text-brand-accent-ink flex items-center gap-2 text-sm font-semibold'>
          <Pin className='size-4 shrink-0' aria-hidden />
          {t('Pinned notice')}
        </h3>
        <CopyButton
          value={props.notice}
          aria-label={t('Copy notice')}
          className='text-muted-foreground -mr-2 size-9'
        />
      </div>
      <RichContent breaks content={props.notice} className={messageClass} />
    </section>
  )
}

export function AnnouncementsContent(
  props: Pick<NotificationPopoverProps, 'announcements' | 'loading'> & {
    showLatest?: boolean
  }
) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const labels: Record<string, string> = {
    ongoing: t('In Progress'),
    success: t('Success'),
    warning: t('Warning'),
    error: t('Error'),
  }

  if (props.loading) return <LoadingState className='min-h-32' size='sm' />
  if (props.announcements.length === 0) {
    return (
      <EmptyState
        icon={Megaphone}
        title={t('No system announcements')}
        className='min-h-36 p-4'
      />
    )
  }

  return (
    <div className='bg-card min-w-0 divide-y rounded-xl border px-4'>
      {props.announcements.map((item, index) => {
        const date = item.publishDate ? new Date(item.publishDate) : null
        const published = date && Number.isFinite(date.getTime()) ? date : null
        const label = item.type && labels[item.type]
        const latest = index === 0 && props.showLatest !== false
        const content = [item.content, item.extra].filter(Boolean).join('\n\n')

        return (
          <article
            key={getAnnouncementKey(item)}
            className='min-w-0 space-y-1.5 pt-2 pb-4'
          >
            <div className='flex items-center gap-2'>
              <div className='flex min-w-0 flex-wrap items-center gap-2 text-xs font-medium'>
                <span
                  className={cn(
                    'size-2 rounded-full',
                    getAnnouncementColorClass(item.type)
                  )}
                  aria-hidden
                />
                {latest && (
                  <span className='text-brand-accent-ink'>
                    {t('Latest announcement')}
                  </span>
                )}
                {label && <Badge variant='outline'>{label}</Badge>}
                {!latest && !label && <span>{t('Announcements')}</span>}
              </div>
              {content && (
                <CopyButton
                  value={content}
                  aria-label={t('Copy announcement')}
                  className='text-muted-foreground -mr-2 ml-auto size-9'
                />
              )}
            </div>
            {item.content && (
              <RichContent
                breaks
                content={item.content}
                className={messageClass}
              />
            )}
            {item.extra && (
              <RichContent
                breaks
                content={item.extra}
                className={cn(
                  messageClass,
                  'text-muted-foreground text-[13px]'
                )}
              />
            )}
            {published && (
              <time
                className='text-muted-foreground flex flex-wrap gap-x-2 pt-1 text-xs tabular-nums'
                dateTime={published.toISOString()}
              >
                {formatTimestampRelative(
                  published.getTime(),
                  'milliseconds',
                  locale
                )}
                <span>{formatDateTimeObject(published)}</span>
              </time>
            )}
          </article>
        )
      })}
    </div>
  )
}

export function NotificationBell({
  unreadCount,
  className,
  ...buttonProps
}: React.ComponentProps<typeof Button> & { unreadCount: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const unread = formatNumber(unreadCount, locale)
  return (
    <Button
      variant='ghost'
      size='icon'
      className={cn('relative size-9 rounded-lg', className)}
      aria-label={t('Notifications')}
      aria-description={
        unreadCount > 0
          ? t('Unread notifications: {{total}}', { total: unread })
          : undefined
      }
      {...buttonProps}
    >
      <Bell className='size-[1.15rem]' aria-hidden />
      {unreadCount > 0 && (
        <Badge
          aria-hidden
          className='ring-background absolute -top-0.5 -right-0.5 h-[17px] min-w-[17px] rounded-full bg-[var(--gateway-signal)] px-1 text-[10px] font-semibold text-[#1b100b] tabular-nums ring-2'
        >
          {unreadCount > 99 ? '99+' : unread}
        </Badge>
      )}
    </Button>
  )
}

export function NotificationPopover(props: NotificationPopoverProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const campaigns = props.campaigns ?? []
  const panelClass =
    'flex min-h-0 min-w-0 flex-col gap-3 overflow-y-auto overscroll-contain p-3 focus-visible:ring-ring focus-visible:ring-2 focus-visible:ring-inset sm:p-4'
  return (
    <Popover open={props.open} onOpenChange={props.onOpenChange}>
      <PopoverTrigger
        render={
          <NotificationBell
            unreadCount={props.unreadCount}
            className={props.className}
          />
        }
      />
      <PopoverContent
        align='end'
        sideOffset={8}
        collisionPadding={8}
        className='gateway-public max-h-[min(38rem,var(--available-height,calc(100dvh-6rem)))] w-[min(26rem,calc(100vw-1rem))] gap-0 overflow-hidden rounded-2xl p-0 shadow-xl'
      >
        <PopoverHeader className='shrink-0 flex-row items-center gap-3 px-4 pt-3 pb-1'>
          <PopoverTitle className='text-base font-semibold tracking-tight'>
            {t('System Announcements')}
          </PopoverTitle>
          <Button
            variant='ghost'
            size='icon'
            aria-label={t('Close')}
            className='text-muted-foreground -mr-1 ml-auto size-9'
            onClick={() => props.onOpenChange(false)}
          >
            <X aria-hidden />
          </Button>
        </PopoverHeader>
        <Tabs
          value={props.activeTab}
          onValueChange={(value) => {
            if (value === 'notice' || value === 'announcements') {
              props.onTabChange(value)
            }
          }}
          className='min-h-0 gap-0'
        >
          <TabsList
            variant='line'
            aria-label={t('System Announcements')}
            className='w-full shrink-0 border-b px-4 group-data-horizontal/tabs:h-11'
          >
            <TabsTrigger
              value='notice'
              className='after:bg-brand-accent min-w-0 px-1'
            >
              <Bell className='size-4' aria-hidden />
              {t('Notice')}
            </TabsTrigger>
            <TabsTrigger
              value='announcements'
              className='after:bg-brand-accent min-w-0 px-1'
            >
              <Megaphone className='size-4' aria-hidden />
              {t('Timeline')}
              {props.announcements.length > 0 && (
                <Badge variant='secondary' aria-hidden>
                  {formatNumber(props.announcements.length, locale)}
                </Badge>
              )}
            </TabsTrigger>
          </TabsList>
          <TabsContent value='notice' className={panelClass}>
            <CampaignCards
              items={campaigns}
              onClose={() => props.onOpenChange(false)}
            />
            <PinnedNotice notice={props.notice} />
            {props.loading && <LoadingState className='min-h-32' size='sm' />}
            {!props.loading && !props.notice && !campaigns.length && (
              <EmptyState
                icon={Bell}
                title={t('No announcements at this time')}
                className='min-h-36 p-4'
              />
            )}
          </TabsContent>
          <TabsContent value='announcements' className={panelClass}>
            <AnnouncementsContent
              announcements={props.announcements}
              loading={props.loading}
            />
          </TabsContent>
        </Tabs>
      </PopoverContent>
    </Popover>
  )
}
