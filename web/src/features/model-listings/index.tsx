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
import type {
  ColumnFiltersState,
  RowSelectionState,
} from '@tanstack/react-table'
import { RefreshCw } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  canAdjustMarkup,
  useModelListings,
  type ListingChange,
  type ModelListing,
} from './api'
import { ListingBulkActions } from './ListingBulkActions'
import { ListingConfirmation } from './ListingConfirmation'
import { MarkupEditor } from './MarkupEditor'
import { PendingReview } from './PendingReview'
import { useListingColumns } from './use-listing-columns'

export function ModelListings() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const query = useModelListings()
  const [status, setStatus] = useState('all')
  const [search, setSearch] = useState('')
  const [filters, setFilters] = useState<ColumnFiltersState>([])
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const listed = status === 'listed'
  const [markup, setMarkup] = useState<ModelListing | null>(null)
  const [change, setChange] = useState<ListingChange | null>(null)

  const { listings, channelCounts, totals } = useMemo(() => {
    const compareNames = new Intl.Collator(locale).compare
    const listings = [...(query.data ?? [])].sort(
      (left, right) =>
        compareNames(left.model_name, right.model_name) ||
        left.channel_id - right.channel_id
    )
    const totals = {
      all: listings.length,
      pending: 0,
      listed: 0,
      delisted: 0,
      unavailable: 0,
    }
    const channelCounts = new Map<string, { all: number; listed: number }>()
    const pending = new Set<string>()
    for (const { model_name, status } of listings) {
      if (status === 'pending') pending.add(model_name)
      else totals[status]++
      const counts = channelCounts.get(model_name) ?? { all: 0, listed: 0 }
      counts.all++
      if (status === 'listed') counts.listed++
      channelCounts.set(model_name, counts)
    }
    totals.pending = pending.size
    return { listings, channelCounts, totals }
  }, [query.data, locale])

  const showChannels = useCallback((model: string) => {
    setRowSelection({})
    setStatus('all')
    setSearch('')
    setFilters([{ id: 'model_name', value: model }])
  }, [])
  const { labels, columns } = useListingColumns(
    channelCounts,
    showChannels,
    listed,
    setMarkup,
    setChange
  )
  const rows = useMemo(
    () =>
      status === 'all'
        ? listings
        : listings.filter((item) => item.status === status),
    [listings, status]
  )

  const channelOptions = useMemo(() => {
    if (!listed && status !== 'pending') return []
    const channels = new Map<number, string>()
    for (const listing of rows) {
      channels.set(listing.channel_id, listing.channel_name)
    }
    const collator = new Intl.Collator(locale)
    return Array.from(channels, ([id, name]) => ({
      value: String(id),
      label: `${name} #${id}`,
    })).sort((a, b) => collator.compare(a.label, b.label))
  }, [rows, locale, listed, status])

  const { table } = useDataTable({
    data: rows,
    columns,
    getRowId: (item) => `${item.channel_id}:${item.model_name}`,
    rowSelection,
    onRowSelectionChange: setRowSelection,
    enableRowSelection: (row) => listed && canAdjustMarkup(row.original),
    enableSorting: false,
    globalFilterFn: 'includesString',
    globalFilter: search,
    onGlobalFilterChange: (value) => {
      setRowSelection({})
      setSearch(value)
    },
    columnFilters: filters,
    onColumnFiltersChange: (value) => {
      setRowSelection({})
      setFilters(value)
    },
  })
  const eligible = listed
    ? table.getFilteredRowModel().rows.filter((row) => row.getCanSelect())
        .length
    : 0
  const model = filters.find((filter) => filter.id === 'model_name')
  const modelFilter = model && (
    <span className='bg-muted max-w-full rounded-lg px-2 py-1 font-mono text-xs wrap-anywhere'>
      {t('Model')} · {String(model.value)}
    </span>
  )

  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>{t('Model listings')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          disabled={query.isFetching}
          aria-busy={query.isFetching}
          onClick={() => {
            setRowSelection({})
            void query.refetch()
          }}
        >
          <RefreshCw
            aria-hidden='true'
            className={
              query.isFetching ? 'motion-safe:animate-spin' : undefined
            }
          />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        {query.isError ? (
          <ErrorState
            description={query.error.message}
            onRetry={() => void query.refetch()}
          />
        ) : (
          <div className='flex h-full min-h-0 flex-col gap-3'>
            <Tabs
              value={status}
              onValueChange={(value) => {
                setRowSelection({})
                if (status === 'pending' || listed) {
                  setFilters(model ? [model] : [])
                }
                setStatus(value)
              }}
            >
              <TabsList
                aria-label={t('Status')}
                className='max-w-full flex-wrap justify-start gap-1 group-data-horizontal/tabs:h-auto'
              >
                {Object.entries(labels).map(([key, label]) => (
                  <TabsTrigger
                    key={key}
                    value={key}
                    className='h-auto min-h-8 px-2.5'
                  >
                    {key === 'pending' ? t('Pending models') : label}{' '}
                    {query.data && (
                      <span className='text-muted-foreground text-xs tabular-nums'>
                        {formatNumber(
                          totals[key as keyof typeof totals],
                          locale
                        )}
                      </span>
                    )}
                  </TabsTrigger>
                ))}
              </TabsList>
            </Tabs>
            <div className='min-h-0 flex-1'>
              {status === 'pending' ? (
                <PendingReview
                  table={table}
                  channelCounts={channelCounts}
                  channelOptions={channelOptions}
                  onShowChannels={showChannels}
                  modelFilter={modelFilter}
                  isLoading={query.isLoading}
                  isFetching={query.isFetching}
                />
              ) : (
                <DataTablePage
                  table={table}
                  columns={columns}
                  isLoading={query.isLoading}
                  isFetching={query.isFetching}
                  applyHeaderSize
                  pinnedColumns={[{ columnId: 'actions', side: 'right' }]}
                  emptyTitle={t('No Models Found')}
                  emptyDescription={
                    search || filters.length
                      ? t('Try adjusting your search')
                      : undefined
                  }
                  bulkActions={listed && <ListingBulkActions table={table} />}
                  showMobileBulkActions
                  toolbarProps={{
                    filters: listed
                      ? [
                          {
                            columnId: 'channel_name',
                            title: t('Channel'),
                            options: channelOptions,
                          },
                        ]
                      : undefined,
                    preActions: listed && (
                      <Button
                        variant='outline'
                        disabled={!eligible || table.getIsAllRowsSelected()}
                        onClick={() => table.toggleAllRowsSelected(true)}
                      >
                        {t('Select all eligible listings ({{count}})', {
                          count: formatNumber(eligible, locale),
                        })}
                      </Button>
                    ),
                    searchPlaceholder: t('Search models or channels...'),
                    hideViewOptions: true,
                    additionalSearch: modelFilter,
                  }}
                />
              )}
            </div>
          </div>
        )}
        {markup && (
          <MarkupEditor
            listing={markup}
            onClose={() => setMarkup(null)}
            onConfirm={setChange}
          />
        )}
        {change && (
          <ListingConfirmation
            change={change}
            onCancel={() => setChange(null)}
            onSuccess={() => {
              setChange(null)
              setRowSelection({})
              setMarkup(null)
            }}
          />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
