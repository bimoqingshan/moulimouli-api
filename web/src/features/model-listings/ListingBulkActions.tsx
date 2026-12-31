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
import type { ColumnDef, Table } from '@tanstack/react-table'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableBulkActions,
  DataTablePage,
  useDataTable,
} from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { useDebounce } from '@/hooks'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  listingTarget,
  previewBatchMarkup,
  useUpdateListing,
  type BatchMarkupRequest,
  isValidMarkup,
  type ModelListing,
} from './api'
import { ListingPrice, MarkupLabel } from './ListingPrice'
import { MarkupField } from './MarkupField'

type BatchSelection = {
  action: BatchMarkupRequest['action']
  targets: ModelListing[]
  skipped: number
}

export function ListingBulkActions({ table }: { table: Table<ModelListing> }) {
  const { t } = useTranslation()
  const [batch, setBatch] = useState<BatchSelection | null>(null)
  const selected = table
    .getFilteredSelectedRowModel()
    .rows.filter((row) => row.getCanSelect())
    .map((row) => row.original)
  const overrides = selected.filter(
    (row) => row.custom_price || row.custom_markup
  )
  return (
    <>
      <DataTableBulkActions table={table} entityName={t('listing')}>
        <Button
          variant='brand'
          size='sm'
          disabled={!selected.length}
          onClick={() =>
            setBatch({ action: 'set_markup', targets: selected, skipped: 0 })
          }
        >
          {t('Batch markup')}
        </Button>
        <Button
          variant='outline'
          size='sm'
          disabled={!overrides.length}
          onClick={() =>
            setBatch({
              action: 'reset_markup',
              targets: overrides,
              skipped: selected.length - overrides.length,
            })
          }
        >
          {t('Use channel markup')}
        </Button>
      </DataTableBulkActions>
      {batch && (
        <BatchMarkupDialog
          {...batch}
          onClose={() => setBatch(null)}
          onSuccess={() => {
            setBatch(null)
            table.resetRowSelection()
          }}
        />
      )}
    </>
  )
}

function BatchMarkupDialog({
  action,
  targets,
  skipped,
  onClose,
  onSuccess,
}: BatchSelection & { onClose: () => void; onSuccess: () => void }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [draft, setDraft] = useState('')
  const percent = Number(draft)
  const debounced = useDebounce(percent, 250)
  const reset = action === 'reset_markup'
  const valid = reset || isValidMarkup(draft)
  const settled = valid && debounced === percent
  // Keep both the target versions and the order frozen while reviewing the batch.
  const items = useMemo(() => targets.map(listingTarget), [targets])
  const request: BatchMarkupRequest = reset
    ? { action, items }
    : { action, items, markup_percent: debounced }
  const preview = useQuery({
    queryKey: ['model-listing-batch-preview', request],
    queryFn: () => previewBatchMarkup(request),
    enabled: settled,
    retry: false,
    refetchOnWindowFocus: false,
    meta: { errorToast: false },
  })
  const update = useUpdateListing()
  const rows =
    settled && preview.isSuccess && !preview.isFetching
      ? preview.data
      : undefined
  const ready =
    rows &&
    rows.length === targets.length &&
    rows.every(
      (row, index) =>
        row.channel_id === targets[index].channel_id &&
        row.model_name === targets[index].model_name &&
        row.priced &&
        row.selling_expr
    )
  const failed = settled && (preview.isError || (rows && !ready))
  return (
    <ConfirmDialog
      open
      className='data-[size=default]:max-w-full data-[size=default]:sm:max-w-5xl'
      title={reset ? t('Use channel markup') : t('Batch markup')}
      desc={
        <div className='space-y-1'>
          <p>
            {reset
              ? t('Each listing will follow its own channel markup.')
              : t(
                  'The same percentage applies to each cost. Matching percentages follow the channel markup.'
                )}
          </p>
          {skipped > 0 && (
            <p>
              {t('Already following the channel markup ({{count}} skipped)', {
                count: formatNumber(skipped, locale),
              })}
            </p>
          )}
          {targets.some((row) => row.custom_price) && (
            <p className='text-warning'>
              {t('This will replace the fixed selling price.')}
            </p>
          )}
        </div>
      }
      onOpenChange={(open) => {
        if (!open && !update.isPending) onClose()
      }}
      isLoading={update.isPending}
      disabled={!ready}
      confirmText={t('Apply to {{count}} listings', {
        count: formatNumber(targets.length, locale),
      })}
      handleConfirm={() =>
        update.mutate(request, {
          onSuccess: () => {
            toast.success(t('Models updated successfully'))
            onSuccess()
          },
        })
      }
    >
      {!reset && (
        <MarkupField
          value={draft}
          disabled={update.isPending}
          onChange={(value) => {
            update.reset()
            setDraft(value)
          }}
        />
      )}
      {ready && <BatchPricePreview targets={targets} rows={rows} />}
      {failed && (
        <p role='alert' className='text-destructive text-sm wrap-anywhere'>
          {preview.isError
            ? getServerErrorMessage(preview.error)
            : t('Preview unavailable')}
        </p>
      )}
      {valid && !failed && !ready && (
        <p role='status' className='text-muted-foreground text-sm'>
          {t('Loading...')}
        </p>
      )}
      {update.isError && (
        <p role='alert' className='text-destructive text-sm wrap-anywhere'>
          {getServerErrorMessage(update.error)}
        </p>
      )}
    </ConfirmDialog>
  )
}

function BatchPricePreview({
  targets,
  rows,
}: {
  targets: ModelListing[]
  rows: ModelListing[]
}) {
  const { t } = useTranslation()
  const columns = useMemo<ColumnDef<ModelListing>[]>(
    () => [
      {
        id: 'model',
        header: t('Model'),
        meta: { mobileTitle: true },
        size: 195,
        cell: ({ row: { original: listing } }) => (
          <div className='min-w-0 space-y-1 wrap-anywhere whitespace-normal'>
            <div className='font-mono'>{listing.model_name}</div>
            <div className='text-muted-foreground text-xs'>
              {listing.channel_name} #{listing.channel_id}
            </div>
          </div>
        ),
      },
      {
        id: 'cost',
        header: t('Upstream quote'),
        size: 200,
        cell: ({ row: { original: listing } }) => (
          <ListingPrice
            listing={listing}
            expression={listing.cost_expr}
            detail
          />
        ),
      },
      {
        id: 'original',
        header: t('Current Price'),
        size: 220,
        cell: ({ row }) => {
          const listing = targets[row.index]
          return (
            <div className='space-y-1'>
              <ListingPrice
                listing={listing}
                expression={listing.selling_expr}
                detail
              />
              {listing.custom_price ? (
                <p className='text-warning text-xs whitespace-normal'>
                  {t('Fixed selling price')}
                </p>
              ) : (
                <MarkupLabel listing={listing} />
              )}
            </div>
          )
        },
      },
      {
        id: 'updated',
        header: t('Updated price'),
        size: 220,
        cell: ({ row: { original: listing } }) => (
          <div className='space-y-1'>
            <ListingPrice
              listing={listing}
              expression={listing.selling_expr}
              detail
            />
            <MarkupLabel listing={listing} />
          </div>
        ),
      },
    ],
    [t, targets]
  )
  const { table } = useDataTable({
    data: rows,
    columns,
    enableRowSelection: false,
    enableSorting: false,
  })
  return (
    <div className='max-h-[48dvh] min-w-0 overflow-y-auto'>
      <DataTablePage
        table={table}
        columns={columns}
        fixedHeight={false}
        applyHeaderSize
        showPagination={table.getPageCount() > 1}
        compactPagination
        paginationInFooter={false}
      />
    </div>
  )
}
