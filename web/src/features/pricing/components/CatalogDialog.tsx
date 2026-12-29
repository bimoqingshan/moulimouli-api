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
  ChevronDown,
  CircleDollarSign,
  Layers,
  Newspaper,
  BellOff,
  Boxes,
  Sparkles,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import broadcastArtwork from '@/assets/scenes/megaphone.webp'
import modelsArtwork from '@/assets/scenes/model-hub.webp'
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
import {
  formatUptimePct,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import { getAnnouncementKey, getNoticeKey } from '@/hooks/use-notifications'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import type { CatalogUpdates } from '../api'
import { CampaignCards } from './Campaigns'
import { CatalogChangeCard } from './CatalogChangeCard'
import { RouteCounts } from './route-group-list'

const pageSize = 6
const categoryClass =
  'group/category h-auto min-h-9 flex-auto gap-1.5 px-1.5 text-xs data-active:text-brand-accent-ink sm:px-3 sm:text-sm'
const totalClass =
  'h-5 rounded-md border-0 bg-foreground/6 px-1.5 text-muted-foreground tabular-nums group-data-active/category:bg-brand-accent-wash group-data-active/category:text-brand-accent-ink max-sm:sr-only'
const statClass =
  'bg-muted/55 flex min-w-0 flex-col justify-between gap-1 rounded-2xl px-3 py-3 sm:px-4 sm:py-3.5'
const labelClass =
  'text-muted-foreground flex min-w-0 items-center gap-1.5 text-xs font-medium leading-5 wrap-anywhere [&_svg]:size-4 [&_svg]:shrink-0'
const valueClass =
  'text-xl font-semibold leading-tight tracking-tight tabular-nums wrap-anywhere sm:text-2xl'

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
  const priceButton = useRef<HTMLButtonElement>(null)
  const addedButton = useRef<HTMLButtonElement>(null)
  const removedButton = useRef<HTMLButtonElement>(null)
  const tabs = useRef<HTMLDivElement>(null)
  const [limit, setLimit] = useState(pageSize)
  const close = () => props.onClose(false, viewedKeys.current)
  function selectTab(value: string) {
    setTab(value)
    setLimit(pageSize)
    tabs.current?.scrollIntoView?.({ block: 'start' })
  }
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { changes = [], online, routes, group_ratio = {} } = props.updates ?? {}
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
    {
      id: 'prices',
      label: t('Price changes'),
      items: prices,
      ref: priceButton,
    },
    { id: 'added', label: t('Listed'), items: added, ref: addedButton },
    { id: 'removed', label: t('Delisted'), items: removed, ref: removedButton },
  ]
  const items = filters.find((filter) => filter.id === tab)?.items ?? changes
  const rate = perf.data?.summary?.success_rate ?? Number.NaN
  function openCategory(value: string, trigger: HTMLButtonElement | null) {
    selectTab(value)
    trigger?.focus()
  }
  const hasAnnouncements = Boolean(
    notice || announcements.length || campaigns.length
  )
  const announcementCount =
    Number(Boolean(notice)) + announcements.length + campaigns.length
  const fixedPanel = props.catalogEnabled && changes.length >= pageSize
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
          onClick={() => openCategory('timeline', timelineButton.current)}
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
          'grid grid-cols-1 items-start gap-2.5',
          !(preview && hasAnnouncements) && 'md:grid-cols-2'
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
          variant='ghost'
          className='group/more text-muted-foreground hover:text-foreground h-9 self-center rounded-full px-5'
          onClick={() => setLimit((count) => count + pageSize)}
        >
          {t('Load more')}
          <span aria-hidden className='text-xs font-normal tabular-nums'>
            {formatNumber(limit, locale)} / {formatNumber(items.length, locale)}
          </span>
          <ChevronDown
            aria-hidden
            className='motion-safe:transition-transform motion-safe:group-hover/more:translate-y-0.5'
          />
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
        illustration={modelsArtwork}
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
        <>
          <img
            src={broadcastArtwork}
            alt=''
            width={64}
            height={64}
            className='absolute start-4 top-1/2 size-11 -translate-y-1/2 select-none motion-safe:transition-transform motion-safe:duration-300 motion-safe:group-hover/bulletin:-rotate-6 sm:start-6 sm:size-16'
          />
          {t('Platform updates')}
          <span aria-hidden className='gateway-stop' />
        </>
      }
      description={
        props.catalogEnabled
          ? t('Catch up on announcements, new models, and pricing changes.')
          : t('Latest platform updates and notices')
      }
      contentClassName={cn(
        'catalog-dialog gateway-public bg-background max-w-[calc(100%-1rem)] gap-0 overflow-hidden rounded-3xl p-0 sm:p-0 [&_[data-slot=dialog-close]]:size-9 [&_[data-slot=dialog-scroll]]:mx-0',
        props.catalogEnabled
          ? 'sm:max-w-[min(60rem,calc(100%-2rem))]'
          : 'sm:max-w-xl'
      )}
      contentHeight={fixedPanel ? '32rem' : 'auto'}
      headerClassName='group/bulletin relative min-h-17 justify-center gap-1 py-3 ps-18 pe-12 sm:min-h-24 sm:py-5 sm:ps-26 sm:pe-16'
      titleClassName='text-xl font-semibold tracking-tight sm:text-2xl'
      descriptionClassName='text-[13px] leading-relaxed max-sm:sr-only'
      bodyClassName='bg-background px-3 py-0 sm:px-6'
      footerClassName={cn(
        'bg-background m-0 grid items-stretch px-3 py-3 sm:m-0 sm:flex sm:flex-row sm:flex-wrap sm:items-center sm:justify-end sm:px-6 sm:py-3',
        props.catalogEnabled
          ? 'grid-cols-[minmax(0,2fr)_minmax(0,3fr)]'
          : 'grid-cols-[minmax(0,3fr)_minmax(0,2fr)]'
      )}
      footer={
        <>
          {props.catalogEnabled && (
            <Link
              to='/pricing'
              aria-label={t('View Pricing')}
              title={t('View Pricing')}
              className={cn(
                buttonVariants({ variant: 'ghost' }),
                'text-brand-accent-ink hover:bg-brand-accent-wash hover:text-brand-accent-ink h-auto min-h-10 min-w-0 px-2 py-2 whitespace-normal sm:me-auto sm:px-3'
              )}
              onClick={close}
            >
              <span className='wrap-anywhere'>{t('View Pricing')}</span>
              <ArrowUpRight aria-hidden />
            </Link>
          )}
          <Button
            variant='outline'
            className='h-auto min-h-10 min-w-0 shrink gap-1.5 px-2 py-2 wrap-anywhere whitespace-normal sm:px-3'
            onClick={() => props.onClose(true, viewedKeys.current)}
          >
            <BellOff aria-hidden />
            {t('Do not remind me again today')}
          </Button>
          <Button
            variant='brand'
            size='lg'
            className={cn(
              'h-auto min-h-10 min-w-0 px-6 py-2 wrap-anywhere whitespace-normal sm:min-w-24',
              props.catalogEnabled && 'col-span-full'
            )}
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
          <div className='bg-background sticky top-0 z-10 -mx-1 [scrollbar-width:thin] overflow-x-auto px-1 py-1'>
            <TabsList
              aria-label={t('Platform updates')}
              className='bg-muted/70 w-max min-w-full gap-0.5 rounded-2xl border-0 group-data-horizontal/tabs:h-auto'
            >
              <TabsTrigger value='overview' className={categoryClass}>
                <Layers aria-hidden className='max-sm:hidden' />
                {t('Overview')}
              </TabsTrigger>
              <TabsTrigger
                ref={timelineButton}
                value='timeline'
                className={categoryClass}
              >
                <Newspaper aria-hidden className='max-sm:hidden' />
                {t('Announcements')}
                {announcementCount > 0 && (
                  <Badge variant='secondary' className={totalClass} aria-hidden>
                    {formatNumber(announcementCount, locale)}
                  </Badge>
                )}
              </TabsTrigger>
              {filters.map((filter) => (
                <TabsTrigger
                  key={filter.id}
                  ref={filter.ref}
                  value={filter.id}
                  className={categoryClass}
                >
                  {filter.label}
                  {filter.items.length > 0 && (
                    <Badge
                      variant='secondary'
                      className={totalClass}
                      aria-hidden
                    >
                      {formatNumber(filter.items.length, locale)}
                    </Badge>
                  )}
                </TabsTrigger>
              ))}
            </TabsList>
          </div>
          <TabsContent
            value={tab}
            key={tab}
            className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1 py-3 motion-safe:duration-200 sm:py-4'
          >
            {preview && props.updates && (
              <dl className='mb-5 grid grid-cols-2 gap-2 sm:grid-cols-4 sm:gap-3'>
                <div
                  className={cn(
                    statClass,
                    'bg-[#19191d] bg-[repeating-radial-gradient(circle_at_115%_155%,transparent_0_9px,rgba(255,255,255,.055)_9px_10px)] text-white dark:ring-1 dark:ring-white/15'
                  )}
                >
                  <dt className={cn(labelClass, 'text-white/85')}>
                    <Boxes aria-hidden className='text-orange-300' />
                    {t('Online models')}
                  </dt>
                  <dd
                    className={cn(
                      valueClass,
                      'flex flex-wrap items-baseline gap-x-2'
                    )}
                  >
                    {online === undefined ? '—' : formatNumber(online, locale)}
                    {routes !== undefined && (
                      <span className='text-xs font-normal tracking-normal text-white/75'>
                        <RouteCounts routes={routes} />
                      </span>
                    )}
                  </dd>
                </div>
                <div className={statClass}>
                  <dt className={labelClass}>
                    <Activity
                      aria-hidden
                      className={getSuccessRateTextClass(rate)}
                    />
                    {t('24h success rate')}
                  </dt>
                  <dd
                    className={cn(
                      valueClass,
                      'flex flex-wrap items-center gap-2'
                    )}
                  >
                    {formatUptimePct(rate)}
                    {Number.isFinite(rate) && (
                      <svg
                        aria-hidden
                        viewBox='0 0 32 32'
                        className={cn(
                          'ms-auto hidden size-6 -rotate-90 lg:block',
                          getSuccessRateTextClass(rate)
                        )}
                        fill='none'
                        strokeWidth='4'
                      >
                        <circle
                          cx='16'
                          cy='16'
                          r='13'
                          stroke='currentColor'
                          opacity='.13'
                        />
                        <circle
                          cx='16'
                          cy='16'
                          r='13'
                          stroke='currentColor'
                          pathLength='100'
                          strokeDasharray={`${rate} 100`}
                        />
                      </svg>
                    )}
                  </dd>
                </div>
                <div className={statClass}>
                  <dt className={labelClass}>
                    <Sparkles aria-hidden className='text-brand-accent-ink' />
                    {t('Listed / delisted')}
                  </dt>
                  <dd className='-ms-1.5 flex flex-wrap items-center gap-0.5'>
                    <Button
                      variant='ghost'
                      aria-label={t('Listed')}
                      aria-description={formatNumber(added.length, locale)}
                      onClick={() => openCategory('added', addedButton.current)}
                      className={cn(
                        valueClass,
                        'h-auto px-1.5 py-0 text-emerald-700 hover:bg-emerald-500/10 hover:text-emerald-700 dark:text-emerald-400'
                      )}
                    >
                      +{formatNumber(added.length, locale)}
                    </Button>
                    <span aria-hidden className='text-muted-foreground/50'>
                      /
                    </span>
                    <Button
                      variant='ghost'
                      aria-label={t('Delisted')}
                      aria-description={formatNumber(removed.length, locale)}
                      onClick={() =>
                        openCategory('removed', removedButton.current)
                      }
                      className={cn(
                        valueClass,
                        'h-auto px-1.5 py-0 hover:bg-foreground/8'
                      )}
                    >
                      −{formatNumber(removed.length, locale)}
                    </Button>
                  </dd>
                </div>
                <div
                  className={cn(
                    statClass,
                    'group/price relative hover:bg-brand-accent-wash motion-safe:transition-colors'
                  )}
                >
                  <dt className={labelClass}>
                    <CircleDollarSign
                      aria-hidden
                      className='text-brand-accent-ink'
                    />
                    {t('Price changes')}
                  </dt>
                  <dd>
                    <Button
                      variant='ghost'
                      aria-label={t('Price changes')}
                      aria-description={formatNumber(prices.length, locale)}
                      className={cn(
                        valueClass,
                        'h-auto w-full justify-between border-0 p-0 hover:bg-transparent after:absolute after:inset-0 after:rounded-2xl dark:hover:bg-transparent'
                      )}
                      onClick={() =>
                        openCategory('prices', priceButton.current)
                      }
                    >
                      {formatNumber(prices.length, locale)}
                      <ArrowUpRight
                        aria-hidden
                        className='text-muted-foreground group-hover/price:text-brand-accent-ink motion-safe:transition-transform motion-safe:group-hover/price:translate-x-0.5 motion-safe:group-hover/price:-translate-y-0.5'
                      />
                    </Button>
                  </dd>
                </div>
              </dl>
            )}
            <div
              className={cn(
                'grid grid-cols-1 items-start gap-5',
                fixedPanel &&
                  ((tab === 'timeline' && !hasAnnouncements) ||
                    (!preview && !items.length)) &&
                  'min-h-[min(25rem,calc(100dvh-19rem))] content-center',
                preview && hasAnnouncements && 'lg:grid-cols-2'
              )}
            >
              {(tab === 'timeline' ||
                (preview && (hasAnnouncements || loading))) &&
                announcementList}
              {tab !== 'timeline' && (
                <section className='flex min-w-0 flex-col gap-2'>
                  {preview && (
                    <h3 className='mb-1 flex items-center gap-2 text-base font-semibold tracking-tight'>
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
