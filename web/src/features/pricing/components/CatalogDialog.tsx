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
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
  Bell,
  BellOff,
  Boxes,
  Megaphone,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import {
  AnnouncementsContent,
  type NotificationPopoverProps,
} from '@/components/notification-popover'
import { RichContent } from '@/components/rich-content'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getPerfMetricsSummary } from '@/features/performance-metrics/api'
import { formatUptimePct } from '@/features/performance-metrics/lib/format'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

import type { CatalogChange, CatalogUpdates } from '../api'
import { getDisplayGroupRatio } from '../lib/model-helpers'
import { CachedPriceCell } from './cached-price-cell'
import { CampaignCards } from './Campaigns'
import { ModelPriceCell } from './model-price-cell'

function ChangeCard(props: {
  change: CatalogChange
  ratios: CatalogUpdates['group_ratio']
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const { before, after, published_at } = props.change
  const name = after?.model_name ?? before?.model_name
  const date = new Date(published_at * 1000)
  let label = (
    <Badge variant='secondary' className='bg-primary/10 text-primary'>
      <Sparkles />
      {t('Listed')}
    </Badge>
  )
  if (!after) label = <Badge variant='destructive'>{t('Delisted')}</Badge>
  else if (before) {
    label = <Badge variant='secondary'>{t('Price change')}</Badge>
  }
  let delta = null
  let reduced = false
  if (
    before &&
    after &&
    before.model_name === after.model_name &&
    !before.price_unset &&
    !after.price_unset &&
    before.quota_type === 1 &&
    after.quota_type === 1 &&
    !before.billing_expr &&
    !after.billing_expr &&
    !before.billing_plugin_variants?.length &&
    !after.billing_plugin_variants?.length &&
    before.model_price &&
    after.model_price != null &&
    after.model_price >= 0
  ) {
    const oldPrice =
      before.model_price *
      getDisplayGroupRatio({ ...before, group_ratio: props.ratios })
    const newPrice =
      after.model_price *
      getDisplayGroupRatio({ ...after, group_ratio: props.ratios })
    if (
      Number.isFinite(oldPrice) &&
      Number.isFinite(newPrice) &&
      oldPrice > 0 &&
      newPrice >= 0 &&
      oldPrice !== newPrice
    ) {
      const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
      const increase = newPrice > oldPrice
      reduced = newPrice < oldPrice
      if (reduced) {
        label = (
          <Badge className='bg-emerald-700 text-white'>{t('Price drop')}</Badge>
        )
      }
      delta = (
        <Badge
          variant={increase ? 'destructive' : 'secondary'}
          className={
            increase
              ? ''
              : 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
          }
        >
          {increase ? <ArrowUpRight /> : <ArrowDownRight />}
          {increase ? '+' : '−'}
          {formatNumber(Math.abs(newPrice / oldPrice - 1) * 100, locale)}%
        </Badge>
      )
    }
  }
  const cacheChanged =
    before &&
    after &&
    (before.cache_ratio !== after.cache_ratio ||
      before.create_cache_ratio !== after.create_cache_ratio)
  return (
    <article
      aria-label={name}
      className={cn(
        'bg-card flex min-w-0 flex-col gap-3 rounded-xl border p-4',
        reduced &&
          'border-emerald-500/40 bg-linear-to-br from-emerald-500/10 to-transparent'
      )}
    >
      <div className='flex flex-wrap items-center gap-2'>
        {label}
        {delta}
        <time
          className='text-muted-foreground ms-auto font-mono text-xs'
          dateTime={date.toISOString()}
        >
          {formatDateTimeObject(date).slice(5, 16)}
        </time>
      </div>
      <h3 className='text-sm font-semibold [overflow-wrap:anywhere]'>{name}</h3>
      {before && after && (
        <div className='text-muted-foreground flex min-w-0 items-center gap-2'>
          <del className='min-w-0 flex-1'>
            <ModelPriceCell
              model={{ ...before, group_ratio: props.ratios }}
              showExpression={false}
            />
            {cacheChanged && (
              <CachedPriceCell
                model={{ ...before, group_ratio: props.ratios }}
                options={{}}
              />
            )}
          </del>
          <ArrowRight aria-hidden='true' className='size-4 shrink-0' />
        </div>
      )}
      {after && (
        <div className='text-primary mt-auto'>
          <ModelPriceCell
            model={{ ...after, group_ratio: props.ratios }}
            showExpression={false}
          />
          {cacheChanged && (
            <CachedPriceCell
              model={{ ...after, group_ratio: props.ratios }}
              options={{}}
            />
          )}
        </div>
      )}
      {after && (
        <Button
          size='sm'
          variant={reduced ? 'default' : 'outline'}
          className='w-full'
          aria-label={t('View pricing for {{model}}', {
            model: after.model_name,
          })}
          onClick={props.onClose}
          render={<Link to='/pricing' search={{ search: after.model_name }} />}
        >
          {t('View Pricing')} <ArrowRight aria-hidden='true' />
        </Button>
      )}
    </article>
  )
}

export default function CatalogDialog(props: {
  account: string
  updates?: CatalogUpdates
  catalogEnabled: boolean
  notifications: NotificationPopoverProps
  onClose: () => void
  onMuteToday: () => void
}) {
  const { t, i18n } = useTranslation()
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
  const sections = [{ id: 'overview', items: changes }, ...filters]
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
  const pinnedNotice = notice && (
    <section className='border-primary/25 from-primary/10 to-card flex min-w-0 flex-col gap-3 rounded-xl border bg-linear-to-br p-4 sm:p-5'>
      <div className='flex items-center justify-between gap-3'>
        <h3 className='flex items-center gap-2 font-semibold'>
          <Megaphone
            aria-hidden='true'
            className='text-primary size-4 shrink-0'
          />
          {t('Pinned notice')}
        </h3>
        <CopyButton
          value={notice}
          aria-label={t('Copy notice')}
          className='size-7'
        />
      </div>
      <RichContent breaks content={notice} className='text-sm wrap-anywhere' />
    </section>
  )
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={
        <span className='flex items-center gap-3'>
          <span className='bg-primary/15 text-primary flex size-10 shrink-0 items-center justify-center rounded-xl sm:size-12'>
            <Bell aria-hidden='true' className='size-5 sm:size-6' />
          </span>
          {t('Platform updates')}
        </span>
      }
      description={
        props.catalogEnabled
          ? t('Catch up on announcements, new models, and pricing changes.')
          : t('Latest platform updates and notices')
      }
      contentClassName='max-h-[calc(100dvh-2rem)] gap-0 overflow-hidden p-0 sm:max-w-[min(70rem,calc(100%-2rem))] sm:p-0'
      headerClassName='from-primary/15 via-primary/5 to-card gap-1.5 border-b bg-linear-to-r px-4 py-4 pe-10 sm:px-7 sm:py-5 sm:pe-12'
      titleClassName='text-xl font-semibold tracking-tight sm:text-2xl'
      descriptionClassName='ps-13 sm:ps-15'
      bodyClassName='px-5 py-4 sm:px-8 sm:py-5'
      footerClassName='bg-card m-0 flex-row flex-wrap justify-end px-4 py-3 sm:m-0 sm:px-7 sm:py-3'
      footer={
        <>
          {props.catalogEnabled && (
            <Button
              variant='ghost'
              className='me-auto'
              onClick={props.onClose}
              render={<Link to='/pricing' />}
            >
              {t('View Pricing')} <ArrowUpRight aria-hidden='true' />
            </Button>
          )}
          <Button variant='outline' onClick={props.onMuteToday}>
            <BellOff aria-hidden='true' />
            {t('Do not remind me again today')}
          </Button>
          <Button onClick={props.onClose}>{t('Got it')}</Button>
        </>
      }
    >
      {props.updates && props.catalogEnabled && (
        <dl className='mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4'>
          {stats.map((stat) => (
            <div key={stat.label} className='bg-muted/40 rounded-md border p-3'>
              <dt className='text-muted-foreground flex items-center gap-1.5 text-xs'>
                <stat.icon
                  aria-hidden='true'
                  className='text-primary size-3.5 shrink-0'
                />
                {stat.label}
              </dt>
              <dd className='mt-2 font-mono text-xl font-semibold tabular-nums'>
                {stat.value}
              </dd>
            </div>
          ))}
        </dl>
      )}
      <Tabs defaultValue='overview' className='gap-4'>
        <div className='overflow-x-auto p-1'>
          <TabsList
            aria-label={t('Platform updates')}
            className='w-max min-w-full gap-1 group-data-horizontal/tabs:h-10 sm:min-w-0'
          >
            <TabsTrigger value='overview' className='px-3'>
              {t('Overview')}
            </TabsTrigger>
            <TabsTrigger value='timeline' className='px-3'>
              {t('Announcements')}
              {announcementCount > 0 && (
                <Badge variant='secondary' aria-hidden='true'>
                  {formatNumber(announcementCount, locale)}
                </Badge>
              )}
            </TabsTrigger>
            {props.catalogEnabled &&
              filters.map((s) => (
                <TabsTrigger key={s.id} value={s.id} className='px-3'>
                  {s.label}
                  {s.items.length > 0 && (
                    <Badge variant='secondary' aria-hidden='true'>
                      {formatNumber(s.items.length, locale)}
                    </Badge>
                  )}
                </TabsTrigger>
              ))}
          </TabsList>
        </div>
        {sections.map((s) => (
          <TabsContent key={s.id} value={s.id}>
            <div
              className={cn(
                'grid gap-5',
                s.id === 'overview' &&
                  hasAnnouncements &&
                  props.catalogEnabled &&
                  'lg:grid-cols-2'
              )}
            >
              {s.id === 'overview' &&
                (hasAnnouncements || !props.catalogEnabled) && (
                  <section className='flex min-w-0 flex-col gap-3'>
                    {pinnedNotice}
                    <CampaignCards items={campaigns} onClose={props.onClose} />
                    {(announcements.length > 0 || !hasAnnouncements) && (
                      <AnnouncementsContent
                        inline
                        announcements={
                          props.catalogEnabled
                            ? announcements.slice(0, 1)
                            : announcements
                        }
                        loading={loading}
                        t={t}
                      />
                    )}
                  </section>
                )}
              {props.catalogEnabled && (
                <section className='flex min-w-0 flex-col gap-3'>
                  {s.id === 'overview' && (
                    <h3 className='flex items-center gap-2 text-base font-semibold'>
                      <Sparkles
                        aria-hidden='true'
                        className='text-primary size-4'
                      />
                      {t('Recent model changes')}
                    </h3>
                  )}
                  {s.items.length === 0 ? (
                    <p className='text-muted-foreground py-8 text-center'>
                      {t('No model updates yet')}
                    </p>
                  ) : (
                    <div
                      className={cn(
                        'grid gap-3',
                        (s.id !== 'overview' || !hasAnnouncements) &&
                          'sm:grid-cols-2 lg:grid-cols-3'
                      )}
                    >
                      {s.items.map((change) => (
                        <ChangeCard
                          key={change.id}
                          change={change}
                          ratios={group_ratio}
                          onClose={props.onClose}
                        />
                      ))}
                    </div>
                  )}
                </section>
              )}
            </div>
          </TabsContent>
        ))}
        <TabsContent value='timeline' className='flex flex-col gap-3'>
          {pinnedNotice}
          <CampaignCards items={campaigns} onClose={props.onClose} />
          {(!hasAnnouncements || announcements.length > 0) && (
            <AnnouncementsContent
              inline
              announcements={announcements}
              loading={loading}
              t={t}
            />
          )}
        </TabsContent>
      </Tabs>
    </Dialog>
  )
}
