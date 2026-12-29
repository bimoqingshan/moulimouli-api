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
  ArrowRight,
  AudioLines,
  Film,
  Image,
  MessageSquareText,
  Music2,
  Waypoints,
  type LucideIcon,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button, buttonVariants } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  formatLatency,
  formatUptimePct,
} from '@/features/performance-metrics/lib/format'
import { getCatalogUpdates } from '@/features/pricing/api'
import { SORT_OPTIONS } from '@/features/pricing/constants'
import { useCatalogMetrics } from '@/features/pricing/hooks/use-discovery'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { sortModels } from '@/features/pricing/lib/filters'
import {
  getModelCategory,
  type ModelCategory,
} from '@/features/pricing/lib/model-category'
import { routeFamilies } from '@/features/pricing/lib/route-families'
import type { PricingModel } from '@/features/pricing/types'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { FeaturedModels } from './FeaturedModels'

const categoryIcons: Record<ModelCategory, LucideIcon> = {
  Text: MessageSquareText,
  Image,
  Video: Film,
  Audio: AudioLines,
  Music: Music2,
  Embeddings: Waypoints,
}

export function CatalogOverview() {
  const { i18n, t } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [selected, setSelected] = useState<ModelCategory>('Text')
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const account = `${user?.id ?? 'guest'}:${user?.group ?? ''}`
  const access = getModuleAccessFromStatus(status, 'pricing')
  const enabled = !!status && access.enabled && (!access.requireAuth || !!user)
  const { models, vendors, priceRate, usdExchangeRate, modelOrder } =
    usePricingData(enabled)
  const hasModels = enabled && models.length > 0
  const { metrics, perfByModel } = useCatalogMetrics(account, hasModels)
  const updates = useQuery({
    queryKey: ['catalog-updates', account],
    enabled: hasModels && !!user,
    queryFn: async () => requireServerSuccess(await getCatalogUpdates()).data,
    staleTime: 30000,
    retry: false,
    meta: { errorToast: false },
  })
  const groups = useMemo(() => {
    const byCategory = new Map<ModelCategory, PricingModel[]>()
    const ordered = modelOrder?.recommended?.length
      ? sortModels(models, SORT_OPTIONS.RECOMMENDED, modelOrder)
      : models
    for (const family of routeFamilies(ordered)) {
      // Only the original ID's own groups apply to the price on its card.
      const model = family.members[0]
      const category = getModelCategory(model)
      const items = byCategory.get(category) ?? []
      items.push(model)
      byCategory.set(category, items)
    }
    return (Object.keys(categoryIcons) as ModelCategory[]).flatMap(
      (category) => {
        const items = byCategory.get(category)
        return items ? [{ category, items, Icon: categoryIcons[category] }] : []
      }
    )
  }, [models, modelOrder])
  if (!hasModels || !groups.length) return null

  const active =
    groups.find((group) => group.category === selected) ?? groups[0]
  const summary = metrics.data?.summary
  const requests = metrics.data?.models?.reduce(
    (total, model) => total + (model.request_count ?? 0),
    0
  )
  const modelCount = groups.reduce(
    (count, group) => count + group.items.length,
    0
  )
  const stats = [
    { label: t('Online models'), value: formatNumber(modelCount, locale) },
  ]
  if (vendors.length) {
    stats.push({
      label: t('Providers'),
      value: formatNumber(vendors.length, locale),
    })
  }
  if (requests && Number.isSafeInteger(requests) && requests > 0) {
    stats.push({
      label: t('Requests (24h)'),
      value: formatNumber(requests, locale),
    })
  }
  if (
    summary &&
    Number.isFinite(summary.success_rate) &&
    summary.success_rate >= 0 &&
    summary.success_rate <= 100
  ) {
    stats.push({
      label: t('24h success rate'),
      value: formatUptimePct(summary.success_rate),
    })
  }
  if (
    summary &&
    Number.isFinite(summary.avg_latency_ms) &&
    summary.avg_latency_ms > 0
  ) {
    stats.push({
      label: t('Average latency'),
      value: formatLatency(summary.avg_latency_ms),
    })
  }
  const bonus = Number(status?.signup_bonus)
  const showBonus =
    !user &&
    status?.register_enabled &&
    !status.self_use_mode_enabled &&
    Number.isFinite(bonus) &&
    bonus > 0

  return (
    <section
      id='model-overview'
      aria-labelledby='model-overview-title'
      className='mx-auto w-full max-w-[1280px] scroll-mt-16 px-5 py-16 sm:px-8 lg:py-20'
    >
      <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-2'>
        <h2
          id='model-overview-title'
          className='display-heading text-3xl text-balance sm:text-[2.5rem]'
        >
          {t('Explore models')}
          <span className='gateway-stop' aria-hidden='true' />
        </h2>
        <Link
          to='/pricing'
          className={cn(
            buttonVariants({ variant: 'link' }),
            'group h-10 gap-2 px-0'
          )}
        >
          {t('View all models')}
          <ArrowRight
            aria-hidden='true'
            className='motion-safe:transition-transform motion-safe:group-hover:translate-x-1'
          />
        </Link>
      </div>

      <div className='mt-5 flex flex-wrap items-center justify-between gap-4 sm:mt-7'>
        <dl className='text-muted-foreground grid min-w-0 grid-cols-2 gap-x-8 gap-y-4 text-sm sm:flex sm:flex-wrap sm:gap-x-12'>
          {stats.map(({ label, value }) => (
            <div
              key={label}
              className='flex min-w-0 flex-col-reverse gap-1 wrap-anywhere'
            >
              <dt>{label}</dt>
              <dd className='text-foreground text-xl font-semibold tracking-tight tabular-nums sm:text-2xl'>
                {value}
              </dd>
            </div>
          ))}
        </dl>
        {showBonus && (
          <Button
            variant='outline'
            onClick={() =>
              useAuthModalStore.getState().openAuthModal('sign-up')
            }
          >
            {t('Sign up')} · +{formatQuota(bonus)}
          </Button>
        )}
      </div>

      <Tabs
        id='catalog'
        value={active.category}
        onValueChange={(value) => setSelected(value as ModelCategory)}
        className='mt-6 scroll-mt-24 gap-6'
      >
        <TabsList
          variant='line'
          aria-label={t('Category')}
          className='hover-scrollbar w-full justify-start gap-1 overflow-x-auto px-1 pt-1 pb-1.5 shadow-[inset_0_-1px_var(--border)] group-data-horizontal/tabs:h-auto sm:gap-7'
        >
          {groups.map(({ category, Icon }) => (
            <TabsTrigger
              key={category}
              value={category}
              className='text-muted-foreground after:bg-brand-accent data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-10 flex-none rounded-md px-1 data-active:font-semibold'
            >
              <Icon aria-hidden='true' />
              {t(category)}
            </TabsTrigger>
          ))}
        </TabsList>
        {groups.map(({ category, items }) => (
          <TabsContent key={category} value={category}>
            <FeaturedModels
              models={items}
              category={category}
              priceRate={priceRate}
              usdExchangeRate={usdExchangeRate}
              perfByModel={perfByModel}
              changes={updates.data?.changes}
              account={account}
              canTry={
                category === 'Text' &&
                isSidebarModuleEnabled('chat', 'playground', status)
              }
            />
          </TabsContent>
        ))}
      </Tabs>
    </section>
  )
}
