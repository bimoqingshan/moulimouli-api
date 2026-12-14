import { Link } from '@tanstack/react-router'
import { Star, ChevronDown, ArrowUpRight, TrendingDown } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import { GroupRatioBadge } from '@/features/keys/components/auto-group-visuals'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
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
import { memberGroupLabel } from '@/lib/member-group'
import { isSidebarModuleEnabled } from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

import { FILTER_ALL } from '../constants'
import {
  modelFamily,
  modelResolutions,
  getModelCategory,
} from '../lib/model-category'
import type { PricingModel } from '../types'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { ModelPriceCell, type ModelPriceCellOptions } from './model-price-cell'

function routeSavings(model: PricingModel, groups: string[]) {
  if (
    groups.length < 2 ||
    model.price_unset ||
    model.billing_expr ||
    model.billing_plugin_variants?.length ||
    model.billing_usage_schema ||
    model.billing_mode === 'tiered_expr'
  ) {
    return null
  }
  const price = model.quota_type === 1 ? model.model_price : model.model_ratio
  if (price == null || !Number.isFinite(price) || price <= 0) return null
  const ratios = model.group_ratio
  const low = ratios?.[groups[0]]
  const lastGroup = groups.at(-1)
  const high = lastGroup === undefined ? undefined : ratios?.[lastGroup]
  if (
    low == null ||
    high == null ||
    !Number.isFinite(low) ||
    !Number.isFinite(high) ||
    low < 0 ||
    high <= low
  ) {
    return null
  }
  const percent = (1 - low / high) * 100
  return percent >= 0.01 ? percent : null
}

export function ModelRoutes(props: {
  favorites?: string[]
  onFavorite?: (model: string) => void
  models: PricingModel[]
  options: ModelPriceCellOptions
  onDetails: (name: string) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [expanded, setExpanded] = useState(() => new Set<string>())

  const rows = props.models.map((model) => {
    const groups = model.enable_groups
      .filter(
        (group) =>
          group !== 'auto' &&
          (props.options.selectedGroup === FILTER_ALL ||
            !props.options.selectedGroup ||
            group === props.options.selectedGroup)
      )
      .sort(
        (a, b) =>
          (model.group_ratio?.[a] ?? Infinity) -
          (model.group_ratio?.[b] ?? Infinity)
      )
    return { model, groups, savings: routeSavings(model, groups) }
  })
  const families = new Map<string, typeof rows>()
  for (const row of rows) {
    const family = modelFamily(row.model.model_name)
    const members = families.get(family)
    if (members) members.push(row)
    else families.set(family, [row])
  }
  const keys = [...families.keys()]
  const all = keys.every((name) => expanded.has(name))
  return (
    <div className='space-y-3'>
      <div className='flex items-center justify-between gap-2 text-sm'>
        <span className='text-muted-foreground'>
          {formatNumber(keys.length)} {t('Model families')} ·{' '}
          {formatNumber(rows.length)} {t('models')} · {t('Routes')} ·{' '}
          {formatNumber(rows.reduce((sum, row) => sum + row.groups.length, 0))}
        </span>
        <Button
          variant='ghost'
          size='sm'
          onClick={() => setExpanded(new Set(all ? [] : keys))}
        >
          {all ? t('Collapse all') : t('Expand all')}
        </Button>
      </div>
      {[...families].map(([name, family]) => {
        const { model, groups, savings } =
          family.find((row) => !row.model.price_unset && row.groups.length) ??
          family[0]
        const routeCount = family.reduce(
          (sum, row) => sum + row.groups.length,
          0
        )
        const resolutions = [
          ...new Set(
            family.flatMap((row) => modelResolutions(row.model.model_name))
          ),
        ]
        const open = expanded.has(name)
        const icon = model.icon || model.vendor_icon
        return (
          <article
            key={name}
            className={cn(
              'bg-card hover:border-primary/50 overflow-hidden rounded-xl border transition-colors',
              savings !== null &&
                'from-primary/5 bg-linear-to-r to-transparent',
              open && 'border-ring/60'
            )}
          >
            <Button
              variant='ghost'
              aria-expanded={open}
              className='h-auto w-full flex-wrap justify-start gap-3 rounded-none p-4 text-left whitespace-normal sm:p-5 md:flex-nowrap'
              onClick={() => {
                const next = new Set(expanded)
                if (open) next.delete(name)
                else next.add(name)
                setExpanded(next)
              }}
            >
              <span className='bg-muted grid size-10 shrink-0 place-items-center rounded-lg border'>
                {(icon && getLobeIcon(icon, 25)) || name.slice(0, 1)}
              </span>
              <span className='min-w-0 flex-1'>
                <span className='flex flex-wrap items-center gap-2 text-base font-semibold wrap-anywhere'>
                  {name}
                  {savings !== null && (
                    <span className='inline-flex items-center gap-1 rounded-md bg-emerald-500/10 px-2 py-1 text-xs font-semibold text-emerald-800 dark:text-emerald-300'>
                      <TrendingDown aria-hidden='true' />
                      {t('Up to {{percent}}% below the highest route price', {
                        percent: formatNumber(savings, locale),
                      })}
                    </span>
                  )}
                  <span className='text-muted-foreground text-xs font-normal'>
                    {model.vendor_name}
                  </span>
                </span>
                <span className='text-muted-foreground mt-1 block truncate text-xs font-normal'>
                  {[
                    t(getModelCategory(model)),
                    `${formatNumber(family.length)} ${t('models')}`,
                    resolutions.join(' / '),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </span>
              <span className='order-last w-full min-w-0 text-left md:order-none md:w-64'>
                {groups.length &&
                model.group_ratio?.[groups[0]] !== undefined ? (
                  <>
                    <span className='text-muted-foreground block truncate text-xs'>
                      {model.model_name} · {memberGroupLabel(groups[0], t)}
                    </span>
                    <ModelPriceCell
                      model={model}
                      options={{ ...props.options, selectedGroup: groups[0] }}
                      showExpression={false}
                    />
                  </>
                ) : (
                  t('No available routes')
                )}
              </span>
              <ModelBillingModeBadge
                model={model}
                className='hidden sm:inline-flex'
              />
              <span className='bg-muted rounded-md px-2 py-1 text-xs'>
                {t('Routes')} · {formatNumber(routeCount)}
              </span>
              <ChevronDown className={cn('shrink-0', open && 'rotate-180')} />
            </Button>
            {open && (
              <div className='divide-y border-t'>
                <div className='bg-muted/40 text-muted-foreground hidden grid-cols-[1fr_1fr_auto] gap-4 px-5 py-2 text-xs md:grid'>
                  <span>
                    {t('Group')} · {t('Model ID')}
                  </span>
                  <span>{t('Price')}</span>
                  <span>{t('Actions')}</span>
                </div>
                {family.map(({ model, groups, savings }) => {
                  const name = model.model_name
                  if (!groups.length) {
                    return (
                      <p className='p-4 text-sm' key={name}>
                        {name} · {t('No available routes')}
                      </p>
                    )
                  }
                  return groups.map((group) => (
                    <div
                      key={JSON.stringify([name, group])}
                      className='grid items-center gap-3 p-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] md:px-5'
                    >
                      <div className='min-w-0'>
                        <div className='flex flex-wrap items-center gap-2 text-sm font-medium wrap-anywhere'>
                          {memberGroupLabel(group, t)}
                          <GroupRatioBadge ratio={model.group_ratio?.[group]} />
                          {savings !== null &&
                            model.group_ratio?.[group] ===
                              model.group_ratio?.[groups[0]] && (
                              <span className='text-xs font-semibold text-emerald-800 dark:text-emerald-300'>
                                {t('Lowest route price')}
                              </span>
                            )}
                        </div>
                        <div className='text-muted-foreground flex items-center gap-1 font-mono text-xs'>
                          <span className='truncate'>{name}</span>
                          <CopyButton value={name} />
                        </div>
                      </div>
                      <div className='min-w-0 text-sm'>
                        {model.group_ratio?.[group] !== undefined ? (
                          <ModelPriceCell
                            model={model}
                            options={{ ...props.options, selectedGroup: group }}
                          />
                        ) : (
                          t('No data')
                        )}
                      </div>
                      <div className='flex flex-wrap gap-2'>
                        {props.onFavorite && (
                          <Button
                            size='sm'
                            variant='outline'
                            aria-label={`${t('Favorites')} · ${name}`}
                            aria-pressed={
                              props.favorites?.includes(name) ?? false
                            }
                            onClick={() => props.onFavorite?.(name)}
                          >
                            <Star
                              className={
                                props.favorites?.includes(name)
                                  ? 'fill-amber-400 text-amber-600'
                                  : ''
                              }
                            />
                          </Button>
                        )}
                        {getModelCategory(model) === 'Text' &&
                          isSidebarModuleEnabled('chat', 'playground') && (
                            <Button
                              size='sm'
                              variant='outline'
                              render={
                                <Link
                                  to='/playground'
                                  search={{ model: name }}
                                />
                              }
                            >
                              {t('Try now')}
                            </Button>
                          )}
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => props.onDetails(name)}
                        >
                          {t('Details')}
                        </Button>
                        <Button
                          size='sm'
                          render={
                            <Link
                              to='/smart-routing'
                              search={{ model: name }}
                            />
                          }
                        >
                          {t('Smart Routing')}
                          <ArrowUpRight />
                        </Button>
                      </div>
                    </div>
                  ))
                })}
              </div>
            )}
          </article>
        )
      })}
    </div>
  )
}
