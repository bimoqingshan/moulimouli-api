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
import { Skeleton } from '@/components/ui/skeleton'

import { VIEW_MODES, type ViewMode } from '../constants'

export interface LoadingSkeletonProps {
  viewMode?: ViewMode
  resultsOnly?: boolean
}

export function LoadingSkeleton(props: LoadingSkeletonProps) {
  const table = props.viewMode === VIEW_MODES.TABLE
  const results = (
    <div className='flex min-w-0 flex-col gap-3'>
      {Array.from({ length: table ? 10 : 4 }, (_, index) => (
        <div key={index} className='rounded-xl border p-4'>
          <div className='flex items-center gap-4'>
            <Skeleton className='size-10 shrink-0 rounded-lg' />
            <Skeleton className='h-5 max-w-60 flex-1' />
            <Skeleton className='ml-auto h-5 w-1/4' />
          </div>
          {!table && <Skeleton className='mt-5 h-5' />}
        </div>
      ))}
    </div>
  )
  if (props.resultsOnly) return <div aria-busy='true'>{results}</div>
  return (
    <div aria-busy='true' className='flex flex-col gap-6'>
      <Skeleton className='h-12 w-64 max-w-full' />
      <Skeleton className='h-12' />
      <Skeleton className='h-9 max-w-2xl' />
      <Skeleton className='h-11 max-w-3xl' />
      <div className='grid gap-6 lg:grid-cols-[240px_minmax(0,1fr)]'>
        <Skeleton className='hidden rounded-xl lg:block' />
        <div className='flex flex-col gap-4'>
          <Skeleton className='h-9' />
          {results}
        </div>
      </div>
    </div>
  )
}
