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
import type { Table } from '@tanstack/react-table'
import {
  ChevronLeft as ChevronLeftIcon,
  ChevronRight as ChevronRightIcon,
  ChevronsLeft as DoubleArrowLeftIcon,
  ChevronsRight as DoubleArrowRightIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn, getPageNumbers } from '@/lib/utils'

type DataTablePaginationProps<TData> = {
  table: Table<TData>
  compact?: boolean
}

const PAGE_SIZE_OPTIONS = [10, 20, 30, 40, 50, 100] as const
const PAGE_SIZE_SELECT_ITEMS = PAGE_SIZE_OPTIONS.map((pageSize) => ({
  value: `${pageSize}`,
  label: pageSize,
}))

export function DataTablePagination<TData>({
  table,
  compact = false,
}: DataTablePaginationProps<TData>) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const pagination = table.getState().pagination
  const currentPage = pagination.pageIndex + 1
  const pageSize = pagination.pageSize
  const totalPages = table.getPageCount()
  const totalRows = table.getRowCount()
  const pageNumbers = getPageNumbers(currentPage, totalPages)
  const pageItems = pageNumbers.map((page, index) => ({
    page,
    key: page === '...' ? `gap-after-${pageNumbers[index - 1]}` : String(page),
  }))

  if (compact) {
    return (
      <nav
        aria-label={t('Page')}
        className='flex w-full min-w-0 flex-wrap items-center justify-between gap-2 text-sm'
      >
        <span className='text-muted-foreground min-w-0 [overflow-wrap:anywhere]'>
          {t('Total:')} {formatNumber(totalRows, locale)}
        </span>
        <div className='flex items-center gap-2'>
          <Button
            variant='outline'
            size='icon'
            className='hover:border-brand-accent/40 hover:text-brand-accent-ink size-11 rounded-xl'
            aria-label={t('Go to previous page')}
            onClick={() => table.previousPage()}
            disabled={!table.getCanPreviousPage()}
          >
            <ChevronLeftIcon />
          </Button>
          <span
            className='text-foreground font-medium tabular-nums'
            aria-live='polite'
          >
            {formatNumber(currentPage, locale)} /{' '}
            {formatNumber(Math.max(1, totalPages), locale)}
          </span>
          <Button
            variant='outline'
            size='icon'
            className='hover:border-brand-accent/40 hover:text-brand-accent-ink size-11 rounded-xl'
            aria-label={t('Go to next page')}
            onClick={() => table.nextPage()}
            disabled={!table.getCanNextPage()}
          >
            <ChevronRightIcon />
          </Button>
        </div>
      </nav>
    )
  }

  return (
    <nav aria-label={t('Page')} className='@container/pagination min-w-0'>
      <div className='flex min-w-0 flex-wrap items-center justify-end gap-x-2 gap-y-1.5 @xl/pagination:gap-x-4'>
        <div className='me-auto flex flex-wrap items-baseline gap-1.5 text-xs font-medium tabular-nums sm:text-sm'>
          <span className='text-muted-foreground'>{t('Total:')}</span>
          <span className='text-foreground tabular-nums'>
            {formatNumber(totalRows, locale)}
          </span>
        </div>

        <div className='flex shrink-0 items-center gap-1.5 @lg/pagination:gap-2'>
          <p className='text-muted-foreground hidden text-sm font-medium whitespace-nowrap @2xl/pagination:block'>
            {t('Rows per page')}
          </p>
          <Select
            items={PAGE_SIZE_SELECT_ITEMS}
            value={`${pageSize}`}
            onValueChange={(value) => {
              table.setPageSize(Number(value))
            }}
          >
            <SelectTrigger
              aria-label={t('Rows per page')}
              className='text-foreground bg-card w-[70px] rounded-xl font-medium tabular-nums data-[size=default]:h-11 sm:w-[74px] @lg/pagination:data-[size=default]:h-9'
            >
              <SelectValue placeholder={pageSize} />
            </SelectTrigger>
            <SelectContent side='top' alignItemWithTrigger={false}>
              <SelectGroup>
                {PAGE_SIZE_OPTIONS.map((pageSize) => (
                  <SelectItem key={pageSize} value={`${pageSize}`}>
                    {pageSize}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>

        <div className='flex min-w-0 shrink-0 items-center gap-1 @lg/pagination:gap-1.5 @xl/pagination:gap-2'>
          <Button
            variant='outline'
            className='text-muted-foreground hover:border-brand-accent/40 hover:text-brand-accent-ink size-11 rounded-xl p-0 @max-lg/pagination:hidden @lg/pagination:size-9'
            onClick={() => table.setPageIndex(0)}
            disabled={!table.getCanPreviousPage()}
          >
            <span className='sr-only'>{t('Go to first page')}</span>
            <DoubleArrowLeftIcon className='h-4 w-4' />
          </Button>
          <Button
            variant='outline'
            className='text-muted-foreground hover:border-brand-accent/40 hover:text-brand-accent-ink size-11 rounded-xl p-0 @lg/pagination:size-9'
            onClick={() => table.previousPage()}
            disabled={!table.getCanPreviousPage()}
          >
            <span className='sr-only'>{t('Go to previous page')}</span>
            <ChevronLeftIcon className='h-4 w-4' />
          </Button>

          <span
            aria-live='polite'
            className='px-1.5 text-sm font-medium tabular-nums @lg/pagination:hidden'
          >
            {formatNumber(currentPage, locale)} /{' '}
            {formatNumber(Math.max(1, totalPages), locale)}
          </span>
          {pageItems.map(({ page: pageNumber, key }) => (
            <div key={key} className='hidden items-center @lg/pagination:flex'>
              {pageNumber === '...' ? (
                <span className='text-muted-foreground/60 px-0.5 text-sm @lg/pagination:px-1'>
                  ...
                </span>
              ) : (
                <Button
                  aria-current={currentPage === pageNumber ? 'page' : undefined}
                  aria-label={t('Go to page {{page}}', { page: pageNumber })}
                  variant={currentPage === pageNumber ? 'default' : 'outline'}
                  className={cn(
                    'h-9 min-w-9 rounded-xl px-2.5 tabular-nums',
                    currentPage === pageNumber
                      ? 'gateway-action font-semibold'
                      : 'text-muted-foreground hover:border-brand-accent/40 hover:text-brand-accent-ink'
                  )}
                  onClick={() => table.setPageIndex((pageNumber as number) - 1)}
                >
                  {formatNumber(Number(pageNumber), locale)}
                </Button>
              )}
            </div>
          ))}

          <Button
            variant='outline'
            className='text-muted-foreground hover:border-brand-accent/40 hover:text-brand-accent-ink size-11 rounded-xl p-0 @lg/pagination:size-9'
            onClick={() => table.nextPage()}
            disabled={!table.getCanNextPage()}
          >
            <span className='sr-only'>{t('Go to next page')}</span>
            <ChevronRightIcon className='h-4 w-4' />
          </Button>
          <Button
            variant='outline'
            className='text-muted-foreground hover:border-brand-accent/40 hover:text-brand-accent-ink size-11 rounded-xl p-0 @max-lg/pagination:hidden @lg/pagination:size-9'
            onClick={() => table.setPageIndex(table.getPageCount() - 1)}
            disabled={!table.getCanNextPage()}
          >
            <span className='sr-only'>{t('Go to last page')}</span>
            <DoubleArrowRightIcon className='h-4 w-4' />
          </Button>
        </div>
      </div>
    </nav>
  )
}
