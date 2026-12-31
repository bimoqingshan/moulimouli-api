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
import {
  flexRender,
  type ColumnDef,
  type Row,
  type Table,
} from '@tanstack/react-table'
import { ChevronDown } from 'lucide-react'
import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import {
  DataTablePage,
  DataTableToolbar,
  useDataTable,
} from '@/components/data-table'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { quoteKind, type ModelListing } from './api'

type PendingModel = {
  name: string
  channels: Row<ModelListing>[]
  quoted: number
}

const columns: ColumnDef<PendingModel>[] = [{ accessorKey: 'name' }]
const quoteOrder = { computed: 0, reference: 1, missing: 2 }

function groupPendingModels(rows: Row<ModelListing>[]) {
  const groups = new Map<string, PendingModel>()
  for (const row of rows) {
    const name = row.original.model_name
    let group = groups.get(name)
    if (!group) {
      group = { name, channels: [], quoted: 0 }
      groups.set(name, group)
    }
    group.channels.push(row)
    if (quoteKind(row.original) !== 'missing') group.quoted++
  }
  const priority = (row: Row<ModelListing>) =>
    quoteOrder[quoteKind(row.original)]
  for (const group of groups.values()) {
    group.channels.sort((a, b) => priority(a) - priority(b))
  }
  return [...groups.values()].sort(
    (a, b) => priority(a.channels[0]) - priority(b.channels[0])
  )
}

function ReviewChannel(props: { row: Row<ModelListing> }) {
  const listing = props.row.original
  return (
    <section
      aria-label={`${listing.channel_name} #${listing.channel_id}`}
      className='grid grid-cols-2 gap-3 pt-2 text-sm @3xl:grid-cols-[1fr_1.15fr_1.15fr_1.5fr] @3xl:items-center'
    >
      {props.row.getVisibleCells().map((cell) => {
        const id = cell.column.id
        if (id === 'model_name' || id === 'status') return null
        const definition = cell.column.columnDef
        return (
          <div
            key={id}
            className={cn(
              'min-w-0 space-y-1',
              (id === 'channel_name' || id === 'actions') &&
                'col-span-2 @3xl:col-span-1'
            )}
          >
            {id !== 'actions' && typeof definition.header === 'string' && (
              <p className='text-muted-foreground text-xs'>
                {definition.header}
              </p>
            )}
            {flexRender(definition.cell, cell.getContext())}
          </div>
        )
      })}
    </section>
  )
}

export function PendingReview(props: {
  table: Table<ModelListing>
  channelCounts: Map<string, { all: number; listed: number }>
  onShowChannels: (model: string) => void
  modelFilter?: ReactNode
  channelOptions: { value: string; label: string }[]
  isLoading: boolean
  isFetching: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const all = props.table.getPreFilteredRowModel().rows
  // Filter individual routes first, then paginate complete models so no channel lands on a different page.
  const rows = props.table.getFilteredRowModel().rows
  const groups = useMemo(() => groupPendingModels(rows), [rows])
  const { table } = useDataTable({
    data: groups,
    columns,
    getRowId: (group) => group.name,
    enableRowSelection: false,
    enableSorting: false,
  })

  return (
    <DataTablePage
      table={table}
      columns={columns}
      isLoading={props.isLoading}
      isFetching={props.isFetching}
      emptyTitle={t('No Models Found')}
      emptyDescription={all.length ? t('Try adjusting your search') : undefined}
      toolbar={
        <DataTableToolbar
          table={props.table}
          searchPlaceholder={t('Search models or channels...')}
          hideViewOptions
          additionalSearch={props.modelFilter}
          filters={[
            {
              columnId: 'channel_name',
              title: t('Channel'),
              options: props.channelOptions,
            },
            {
              columnId: 'cost',
              title: t('Upstream quote'),
              options: [
                { value: 'computed', label: t('Usable quote') },
                { value: 'reference', label: t('Reference only') },
                { value: 'missing', label: t('No upstream quote') },
              ],
            },
          ]}
          preActions={
            !props.isLoading && (
              <span className='text-muted-foreground text-xs tabular-nums'>
                {t('Models {{models}} · Pending entries {{entries}}', {
                  models: formatNumber(groups.length, locale),
                  entries: formatNumber(rows.length, locale),
                })}
              </span>
            )
          }
        />
      }
      enableCardView
      cardGridClassName='grid grid-cols-1 gap-2'
      renderCard={({ original: group }) => {
        const counts = props.channelCounts.get(group.name)
        const [first, ...rest] = group.channels
        return (
          <article aria-label={group.name} className='@container'>
            <Collapsible>
              <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
                <div className='flex min-w-0 items-center gap-1'>
                  <span className='font-mono text-sm font-medium wrap-anywhere'>
                    {group.name}
                  </span>
                  <CopyButton className='size-6' value={group.name} />
                </div>
                {rest.length > 0 && (
                  <CollapsibleTrigger
                    aria-label={t('Review channels for {{model}}', {
                      model: group.name,
                    })}
                    render={
                      <Button
                        size='sm'
                        variant='outline'
                        className='group h-auto min-h-7 max-w-full flex-wrap py-1 text-xs'
                      />
                    }
                  >
                    {t('Upstream quote')} {formatNumber(group.quoted, locale)}/
                    {formatNumber(group.channels.length, locale)}
                    <ChevronDown
                      aria-hidden='true'
                      className='size-3.5 group-aria-expanded:rotate-180'
                    />
                  </CollapsibleTrigger>
                )}
                {counts && counts.all > 1 && (
                  <Button
                    variant='link'
                    size='xs'
                    className='ms-auto px-0'
                    aria-label={t('Show all channels for {{model}}', {
                      model: group.name,
                    })}
                    onClick={() => props.onShowChannels(group.name)}
                  >
                    {counts.listed > 0 && (
                      <span>
                        {t('Listed')} {formatNumber(counts.listed, locale)}{' '}
                        ·{' '}
                      </span>
                    )}
                    {t('All channels')} {formatNumber(counts.all, locale)}
                  </Button>
                )}
              </div>
              <ReviewChannel row={first} />
              {rest.length > 0 && (
                <CollapsibleContent>
                  {rest.map((row) => (
                    <div className='mt-2 border-t' key={row.id}>
                      <ReviewChannel row={row} />
                    </div>
                  ))}
                </CollapsibleContent>
              )}
            </Collapsible>
          </article>
        )
      }}
    />
  )
}
