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
import type { PaginationState } from '@tanstack/react-table'
import { Boxes, ListFilter, RotateCcw, SearchX } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePagination, useDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { SearchBar } from '@/features/pricing/components/search-bar'
import type { ModelCategory } from '@/features/pricing/lib/model-category'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import {
  groupModelsByProvider,
  MODEL_MODALITY_ORDER,
} from '@/lib/model-classification'
import { cn } from '@/lib/utils'

import { RouteModelRow, type ModelRouteSettings } from './RouteModelRow'
import type { RoutingModel } from './routing-catalog'

interface RouteCatalogProps extends ModelRouteSettings {
  models: RoutingModel[]
  invalid: [string, string[]][]
  initialModel?: string
  stacked: boolean
}

type RouteFilters = {
  query: string
  provider: string
  modality: ModelCategory | 'all'
  scope: 'all' | 'multiple' | 'sampled' | 'custom'
}

const defaultFilters: RouteFilters = {
  query: '',
  provider: 'all',
  modality: 'all',
  scope: 'all',
}
const defaultPageSize = 10

export function RouteCatalog(props: RouteCatalogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { models, stacked, initialModel, invalid, ...settings } = props
  const [filters, setFilters] = useState({
    ...defaultFilters,
    query: initialModel ?? '',
  })
  const [expanded, setExpanded] = useState(
    () =>
      initialModel &&
      models.find((m) =>
        m.members.some((member) => member.model_name === initialModel)
      )?.model_name
  )
  const [editing, setEditing] = useState<string>()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: defaultPageSize,
  })
  const list = useRef<HTMLUListElement>(null)
  const catalog = useRef<HTMLElement>(null)

  const { providers, categories, customCount } = useMemo(() => {
    const providers = groupModelsByProvider(models, (m) => ({
      name: m.model_name,
      vendorName: m.vendor_name,
    }))
    const counts = new Map<ModelCategory, number>()
    let customCount = 0
    for (const m of models) {
      counts.set(m.modality, (counts.get(m.modality) ?? 0) + 1)
      if (m.override || m.aliases.length) customCount++
    }
    const categories = MODEL_MODALITY_ORDER.filter((mod) =>
      counts.has(mod)
    ).map((mod) => ({ value: mod, count: counts.get(mod) ?? 0 }))
    return { providers, categories, customCount }
  }, [models])

  const visible = useMemo(() => {
    const query = filters.query.trim().toLowerCase()
    const matches: RoutingModel[] = []
    for (const provider of providers) {
      if (
        filters.provider !== 'all' &&
        filters.provider !== provider.providerName
      ) {
        continue
      }
      const vendorMatch = provider.providerName.toLowerCase().includes(query)
      for (const m of provider.items) {
        // Keep the row in place until its order is complete. Adding the first
        // group can temporarily remove all samples or all but one route.
        if (editing !== m.model_name) {
          if (filters.scope === 'multiple' && m.routeCount < 2) continue
          if (filters.scope === 'sampled' && !m.health?.request_count) continue
          if (filters.scope === 'custom' && !m.override && !m.aliases.length) {
            continue
          }
        }
        if (filters.modality !== 'all' && filters.modality !== m.modality) {
          continue
        }
        if (
          query &&
          m.members.some((member) => member.model_name.toLowerCase() === query)
        ) {
          matches.unshift(m)
        } else if (
          vendorMatch ||
          m.members.some((member) =>
            member.model_name.toLowerCase().includes(query)
          )
        ) {
          matches.push(m)
        }
      }
    }
    return matches
  }, [editing, filters, providers])
  const { table } = useDataTable({
    data: visible,
    columns: [],
    manualSorting: true,
    manualFiltering: true,
    autoResetPageIndex: false,
    pagination,
    onPaginationChange: (updater) => {
      setEditing(undefined)
      setExpanded(undefined)
      setPagination(updater)
      if (list.current) list.current.scrollTop = 0
      if (stacked) catalog.current?.scrollIntoView({ block: 'start' })
    },
    ensurePageInRange: (count) => {
      const lastPage = Math.max(0, count - 1)
      if (pagination.pageIndex > lastPage) {
        setPagination({ ...pagination, pageIndex: lastPage })
      }
    },
  })
  useEffect(() => {
    // Compact pagination has no size picker. TanStack keeps the first visible
    // model in range when returning from a larger desktop page.
    if (stacked && pagination.pageSize !== defaultPageSize) {
      table.setPageSize(defaultPageSize)
    }
  }, [stacked, pagination.pageSize, table])
  function updateFilters(patch: Partial<RouteFilters>) {
    setEditing(undefined)
    setFilters({ ...filters, ...patch })
    setPagination({ ...pagination, pageIndex: 0 })
    if (list.current) list.current.scrollTop = 0
    setExpanded(undefined)
  }
  const filtering =
    !!filters.query ||
    filters.modality !== 'all' ||
    filters.provider !== 'all' ||
    filters.scope !== 'all'
  const modalities = [
    { value: 'all', label: t('All Types') },
    ...categories.map((mod) => ({
      value: mod.value,
      label: `${t(mod.value)} · ${formatNumber(mod.count, locale)}`,
    })),
  ] as const
  const scopes = [
    ['all', t('All')],
    ['multiple', t('Multiple routes')],
    ['sampled', t('With samples')],
    ['custom', t('Custom')],
  ] as const
  return (
    <section
      ref={catalog}
      className='bg-card border-border/80 @container/catalog flex min-h-0 min-w-0 flex-col rounded-2xl border [--route-cols-wide:minmax(0,1.8fr)_minmax(0,1fr)_minmax(0,1.1fr)_minmax(0,1.15fr)_1rem] [--route-cols:minmax(0,1.6fr)_minmax(0,1fr)_minmax(0,1fr)_1rem]'
    >
      <div className='shrink-0 space-y-3 p-4 @min-[36rem]/catalog:px-5'>
        <div className='flex min-w-0 flex-wrap items-center justify-between gap-2'>
          <h2 className='flex items-center gap-2 text-base font-semibold'>
            {t('Model routes')}
            <span
              className='bg-muted text-muted-foreground rounded-md px-2 py-0.5 text-xs font-medium tabular-nums'
              aria-live='polite'
            >
              {formatNumber(visible.length, locale)}
              {filtering && ` / ${formatNumber(models.length, locale)}`}
            </span>
          </h2>
          {filtering && visible.length > 0 && (
            <Button
              size='sm'
              variant='ghost'
              className='text-muted-foreground ms-auto gap-1.5 text-xs'
              onClick={() => updateFilters(defaultFilters)}
            >
              <RotateCcw aria-hidden='true' />
              {t('Clear filters')}
            </Button>
          )}
          <div
            role='group'
            aria-label={t('Filters')}
            className='bg-muted/65 flex min-w-0 flex-wrap items-center gap-0.5 rounded-xl p-1 @max-[36rem]/catalog:w-full'
          >
            {scopes.map(([id, label]) => (
              <Button
                key={id}
                size='sm'
                variant='ghost'
                aria-pressed={id === filters.scope}
                className='text-muted-foreground aria-pressed:bg-card aria-pressed:text-foreground h-auto min-h-8 max-w-full gap-1.5 rounded-lg px-2 text-xs whitespace-normal aria-pressed:shadow-xs @max-[36rem]/catalog:grow @min-[42rem]/catalog:px-3'
                onClick={() =>
                  updateFilters({ scope: filters.scope === id ? 'all' : id })
                }
              >
                {label}
                {id === 'custom' && (
                  <span className='text-brand-accent-ink tabular-nums'>
                    {formatNumber(customCount, locale)}
                  </span>
                )}
              </Button>
            ))}
          </div>
        </div>
        <div className='flex min-w-0 flex-wrap items-center gap-2'>
          <SearchBar
            enableShortcut={false}
            className='min-w-0 grow basis-full @min-[36rem]/catalog:basis-44 [&_input]:h-10 [&_input]:rounded-lg [&_input]:pe-10 [&_input]:shadow-none'
            value={filters.query}
            onChange={(query) => updateFilters({ query })}
            onClear={() => updateFilters({ query: '' })}
          />
          {categories.length > 1 && (
            <Select
              items={modalities}
              value={filters.modality}
              onValueChange={(modality) => {
                if (modality) updateFilters({ modality })
              }}
            >
              <SelectTrigger
                aria-label={t('All Types')}
                className='min-w-0 flex-[1_1_6rem] data-[size=default]:h-10 @min-[36rem]/catalog:flex-[0_0_9rem]'
              >
                <ListFilter
                  className='text-muted-foreground @max-[24rem]/catalog:hidden'
                  aria-hidden='true'
                />
                <SelectValue className='min-w-0 truncate' />
              </SelectTrigger>
              <SelectContent
                alignItemWithTrigger={false}
                align='start'
                className='min-w-44 [&_[data-slot=select-item-text]]:min-w-0 [&_[data-slot=select-item-text]]:whitespace-normal'
              >
                {modalities.map((mod) => (
                  <SelectItem key={mod.value} value={mod.value}>
                    {mod.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          {providers.length > 1 && (
            <Combobox
              aria-label={t('All Vendors')}
              searchPlaceholder={t('Search vendors')}
              emptyText={t('No vendors found')}
              showSelectedIcon
              className='h-10 flex-[1.25_1_8rem] @min-[36rem]/catalog:flex-[0_0_12rem] @max-[24rem]/catalog:[&_[data-align=inline-start]]:hidden'
              popupClassName='min-w-56'
              options={[
                {
                  value: 'all',
                  label: t('All Vendors'),
                  icon: <Boxes className='size-4' />,
                },
                ...providers.map((group) => ({
                  value: group.providerName,
                  label: `${group.providerName === 'Other' ? t('Other') : group.providerName} · ${formatNumber(group.items.length, locale)}`,
                  icon:
                    group.items[0].vendor_icon || group.providerIcon ? (
                      getLobeIcon(
                        group.items[0].vendor_icon || group.providerIcon,
                        16
                      )
                    ) : (
                      <Boxes className='size-4' />
                    ),
                })),
              ]}
              value={filters.provider}
              onValueChange={(value) =>
                updateFilters({ provider: value ?? 'all' })
              }
            />
          )}
        </div>
      </div>
      {invalid.length > 0 && (
        <div className='max-h-28 shrink-0 overflow-y-auto border-t'>
          {invalid.map(([name]) => (
            <div
              role='alert'
              className='text-destructive flex flex-wrap items-center gap-2 px-4 py-2 text-sm wrap-anywhere'
              key={name}
            >
              {name} · {t('Invalid routing rules')}
              <Button
                size='sm'
                variant='outline'
                onClick={() => settings.changeRule(name, [])}
              >
                {t('Reset')}
              </Button>
            </div>
          ))}
        </div>
      )}
      <div className='border-border/70 bg-muted/45 text-muted-foreground hidden shrink-0 grid-cols-(--route-cols) gap-4 border-y px-5 py-2.5 text-xs font-medium @min-[36rem]/catalog:grid @min-[52rem]/catalog:grid-cols-(--route-cols-wide)'>
        <span>{t('Model')}</span>
        <span>{t('Routing strategy')}</span>
        <span className='hidden @min-[52rem]/catalog:block'>{t('Routes')}</span>
        <span>{t('7-day success rate')}</span>
      </div>
      <ul
        ref={list}
        aria-label={t('Model routes')}
        className={cn(
          'divide-border/65 min-w-0 divide-y @max-[36rem]/catalog:border-t',
          !stacked && 'min-h-0 flex-1 overflow-y-auto overscroll-contain',
          // Without the pager, leave the last model clear of the floating toolbox.
          !stacked && visible.length <= defaultPageSize && 'scroll-pb-12 pb-12'
        )}
      >
        {!visible.length && (
          <li>
            <EmptyState
              icon={SearchX}
              className='min-h-48'
              title={t('No models found')}
              action={
                filtering && (
                  <Button
                    variant='outline'
                    onClick={() => updateFilters(defaultFilters)}
                  >
                    {t('Clear filters')}
                  </Button>
                )
              }
            />
          </li>
        )}
        {table.getRowModel().rows.map(({ original: model }) => (
          <RouteModelRow
            {...settings}
            key={model.model_name}
            model={model}
            open={expanded === model.model_name}
            editing={editing === model.model_name}
            onEdit={() =>
              setEditing(
                editing === model.model_name ? undefined : model.model_name
              )
            }
            onToggle={() => {
              setEditing(undefined)
              setExpanded(
                expanded === model.model_name ? undefined : model.model_name
              )
            }}
          />
        ))}
      </ul>
      {visible.length > defaultPageSize && (
        <div className={cn('shrink-0 border-t px-4 py-3', !stacked && 'pe-14')}>
          <DataTablePagination table={table} compact={stacked} />
        </div>
      )}
    </section>
  )
}
