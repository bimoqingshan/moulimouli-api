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
import type { ColumnDef, Row } from '@tanstack/react-table'
import { Lock } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { useMediaQuery } from '@/hooks'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  canAdjustMarkup,
  quoteKind,
  type ListingChange,
  type ModelListing,
} from './api'
import { ListingPrice, MarkupLabel, UpstreamQuote } from './ListingPrice'

const statusColors = {
  listed: 'success',
  pending: 'warning',
  delisted: 'neutral',
  unavailable: 'danger',
} as const

export function useListingColumns(
  channelCounts: Map<string, { all: number; listed: number }>,
  onShowChannels: (model: string) => void,
  selectable: boolean,
  onMarkup: (listing: ModelListing) => void,
  onConfirm: (change: ListingChange) => void
) {
  const { t, i18n } = useTranslation()
  const isMobile = useMediaQuery('(max-width: 640px)')
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const labels = useMemo(
    () => ({
      all: t('All'),
      pending: t('Pending review'),
      listed: t('Listed'),
      delisted: t('Delisted'),
      unavailable: t('Removed upstream'),
    }),
    [t]
  )

  const columns = useMemo<ColumnDef<ModelListing>[]>(() => {
    function renderCheckbox(row: Row<ModelListing>) {
      const listing = row.original
      return (
        <Checkbox
          aria-label={t('Select {{name}}', {
            name: `${listing.model_name} · ${listing.channel_name} #${listing.channel_id}`,
          })}
          checked={row.getIsSelected()}
          disabled={!row.getCanSelect()}
          onCheckedChange={(checked) => row.toggleSelected(checked)}
        />
      )
    }

    const columns: ColumnDef<ModelListing>[] = [
      {
        accessorKey: 'model_name',
        filterFn: 'equals',
        header: t('Model'),
        meta: { mobileTitle: true },
        size: 230,
        cell: ({ row }) => {
          const name = row.original.model_name
          const count = channelCounts.get(name)?.all
          return (
            <div className='min-w-0 space-y-0.5'>
              <div className='flex min-w-0 items-center gap-1'>
                {selectable && isMobile && renderCheckbox(row)}
                <span className='font-mono text-sm wrap-anywhere whitespace-normal'>
                  {name}
                </span>
                <CopyButton className='size-6' value={name} />
              </div>
              {count && count > 1 && (
                <Button
                  size='xs'
                  variant='link'
                  className='px-0'
                  aria-label={t('Show all channels for {{model}}', {
                    model: name,
                  })}
                  onClick={() => onShowChannels(name)}
                >
                  {t('{{count}} channels', {
                    count: formatNumber(count, locale),
                  })}
                </Button>
              )}
            </div>
          )
        },
      },
      {
        accessorKey: 'channel_name',
        filterFn: (row, _, selected: string[]) =>
          selected.includes(String(row.original.channel_id)),
        header: t('Channel'),
        size: 155,
        cell: ({ row: { original: listing } }) => (
          <div className='space-y-1 wrap-anywhere whitespace-normal'>
            <div>{listing.channel_name}</div>
            <div className='text-muted-foreground text-xs'>
              #{listing.channel_id} {listing.plugin_key}
            </div>
            {!listing.channel_enabled && (
              <StatusBadge
                variant='neutral'
                copyable={false}
                label={t('Channel disabled')}
              />
            )}
          </div>
        ),
      },
      {
        id: 'status',
        header: t('Status'),
        size: 130,
        meta: { mobileBadge: true },
        cell: ({ row: { original: listing } }) => (
          <StatusBadge
            variant={statusColors[listing.status]}
            copyable={false}
            label={labels[listing.status]}
          />
        ),
      },
      {
        id: 'cost',
        accessorFn: quoteKind,
        enableGlobalFilter: false,
        header: t('Upstream quote'),
        filterFn: (row, _, selected: string[]) =>
          selected.includes(quoteKind(row.original)),
        size: 195,
        cell: ({ row }) => <UpstreamQuote listing={row.original} />,
      },
      {
        id: 'price',
        header: t('Selling price'),
        size: 210,
        cell: ({ row: { original: listing } }) => (
          <div className='space-y-1'>
            {(listing.status === 'pending' || listing.status === 'delisted') &&
            !listing.cost_expr ? (
              <p className='text-muted-foreground text-xs whitespace-normal'>
                {t('Waiting for a new cost probe.')}
              </p>
            ) : (
              <ListingPrice
                listing={listing}
                expression={listing.selling_expr}
              />
            )}
            {listing.cost_expr &&
              !listing.custom_price &&
              listing.selling_expr &&
              listing.selling_expr === listing.suggested_expr && (
                <MarkupLabel listing={listing} />
              )}
            {listing.shared_price && (
              <StatusBadge
                variant='info'
                copyable={false}
                label={t('Shared plugin price')}
              />
            )}
            {listing.locked && (
              <StatusBadge
                icon={Lock}
                copyable={false}
                label={t('Price locked')}
              />
            )}
            {listing.status === 'listed' && !listing.cost_expr && (
              <p className='text-muted-foreground text-xs whitespace-normal'>
                {t('Waiting for a new cost probe.')}
              </p>
            )}
            {listing.custom_price && (
              <StatusBadge
                variant='info'
                copyable={false}
                label={t('Fixed selling price')}
              />
            )}
            {!listing.priced &&
              listing.cost_expr &&
              (listing.status === 'pending' ||
                listing.status === 'delisted') && (
                <p className='text-warning text-xs whitespace-normal'>
                  {t('No matching selling price.')}
                </p>
              )}
          </div>
        ),
      },
      {
        id: 'actions',
        header: t('Actions'),
        size: 220,
        cell: ({ row: { original: listing } }) => {
          if (listing.status === 'unavailable' || !listing.channel_enabled) {
            return null
          }
          return (
            <div className='flex flex-wrap items-center justify-end gap-1.5'>
              <Button
                variant='outline'
                size='sm'
                disabled={!canAdjustMarkup(listing)}
                onClick={() => onMarkup(listing)}
              >
                {t('Adjust markup')}
              </Button>
              {listing.status === 'pending' && (
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => onConfirm({ listing, action: 'reject' })}
                >
                  {t('Reject')}
                </Button>
              )}
              {listing.status === 'listed' ? (
                <Button
                  variant='destructive'
                  size='sm'
                  onClick={() => onConfirm({ listing, action: 'delist' })}
                >
                  {t('Delist model')}
                </Button>
              ) : (
                <Button
                  variant='brand'
                  size='sm'
                  disabled={!listing.cost_expr || !listing.priced}
                  onClick={() => onConfirm({ listing, action: 'list' })}
                >
                  {listing.status === 'pending'
                    ? t('Approve and list')
                    : t('List model')}
                </Button>
              )}
            </div>
          )
        },
      },
    ]
    if (selectable && !isMobile) {
      columns.unshift({
        id: 'select',
        size: 44,
        enableHiding: false,
        header: ({ table }) => (
          <Checkbox
            aria-label={t('Select this page')}
            checked={table.getIsAllPageRowsSelected()}
            indeterminate={table.getIsSomePageRowsSelected()}
            disabled={
              !table.getRowModel().rows.some((row) => row.getCanSelect())
            }
            onCheckedChange={(checked) =>
              table.toggleAllPageRowsSelected(checked)
            }
          />
        ),
        cell: ({ row }) => renderCheckbox(row),
      })
    }
    return columns
  }, [
    channelCounts,
    labels,
    locale,
    onConfirm,
    isMobile,
    selectable,
    onMarkup,
    onShowChannels,
    t,
  ])
  return { labels, columns }
}
