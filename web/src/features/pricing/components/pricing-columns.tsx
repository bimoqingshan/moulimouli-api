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
import { Link } from '@tanstack/react-router'
import type { CellContext, ColumnDef } from '@tanstack/react-table'
import { ArrowUpRight } from 'lucide-react'
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import {
  BadgeCell,
  BadgeListCell,
  DataTableColumnHeader,
} from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
import type { RouteMetricsState } from '@/features/performance-metrics/lib/route-metrics'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { getLobeIcon } from '@/lib/lobe-icon'

import { parseTags } from '../lib/filters'
import type { PricingModel } from '../types'
import { CachedPriceCell } from './cached-price-cell'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { ModelDetailsIcon } from './model-details-icon'
import { ModelPerfStrip } from './model-perf-strip'
import { ModelPriceCell, type ModelPriceCellOptions } from './model-price-cell'

// ----------------------------------------------------------------------------
// Pricing Table Columns
// ----------------------------------------------------------------------------

export type PricingColumnsOptions = ModelPriceCellOptions & {
  onModelClick?: (name: string) => void
  showRouting?: boolean
  perfByModel?: ReadonlyMap<string, PerfModelSummary>
  metricState?: RouteMetricsState
}

export function usePricingColumns(
  options: PricingColumnsOptions = {}
): ColumnDef<PricingModel>[] {
  const { t } = useTranslation()

  // flexRender mounts cell functions as components. Preserve keyboard focus
  // on the model name when new measurements refresh the other columns.
  const { onModelClick, showRouting } = options
  const modelCell = useCallback(
    ({ row }: CellContext<PricingModel, unknown>) => {
      const model = row.original
      const root = model.route_root || model.model_name

      return (
        <div className='flex w-40 max-w-full min-w-0 items-center gap-2 sm:w-64 sm:gap-3'>
          <ModelDetailsIcon model={model} name={root} size='compact' />
          <div className='flex min-w-0 flex-1 flex-col items-start gap-0.5'>
            {onModelClick ? (
              <Button
                variant='link'
                aria-haspopup='dialog'
                className='text-foreground hover:text-brand-accent-ink h-auto min-h-8 max-w-full min-w-0 shrink justify-start rounded-md px-0 py-1 text-start leading-snug font-semibold whitespace-normal'
                title={root}
                onClick={(event) => {
                  event.stopPropagation()
                  onModelClick(model.model_name)
                }}
              >
                <span className='wrap-anywhere'>{root}</span>
              </Button>
            ) : (
              <span className='text-sm font-semibold wrap-anywhere whitespace-normal'>
                {root}
              </span>
            )}
            {showRouting && (
              <Link
                to='/smart-routing'
                preload={false}
                search={{ model: root }}
                className='text-muted-foreground hover:text-brand-accent-ink inline-flex min-h-7 max-w-full items-center gap-1 rounded-md text-xs wrap-anywhere whitespace-normal hover:underline motion-safe:transition-colors'
                onClick={(event) => {
                  event.stopPropagation()
                  promptForSignIn(event)
                }}
              >
                {t('Smart Routing')}
                <ArrowUpRight
                  aria-hidden='true'
                  className='size-3.5 shrink-0'
                />
              </Link>
            )}
          </div>
        </div>
      )
    },
    [onModelClick, showRouting, t]
  )

  return [
    // Model column
    {
      accessorKey: 'model_name',
      meta: { label: t('Model') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Model')} />
      ),
      cell: modelCell,
      minSize: 176,
    },

    // Price column
    {
      accessorKey: 'price',
      meta: { label: t('Price') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Example price')} />
      ),
      cell: ({ row }) => (
        <ModelPriceCell model={row.original} options={options} />
      ),
      size: 180,
      enableSorting: false,
    },

    // Type column
    {
      accessorKey: 'quota_type',
      header: t('Type'),
      cell: ({ row }) => (
        <ModelBillingModeBadge model={row.original} className='-ml-1.5' />
      ),
      size: 110,
      enableSorting: false,
    },

    // Success rate column
    {
      id: 'success_rate',
      header: t('7-day success rate'),
      cell: ({ row }) => (
        <ModelPerfStrip
          state={options.metricState}
          perf={options.perfByModel?.get(row.original.model_name)}
          variant='compact'
        />
      ),
      size: 170,
      enableSorting: false,
    },

    // Cached price column (Vercel AI Gateway style)
    {
      id: 'cached_price',
      header: t('Cached'),
      cell: ({ row }) => (
        <CachedPriceCell model={row.original} options={options} />
      ),
      size: 110,
      enableSorting: false,
    },

    // Vendor column
    {
      accessorKey: 'vendor_name',
      header: t('Vendor'),
      cell: ({ row }) => {
        const model = row.original
        if (!model.vendor_name) {
          return <span className='text-muted-foreground/50 text-xs'>—</span>
        }
        const vendorIcon = model.vendor_icon
          ? getLobeIcon(model.vendor_icon, 18)
          : null
        return (
          <BadgeCell className='max-w-48 gap-2'>
            {vendorIcon && (
              <span
                aria-hidden='true'
                className='grid size-7 shrink-0 place-items-center rounded-lg border bg-white text-zinc-900'
              >
                {vendorIcon}
              </span>
            )}
            <StatusBadge
              label={model.vendor_name}
              autoColor={model.vendor_name}
              size='sm'
              copyable={false}
            />
          </BadgeCell>
        )
      },
      size: 130,
      enableSorting: false,
    },

    // Tags column
    {
      accessorKey: 'tags',
      header: t('Tags'),
      cell: ({ row }) => {
        const tags = parseTags(row.original.tags)
        return (
          <BadgeListCell
            items={tags.map((tag) => (
              <StatusBadge
                key={tag}
                label={tag}
                autoColor={tag}
                size='sm'
                copyable={false}
              />
            ))}
          />
        )
      },
      size: 140,
      enableSorting: false,
    },

    // Endpoints column
    {
      accessorKey: 'supported_endpoint_types',
      header: t('Endpoints'),
      cell: ({ row }) => {
        const endpoints = row.original.supported_endpoint_types || []
        return (
          <BadgeListCell
            items={endpoints.map((ep) => (
              <StatusBadge
                key={ep}
                label={ep}
                autoColor={ep}
                size='sm'
                copyable={false}
              />
            ))}
          />
        )
      },
      size: 130,
      enableSorting: false,
    },
  ]
}
