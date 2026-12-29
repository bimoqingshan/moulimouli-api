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
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { VIEW_MODES, type ViewMode } from '../constants'

export interface LoadingSkeletonProps {
  viewMode?: ViewMode
  resultsOnly?: boolean
}

export function LoadingSkeleton(props: LoadingSkeletonProps) {
  const { t } = useTranslation()
  const table = props.viewMode === VIEW_MODES.TABLE
  const results = (
    <div
      className={cn(
        'flex min-w-0 flex-col',
        table ? 'divide-y rounded-2xl border' : 'gap-3'
      )}
    >
      {Array.from({ length: table ? 10 : 4 }, (_, index) => (
        <div
          key={index}
          className={table ? 'px-4 py-3' : 'rounded-2xl border p-4'}
        >
          <div className='flex items-center gap-4'>
            <Skeleton
              className={table ? 'size-8 rounded-lg' : 'size-11 rounded-xl'}
            />
            <div className='min-w-0 flex-1 space-y-2'>
              <Skeleton className='h-4 max-w-60' />
              {!table && <Skeleton className='h-3 max-w-36' />}
            </div>
            <Skeleton className='ml-auto h-5 w-1/4' />
          </div>
          {!table && (
            <div className='mt-4 flex justify-between gap-3 border-t pt-3'>
              <Skeleton className='h-6 w-20' />
              <Skeleton className='h-6 w-28' />
            </div>
          )}
        </div>
      ))}
    </div>
  )
  return (
    <div
      role='status'
      aria-busy='true'
      className='flex min-w-0 flex-col gap-3 motion-reduce:**:data-[slot=skeleton]:animate-none sm:gap-5'
    >
      <span className='sr-only'>{t('Loading')}</span>
      {props.resultsOnly ? (
        results
      ) : (
        <>
          <div className='flex flex-wrap items-center gap-2 sm:gap-4'>
            <Skeleton className='size-13 shrink-0 rounded-2xl sm:size-21 lg:size-24 xl:size-26' />
            <div className='flex-1 space-y-3'>
              <Skeleton className='h-7 max-w-64 sm:h-9' />
              <Skeleton className='h-4 max-w-80' />
            </div>
            <Skeleton className='h-9 w-28 rounded-xl sm:h-10 sm:w-56' />
          </div>
          <Skeleton className='h-11 rounded-2xl sm:h-14' />
          <Skeleton className='h-9 max-w-2xl rounded-xl' />
          <Skeleton className='h-11 max-w-3xl rounded-xl' />
          <div className='grid min-w-0 gap-5 lg:grid-cols-[240px_minmax(0,1fr)] xl:gap-6'>
            <Skeleton className='hidden rounded-2xl lg:block' />
            <div className='flex min-w-0 flex-col gap-3 sm:gap-4'>
              <Skeleton className='h-9 rounded-xl' />
              {results}
            </div>
          </div>
        </>
      )}
    </div>
  )
}
