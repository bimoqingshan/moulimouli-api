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
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  Bell,
  BellOff,
  Boxes,
  Sparkles,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import {
  AnnouncementsContent,
  PinnedNotice,
  type NotificationPopoverProps,
} from '@/components/notification-popover'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getPerfMetricsSummary } from '@/features/performance-metrics/api'
import { formatUptimePct } from '@/features/performance-metrics/lib/format'
import { getAnnouncementKey, getNoticeKey } from '@/hooks/use-notifications'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import type { CatalogUpdates } from '../api'
import { CampaignCards } from './Campaigns'
import { CatalogChangeCard } from './CatalogChangeCard'

export default function CatalogDialog(props: {
  account: string
  updates?: CatalogUpdates
  catalogEnabled: boolean
  notifications: NotificationPopoverProps
  loadingUpdates: boolean
  onRetry?: () => void
  onClose: (mute: boolean, viewedKeys: ReadonlySet<string>) => void
}) {
  const { t, i18n } = useTranslation()
  const [tab, setTab] = useState('overview')
  const viewedKeys = useRef(new Set<string>())
  const timelineButton = useRef<HTMLButtonElement>(null)
  const tabs = useRef<HTMLDivElement>(null)
  const [limit, setLimit] = useState(6)
  const close = () => props.onClose(false, viewedKeys.current)
  function selectTab(value: string) {
    setTab(value)
    setLimit(6)
    tabs.current?.scrollIntoView?.({ block: 'start' })
  }
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { changes = [], online, group_ratio = {} } = props.updates ?? {}
  const { notice, announcements, loading } = props.notifications
  const campaigns = props.notifications.campaigns ?? []
  const perf = useQuery({
    queryKey: ['catalog-perf-summary', 24, props.account],
    queryFn: async () =>
      requireServerSuccess(await getPerfMetricsSummary(24)).data,
    enabled: props.catalogEnabled,
    staleTime: 60000,
    retry: false,
  })
  const added = changes.filter((c) => !c.before)
  const removed = changes.filter((c) => !c.after)
  const prices = changes.filter((c) => c.price_changed)
  const filters = [
    { id: 'prices', label: t('Price changes'), items: prices },
    { id: 'added', label: t('Listed'), items: added },
    { id: 'removed', label: t('Delisted'), items: removed },
  ]
  const items = filters.find((filter) => filter.id === tab)?.items ?? changes
  const stats = [
    {
      label: t('Online models'),
      value: online === undefined ? '—' : formatNumber(online, locale),
      icon: Boxes,
    },
    {
      label: t('24h success rate'),
      value: formatUptimePct(perf.data?.summary?.success_rate ?? Number.NaN),
      icon: Activity,
    },
    {
      label: t('Listed / delisted'),
      value: `+${formatNumber(added.length, locale)} / −${formatNumber(removed.length, locale)}`,
      icon: Sparkles,
    },
    {
      label: t('Price changes'),
      value: formatNumber(prices.length, locale),
      icon: ArrowUpRight,
    },
  ]
  const hasAnnouncements = Boolean(
    notice || announcements.length || campaigns.length
  )
  const announcementCount =
    Number(Boolean(notice)) + announcements.length + campaigns.length
  const preview = props.catalogEnabled && tab === 'overview'
  useEffect(() => {
    if (loading || (props.catalogEnabled && !preview && tab !== 'timeline')) {
      return
    }
    if (notice) viewedKeys.current.add(getNoticeKey(notice))
    for (const item of preview ? announcements.slice(0, 1) : announcements) {
      viewedKeys.current.add(getAnnouncementKey(item))
    }
  }, [announcements, loading, notice, preview, props.catalogEnabled, tab])
  const announcementList = (
    <section
      aria-label={t('Announcements')}
      className='flex min-w-0 flex-col gap-3'
    >
      <PinnedNotice notice={notice} />
      <CampaignCards items={campaigns} onClose={close} />
      {(announcements.length > 0 || !hasAnnouncements) && (
        <AnnouncementsContent
          announcements={preview ? announcements.slice(0, 1) : announcements}
          loading={loading}
        />
      )}
      {preview && announcements.length > 1 && (
        <Button
          variant='outline'
          className='h-10 w-full'
          onClick={() => {
            selectTab('timeline')
            timelineButton.current?.focus()
          }}
        >
          {t('View all announcements')} <ArrowRight aria-hidden />
        </Button>
      )}
    </section>
  )

  let modelChanges = (
    <>
      <div
        className={cn(
          'grid grid-cols-1 gap-3 sm:grid-cols-2',
          preview && hasAnnouncements ? 'lg:grid-cols-1' : 'lg:grid-cols-3'
        )}
      >
        {items.slice(0, limit).map((change) => (
          <CatalogChangeCard
            key={change.id}
            change={change}
            ratios={group_ratio}
            onClose={close}
          />
        ))}
      </div>
      {items.length > limit && (
        <Button
          variant='outline'
          className='h-10'
          onClick={() => setLimit((count) => count + 6)}
        >
          {t('Load more')}
        </Button>
      )}
    </>
  )
  if (props.loadingUpdates) {
    modelChanges = <LoadingState size='sm' className='min-h-36' />
  } else if (props.onRetry && !props.updates) {
    modelChanges = (
      <ErrorState
        title={t('Failed to load model updates')}
        onRetry={props.onRetry}
        className='min-h-36 p-4'
      />
    )
  } else if (!items.length) {
    modelChanges = (
      <EmptyState
        icon={Boxes}
        className='min-h-36 p-4'
        title={t('No model updates yet')}
      />
    )
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
      title={
        <span className='flex items-center gap-3'>
          <span className='bg-brand-accent/10 text-brand-accent-ink flex size-9 shrink-0 items-center justify-center rounded-xl'>
            <Bell aria-hidden className='size-5' />
          </span>
          {t('Platform updates')}
        </span>
      }
      description={
        props.catalogEnabled
          ? t('Catch up on announcements, new models, and pricing changes.')
          : t('Latest platform updates and notices')
      }
      contentClassName={cn(
        'gateway-public gap-0 overflow-hidden rounded-2xl p-0 sm:p-0 [&_[data-slot=dialog-close]]:size-9',
        props.catalogEnabled
          ? 'sm:max-w-[min(62rem,calc(100%-2rem))]'
          : 'sm:max-w-xl'
      )}
      headerClassName='bg-card gap-0 border-b py-3 ps-4 pe-12 sm:py-4 sm:ps-6'
      titleClassName='text-lg font-semibold tracking-tight sm:text-xl'
      descriptionClassName='ps-12 text-xs max-sm:sr-only'
      bodyClassName='bg-background px-4 py-0 sm:px-7'
      footerClassName='bg-card m-0 flex-row flex-wrap items-center justify-end px-3 py-3 sm:m-0 sm:px-6 sm:py-3'
      footer={
        <>
          {props.catalogEnabled && (
            <Link
              to='/pricing'
              aria-label={t('View Pricing')}
              title={t('View Pricing')}
              className={cn(
                buttonVariants({ variant: 'ghost' }),
                'me-auto h-10 max-sm:size-10'
              )}
              onClick={close}
            >
              <span className='max-sm:sr-only'>{t('View Pricing')}</span>
              <ArrowUpRight aria-hidden />
            </Link>
          )}
          <Button
            variant='outline'
            className='h-auto min-h-10 min-w-0 shrink gap-2 py-2 whitespace-normal'
            onClick={() => props.onClose(true, viewedKeys.current)}
          >
            <BellOff aria-hidden />
            {t('Do not remind me again today')}
          </Button>
          <Button
            className='gateway-action h-10 px-4 font-semibold'
            onClick={close}
          >
            {t('Got it')}
          </Button>
        </>
      }
    >
      {!props.catalogEnabled ? (
        <div className='py-4'>{announcementList}</div>
      ) : (
        <Tabs
          ref={tabs}
          value={tab}
          onValueChange={selectTab}
          className='gap-0'
        >
          <div className='bg-background sticky top-0 z-10 -mx-1 overflow-x-auto border-b px-1 pt-2'>
            <TabsList
              variant='line'
              aria-label={t('Platform updates')}
              className='w-max gap-2 group-data-horizontal/tabs:h-11'
            >
              <TabsTrigger
                value='overview'
                className='after:bg-brand-accent px-2'
              >
                {t('Overview')}
              </TabsTrigger>
              <TabsTrigger
                ref={timelineButton}
                value='timeline'
                className='after:bg-brand-accent px-2'
              >
                {t('Announcements')}
                {announcementCount > 0 && (
                  <Badge variant='secondary' aria-hidden>
                    {formatNumber(announcementCount, locale)}
                  </Badge>
                )}
              </TabsTrigger>
              {filters.map((filter) => (
                <TabsTrigger
                  key={filter.id}
                  value={filter.id}
                  className='after:bg-brand-accent px-2'
                >
                  {filter.label}
                  {filter.items.length > 0 && (
                    <Badge variant='secondary' aria-hidden>
                      {formatNumber(filter.items.length, locale)}
                    </Badge>
                  )}
                </TabsTrigger>
              ))}
            </TabsList>
          </div>
          <TabsContent value={tab} key={tab} className='py-4 sm:py-5'>
            {preview && props.updates && (
              <dl className='bg-card mb-5 grid grid-cols-2 gap-px overflow-hidden rounded-xl border sm:grid-cols-4'>
                {stats.map((stat) => (
                  <div key={stat.label} className='min-w-0 p-3 sm:px-4'>
                    <dt className='text-muted-foreground flex items-center gap-1.5 text-xs'>
                      <stat.icon
                        aria-hidden
                        className='text-brand-accent-ink size-3.5 shrink-0'
                      />
                      {stat.label}
                    </dt>
                    <dd className='mt-1 font-mono text-lg font-semibold wrap-anywhere tabular-nums sm:text-xl'>
                      {stat.value}
                    </dd>
                  </div>
                ))}
              </dl>
            )}
            <div
              className={cn(
                'grid grid-cols-1 gap-5',
                preview && hasAnnouncements && 'lg:grid-cols-2'
              )}
            >
              {(tab === 'timeline' ||
                (preview && (hasAnnouncements || loading))) &&
                announcementList}
              {tab !== 'timeline' && (
                <section className='flex min-w-0 flex-col gap-3'>
                  {preview && (
                    <h3 className='flex items-center gap-2 text-sm font-semibold'>
                      <Sparkles
                        aria-hidden
                        className='text-brand-accent-ink size-4'
                      />
                      {t('Recent model changes')}
                    </h3>
                  )}
                  {modelChanges}
                </section>
              )}
            </div>
          </TabsContent>
        </Tabs>
      )}
    </Dialog>
  )
}
