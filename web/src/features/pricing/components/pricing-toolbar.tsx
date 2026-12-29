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
import { ArrowUpDown, Check, RotateCcw, SlidersHorizontal } from 'lucide-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTableViewModeToggle } from '@/components/data-table'
import {
  sideDrawerContentClassName,
  sideDrawerFormClassName,
  sideDrawerFooterClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  getSortLabels,
  MODEL_ORDER_SORTS,
  type SortOption,
  type ViewMode,
} from '../constants'
import type { TokenUnit } from '../types'
import { PricingSidebar, type PricingSidebarProps } from './pricing-sidebar'

const segmentClassName =
  'bg-muted/60 min-h-9 min-w-max shrink-0 rounded-xl border p-0.5 data-[size=sm]:rounded-xl'
const segmentItemClassName =
  'text-muted-foreground aria-pressed:bg-card aria-pressed:text-brand-accent-ink h-7 min-w-max flex-auto rounded-[9px] px-1.5 text-xs whitespace-nowrap aria-pressed:shadow-xs motion-reduce:transition-none sm:px-2.5'

export interface PricingToolbarProps extends PricingSidebarProps {
  filteredCount: number
  totalCount?: number
  sortBy: string
  onSortChange: (value: string) => void
  tokenUnit: TokenUnit
  onTokenUnitChange: (value: TokenUnit) => void
  showRechargePrice: boolean
  onRechargePriceChange: (value: boolean) => void
  viewMode: ViewMode
  onViewModeChange: (value: ViewMode) => void
  activeFilterCount: number
}

export function PricingToolbar(props: PricingToolbarProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [mobileFiltersOpen, setMobileFiltersOpen] = useState(false)
  const sortLabels = getSortLabels(t)
  const sortEntries = Object.entries(sortLabels)
  const sortGroups = [
    {
      id: 'order',
      entries: sortEntries.filter(([value]) => MODEL_ORDER_SORTS.has(value)),
    },
    {
      id: 'other',
      entries: sortEntries.filter(([value]) => !MODEL_ORDER_SORTS.has(value)),
    },
  ]

  return (
    <div className='@container/toolbar min-w-0'>
      <div className='flex min-w-0 flex-wrap items-center gap-1.5 sm:gap-2'>
        <div
          className={cn(
            'flex min-w-0 flex-wrap items-center gap-2.5',
            props.viewMode === 'card' &&
              props.totalCount === props.filteredCount &&
              'lg:contents'
          )}
        >
          <Button
            type='button'
            variant='outline'
            size='sm'
            aria-expanded={mobileFiltersOpen}
            aria-haspopup='dialog'
            title={t('Filter')}
            onClick={() => setMobileFiltersOpen(true)}
            className='relative h-9 gap-1.5 rounded-xl px-2.5 lg:hidden'
          >
            <SlidersHorizontal aria-hidden className='size-3.5' />
            <span className='@min-[19rem]/toolbar:@max-[22rem]/toolbar:sr-only'>
              {t('Filter')}
            </span>
            {props.activeFilterCount > 0 && (
              <Badge className='size-5 justify-center rounded-full p-0 text-[10px] @max-[26rem]/toolbar:absolute @max-[26rem]/toolbar:-end-1 @max-[26rem]/toolbar:-top-1 @max-[26rem]/toolbar:size-4'>
                {props.activeFilterCount}
              </Badge>
            )}
          </Button>

          <div
            role='status'
            aria-atomic='true'
            className={cn(
              'text-muted-foreground flex flex-wrap items-baseline gap-x-1 text-[13px] sm:text-sm @max-[30rem]/toolbar:sr-only',
              props.viewMode === 'card' &&
                props.totalCount === props.filteredCount &&
                'sr-only'
            )}
          >
            <span className='text-foreground text-base font-semibold tracking-tight tabular-nums sm:text-lg'>
              {formatNumber(props.filteredCount, locale)}
            </span>{' '}
            <span>{props.filteredCount === 1 ? t('model') : t('models')}</span>
            {props.totalCount != null &&
              props.filteredCount !== props.totalCount && (
                <span className='text-muted-foreground text-xs tabular-nums'>
                  {' / '}
                  {formatNumber(props.totalCount, locale)}
                </span>
              )}
          </div>
        </div>

        <div className='me-auto flex min-w-0 items-center gap-1.5 max-sm:grow max-sm:justify-between sm:gap-2'>
          <DropdownMenu modal={false}>
            <DropdownMenuTrigger
              render={
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  title={sortLabels[props.sortBy as SortOption] || t('Sort')}
                  className='h-9 max-w-40 min-w-0 gap-1.5 rounded-xl px-2.5 text-[13px] sm:px-3'
                />
              }
            >
              <ArrowUpDown aria-hidden className='size-3.5' />
              <span className='truncate @max-[26rem]/toolbar:sr-only'>
                {sortLabels[props.sortBy as SortOption] || t('Sort')}
              </span>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align='end'
              className='w-fit min-w-48 rounded-2xl p-1.5'
            >
              {sortGroups.map((group, index) => (
                <Fragment key={group.id}>
                  {index > 0 && <DropdownMenuSeparator />}
                  <DropdownMenuGroup>
                    {group.entries.map(([value, label]) => (
                      <DropdownMenuItem
                        key={value}
                        onClick={() => props.onSortChange(value)}
                        aria-current={props.sortBy === value}
                        className='aria-[current=true]:text-brand-accent-ink min-h-9 gap-2 rounded-lg'
                      >
                        <Check
                          aria-hidden
                          className={cn(
                            'size-4 shrink-0',
                            props.sortBy === value ? 'opacity-100' : 'opacity-0'
                          )}
                        />
                        {label}
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuGroup>
                </Fragment>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
          <DataTableViewModeToggle
            className='h-9 [&_button]:w-8'
            value={props.viewMode}
            onChange={props.onViewModeChange}
          />
        </div>
        <div className='flex min-w-0 flex-wrap items-center gap-1.5 max-sm:grow sm:gap-2'>
          <ToggleGroup
            value={[props.showRechargePrice ? 'recharge' : 'standard']}
            onValueChange={(values) => {
              if (values.length > 0) {
                props.onRechargePriceChange(values[0] === 'recharge')
              }
            }}
            spacing={0.5}
            size='sm'
            aria-label={t('Price display mode')}
            className={cn(segmentClassName, 'max-sm:grow')}
          >
            <ToggleGroupItem value='standard' className={segmentItemClassName}>
              {t('Standard')}
            </ToggleGroupItem>
            <ToggleGroupItem value='recharge' className={segmentItemClassName}>
              {t('Recharge')}
            </ToggleGroupItem>
          </ToggleGroup>
          <ToggleGroup
            value={[props.tokenUnit]}
            onValueChange={(values) => {
              if (values[0] === 'M' || values[0] === 'K') {
                props.onTokenUnitChange(values[0])
              }
            }}
            spacing={0.5}
            size='sm'
            aria-label={t('Token unit')}
            className={segmentClassName}
          >
            <ToggleGroupItem
              dir='ltr'
              value='M'
              className={segmentItemClassName}
            >
              /1M
            </ToggleGroupItem>
            <ToggleGroupItem
              dir='ltr'
              value='K'
              className={segmentItemClassName}
            >
              /1K
            </ToggleGroupItem>
          </ToggleGroup>
        </div>
      </div>

      <Sheet open={mobileFiltersOpen} onOpenChange={setMobileFiltersOpen}>
        <SheetContent
          side='left'
          className={sideDrawerContentClassName('sm:max-w-md sm:rounded-e-3xl')}
        >
          <SheetHeader className={sideDrawerHeaderClassName()}>
            <SheetTitle className='flex items-center gap-2'>
              <SlidersHorizontal
                aria-hidden
                className='text-brand-accent-ink size-4'
              />
              {t('Filter')}
            </SheetTitle>
            <SheetDescription className='pe-8 text-pretty wrap-anywhere'>
              {t('Filter models...')}
            </SheetDescription>
          </SheetHeader>
          <div
            className={sideDrawerFormClassName('gap-0 overscroll-y-contain')}
          >
            <PricingSidebar
              inSheet
              quotaTypeFilter={props.quotaTypeFilter}
              endpointTypeFilter={props.endpointTypeFilter}
              vendorFilter={props.vendorFilter}
              tagFilter={props.tagFilter}
              onQuotaTypeChange={props.onQuotaTypeChange}
              onEndpointTypeChange={props.onEndpointTypeChange}
              onVendorChange={props.onVendorChange}
              onTagChange={props.onTagChange}
              vendors={props.vendors}
              tags={props.tags}
              models={props.models}
              hasActiveFilters={props.hasActiveFilters}
              onClearFilters={props.onClearFilters}
              variantFilters={props.variantFilters}
              className='border-0 bg-transparent p-0 shadow-none'
            />
          </div>
          <SheetFooter
            className={sideDrawerFooterClassName(
              'grid-cols-[auto_minmax(0,1fr)] sm:flex-nowrap'
            )}
          >
            <Button
              type='button'
              variant='outline'
              className='h-auto min-h-11 rounded-xl px-3 whitespace-normal'
              onClick={props.onClearFilters}
              disabled={!props.hasActiveFilters}
            >
              <RotateCcw aria-hidden className='size-3.5' />
              {t('Reset')}
            </Button>
            <Button
              className='gateway-action h-auto min-h-11 min-w-0 flex-1 rounded-xl py-2 font-semibold wrap-anywhere whitespace-normal'
              onClick={() => setMobileFiltersOpen(false)}
            >
              {t('Show results')} · {formatNumber(props.filteredCount, locale)}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </div>
  )
}
