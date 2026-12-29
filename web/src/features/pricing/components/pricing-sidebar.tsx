import { Check, ChevronDown, RotateCcw, SlidersHorizontal } from 'lucide-react'
import { memo, useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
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
import { cn } from '@/lib/utils'

import {
  ENDPOINT_TYPES,
  FILTER_ALL,
  QUOTA_TYPES,
  getEndpointTypeLabels,
  getQuotaTypeLabels,
} from '../constants'
import { getModelQuotaType, parseTags } from '../lib/filters'
import type { PricingModel, PricingVendor } from '../types'

type FilterOption = {
  value: string
  label: string
  count?: number
  icon?: ReactNode
}

type FilterSectionProps = {
  title: string
  value: string
  options: FilterOption[]
  onChange: (value: string) => void
}

export interface PricingSidebarProps {
  quotaTypeFilter: string
  endpointTypeFilter: string
  vendorFilter: string
  tagFilter: string
  onQuotaTypeChange: (value: string) => void
  onEndpointTypeChange: (value: string) => void
  onVendorChange: (value: string) => void
  onTagChange: (value: string) => void
  vendors: PricingVendor[]
  tags: string[]
  models: Array<PricingModel & { members?: PricingModel[] }>
  hasActiveFilters: boolean
  onClearFilters: () => void
  variantFilters?: ReactNode
  inSheet?: boolean
  className?: string
}

function FilterChip(props: {
  option: FilterOption
  active: boolean
  onClick: () => void
}) {
  return (
    <Button
      type='button'
      variant='ghost'
      size='sm'
      onClick={props.onClick}
      aria-pressed={props.active}
      className={cn(
        'h-11 w-full justify-between gap-2 rounded-xl px-2.5 text-[13px] font-normal focus-visible:ring-inset lg:h-9',
        props.active
          ? 'bg-brand-accent-wash text-brand-accent-ink hover:bg-brand-accent/15 hover:text-brand-accent-ink dark:hover:bg-brand-accent/15 font-semibold'
          : 'text-muted-foreground hover:bg-muted/70 hover:text-foreground'
      )}
      title={props.option.label}
    >
      <span className='flex min-w-0 items-center gap-2'>
        <span
          aria-hidden='true'
          className={cn(
            'grid size-3.5 shrink-0 place-items-center rounded-full border motion-safe:transition-colors',
            props.active
              ? 'border-brand-accent bg-brand-accent text-white dark:text-black'
              : 'border-foreground/20 bg-card'
          )}
        >
          {props.active && <Check className='size-2.5' strokeWidth={3} />}
        </span>
        {props.option.icon && (
          <span className='flex shrink-0 items-center'>
            {props.option.icon}
          </span>
        )}
        <span className='truncate'>{props.option.label}</span>
      </span>
      {props.option.count != null && (
        <span
          className={cn(
            'shrink-0 text-xs tabular-nums',
            props.active ? 'text-brand-accent-ink' : 'text-muted-foreground'
          )}
        >
          {props.option.count}
        </span>
      )}
    </Button>
  )
}

function FilterSection(props: FilterSectionProps) {
  return (
    <Collapsible
      defaultOpen
      className='border-border/60 border-b pb-1 last:border-b-0 last:pb-0'
    >
      <CollapsibleTrigger className='group focus-visible:ring-ring/60 flex min-h-11 w-full items-center justify-between gap-2 rounded-lg px-1 py-2.5 text-start outline-none focus-visible:ring-2 focus-visible:ring-inset'>
        <span className='text-foreground group-hover:text-brand-accent-ink text-[13px] font-semibold wrap-anywhere motion-safe:transition-colors'>
          {props.title}
        </span>
        <ChevronDown
          aria-hidden
          className='text-muted-foreground size-4 shrink-0 group-data-[panel-open]:rotate-180 motion-safe:transition-transform'
        />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div
          role='group'
          aria-label={props.title}
          className='hover-scrollbar mb-2 flex flex-col gap-0.5 lg:max-h-64 lg:overflow-y-auto'
        >
          {props.options.map((option) => (
            <FilterChip
              key={option.value}
              option={option}
              active={props.value === option.value}
              onClick={() => props.onChange(option.value)}
            />
          ))}
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}

export const PricingSidebar = memo(function PricingSidebar(
  props: PricingSidebarProps
) {
  const { t } = useTranslation()
  const counts = useMemo(() => {
    const vendors = new Map<string, number>()
    const tags = new Map<string, number>()
    const endpoints = new Map<string, number>()
    const quotas = { token: 0, request: 0, task: 0 }
    for (const model of props.models) {
      const members = model.members ?? [model]
      for (const vendor of new Set(members.map((m) => m.vendor_name))) {
        if (vendor) vendors.set(vendor, (vendors.get(vendor) ?? 0) + 1)
      }
      const aliases = members.flatMap((m) =>
        parseTags(m.tags).map((tag) => tag.toLowerCase())
      )
      for (const tag of new Set(aliases)) {
        tags.set(tag, (tags.get(tag) ?? 0) + 1)
      }
      for (const endpoint of new Set(
        members.flatMap((m) => m.supported_endpoint_types ?? [])
      )) {
        endpoints.set(endpoint, (endpoints.get(endpoint) ?? 0) + 1)
      }
      for (const quotaType of new Set(
        members.map((m) => getModelQuotaType(m))
      )) {
        if (quotaType) quotas[quotaType]++
      }
    }
    return { vendors, tags, endpoints, quotas }
  }, [props.models])
  const quotaTypeLabels = getQuotaTypeLabels(t)
  const endpointTypeLabels = getEndpointTypeLabels(t)

  const vendorOptions: FilterOption[] = [
    {
      value: FILTER_ALL,
      label: t('All Vendors'),
      count: props.models.length,
    },
    ...props.vendors
      .map((vendor) => ({
        value: vendor.name,
        label: vendor.name,
        count: counts.vendors.get(vendor.name) ?? 0,
        icon: vendor.icon ? getLobeIcon(vendor.icon, 14) : undefined,
      }))
      .filter((vendor) => vendor.count > 0),
  ]

  const quotaOptions: FilterOption[] = [
    {
      value: QUOTA_TYPES.ALL,
      label: quotaTypeLabels[QUOTA_TYPES.ALL],
      count: props.models.length,
    },
    {
      value: QUOTA_TYPES.TOKEN,
      label: quotaTypeLabels[QUOTA_TYPES.TOKEN],
      count: counts.quotas.token,
    },
    {
      value: QUOTA_TYPES.REQUEST,
      label: quotaTypeLabels[QUOTA_TYPES.REQUEST],
      count: counts.quotas.request,
    },
    {
      value: QUOTA_TYPES.TASK,
      label: quotaTypeLabels[QUOTA_TYPES.TASK],
      count: counts.quotas.task,
    },
  ]

  const tagOptions: FilterOption[] = [
    {
      value: FILTER_ALL,
      label: t('All Tags'),
      count: props.models.length,
    },
    ...props.tags.map((tag) => ({
      value: tag,
      label: tag,
      count: counts.tags.get(tag.toLowerCase()) ?? 0,
    })),
  ]

  const endpointOptions: FilterOption[] = [
    {
      value: ENDPOINT_TYPES.ALL,
      label: endpointTypeLabels[ENDPOINT_TYPES.ALL],
      count: props.models.length,
    },
    ...Object.entries(endpointTypeLabels)
      .filter(([value]) => value !== ENDPOINT_TYPES.ALL)
      .map(([value, label]) => ({
        value,
        label,
        count: counts.endpoints.get(value) ?? 0,
      })),
  ]

  return (
    <aside
      aria-label={t('Filter')}
      className={cn(
        'bg-card min-w-0 rounded-2xl border px-3 py-3 shadow-xs',
        props.className
      )}
    >
      {!props.inSheet && (
        <div className='mb-2 flex flex-wrap items-center justify-between gap-2 ps-1'>
          <h2 className='text-foreground flex min-w-0 items-center gap-2 text-base font-semibold wrap-anywhere'>
            <SlidersHorizontal aria-hidden className='size-4 shrink-0' />
            {t('Filter')}
          </h2>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={props.onClearFilters}
            disabled={!props.hasActiveFilters}
            className='text-muted-foreground hover:text-brand-accent-ink h-8 gap-1.5 rounded-lg px-2 text-xs'
          >
            <RotateCcw aria-hidden className='size-3.5' />
            {t('Reset')}
          </Button>
        </div>
      )}

      {props.hasActiveFilters && !props.inSheet && (
        <Badge variant='secondary' className='mb-3'>
          {t('Filters active')}
        </Badge>
      )}

      <div className='mb-2 flex min-w-0 flex-col gap-2 empty:hidden'>
        {props.variantFilters}
      </div>
      <div className='space-y-1'>
        <FilterSection
          title={t('All Vendors')}
          value={props.vendorFilter}
          options={vendorOptions}
          onChange={props.onVendorChange}
        />
        {props.tags.length > 0 && (
          <FilterSection
            title={t('Model Tags')}
            value={props.tagFilter}
            options={tagOptions}
            onChange={props.onTagChange}
          />
        )}
        <FilterSection
          title={t('Pricing Type')}
          value={props.quotaTypeFilter}
          options={quotaOptions}
          onChange={props.onQuotaTypeChange}
        />
        <FilterSection
          title={t('Endpoint Type')}
          value={props.endpointTypeFilter}
          options={endpointOptions}
          onChange={props.onEndpointTypeChange}
        />
      </div>
    </aside>
  )
})
