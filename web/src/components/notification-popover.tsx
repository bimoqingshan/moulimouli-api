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

import inboxArtwork from '@/assets/scenes/mailbox.webp'
import broadcastArtwork from '@/assets/scenes/megaphone.webp'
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
    <section className='border-brand-accent/20 from-brand-accent-wash/90 to-brand-accent-wash/25 min-w-0 rounded-2xl border bg-linear-to-br px-4 pt-2 pb-4'>
      <div className='mb-1.5 flex items-center justify-between gap-2'>
        <h3 className='text-brand-accent-ink flex items-center gap-2 text-sm font-semibold'>
          <span className='bg-card inline-flex size-7 items-center justify-center rounded-lg shadow-xs'>
            <Pin className='size-3.5 shrink-0' aria-hidden />
          </span>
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
        illustration={inboxArtwork}
        title={t('No system announcements')}
        className='min-h-36 p-4'
      />
    )
  }

  return (
    <div className='bg-card border-border/80 min-w-0 divide-y rounded-2xl border px-4 sm:px-5'>
      {props.announcements.map((item, index) => {
        const date = item.publishDate ? new Date(item.publishDate) : null
        const published = date && Number.isFinite(date.getTime()) ? date : null
        const label = item.type && labels[item.type]
        const latest = index === 0 && props.showLatest !== false
        const content = [item.content, item.extra].filter(Boolean).join('\n\n')

        return (
          <article
            key={getAnnouncementKey(item)}
            className='before:bg-border relative min-w-0 space-y-1.5 py-4 ps-5 before:absolute before:start-[3px] before:top-8 before:bottom-0 before:w-px last:before:hidden'
          >
            <div className='flex items-center gap-2'>
              <div className='flex min-w-0 flex-wrap items-center gap-2 text-xs font-medium'>
                <span
                  className={cn(
                    'ring-card absolute start-0 top-7 size-2 rounded-full ring-4',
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
                  className='text-muted-foreground ms-auto -me-2 size-8'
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
                  'bg-muted/50 text-muted-foreground rounded-xl px-3 py-2 text-[13px]'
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
      className={cn('group/bell relative size-9 rounded-lg', className)}
      aria-label={t('Notifications')}
      aria-description={
        unreadCount > 0
          ? t('Unread notifications: {{total}}', { total: unread })
          : undefined
      }
      {...buttonProps}
    >
      <Bell
        className='size-[1.15rem] origin-top motion-safe:transition-transform motion-safe:duration-200 motion-safe:group-hover/bell:-rotate-12'
        aria-hidden
      />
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
    'bg-popover flex min-h-0 min-w-0 flex-col gap-3 overflow-y-auto overscroll-contain p-3 motion-safe:animate-in motion-safe:fade-in motion-safe:duration-150 focus-visible:ring-ring focus-visible:ring-2 focus-visible:ring-inset sm:p-4'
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
        className='gateway-public max-h-[min(38rem,var(--available-height,calc(100dvh-6rem)))] w-[min(26rem,calc(100vw-1rem))] gap-0 overflow-hidden rounded-3xl p-0 shadow-[0_18px_54px_-12px_rgb(0_0_0/0.21),0_4px_10px_-4px_rgb(0_0_0/0.07)]'
      >
        <PopoverHeader className='group/heading shrink-0 flex-row items-center gap-3 px-5 py-4'>
          <img
            src={broadcastArtwork}
            alt=''
            width={44}
            height={44}
            className='size-11 select-none motion-safe:transition-transform motion-safe:duration-300 motion-safe:group-hover/heading:-rotate-6'
          />
          <PopoverTitle className='text-lg leading-snug font-semibold tracking-tight wrap-anywhere'>
            {t('System Announcements')}
            <span aria-hidden className='gateway-stop' />
          </PopoverTitle>
          <Button
            variant='ghost'
            size='icon'
            aria-label={t('Close')}
            className='text-muted-foreground bg-muted/60 -mr-1 ml-auto size-8 rounded-full'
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
            aria-label={t('System Announcements')}
            className='bg-muted/70 mx-3 w-auto shrink-0 rounded-2xl border-0 group-data-horizontal/tabs:h-11 sm:mx-4'
          >
            <TabsTrigger
              value='notice'
              className='data-active:text-brand-accent-ink min-w-0 px-1'
            >
              <Bell className='size-4' aria-hidden />
              {t('Notice')}
            </TabsTrigger>
            <TabsTrigger
              value='announcements'
              className='data-active:text-brand-accent-ink min-w-0 px-1'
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
                illustration={inboxArtwork}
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
