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
import { Inbox, TriangleAlert } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

interface PanelWrapperProps {
  title: ReactNode
  description?: ReactNode
  loading?: boolean
  error?: boolean
  empty?: boolean
  emptyMessage?: string
  contentClassName?: string
  headerActions?: ReactNode
  children?: ReactNode
}

export function PanelWrapper(props: PanelWrapperProps) {
  const { t } = useTranslation()
  const titleId = useId()
  let content: ReactNode = props.children
  if (props.loading) {
    content = (
      <div role='status' className='space-y-3 px-4 py-5 sm:px-5'>
        <span className='sr-only'>{t('Loading')}</span>
        <Skeleton className='h-5 w-2/3' />
        <Skeleton className='h-5 w-full' />
        <Skeleton className='h-5 w-1/2' />
      </div>
    )
  } else if (props.empty) {
    content = (
      <EmptyState
        icon={props.error ? TriangleAlert : Inbox}
        title={
          props.error
            ? t('Failed to load')
            : (props.emptyMessage ?? t('No data available'))
        }
        className='text-muted-foreground min-h-32 p-4 md:p-5'
      />
    )
  } else if (props.error) {
    content = (
      <>
        <p role='alert' className='text-destructive px-4 py-2 text-sm sm:px-5'>
          {t('Failed to load')}
        </p>
        {props.children}
      </>
    )
  }

  return (
    <section
      aria-labelledby={titleId}
      aria-busy={props.loading}
      className='bg-card flex h-full min-w-0 flex-col overflow-hidden rounded-2xl border shadow-xs'
    >
      <div className='flex items-center justify-between gap-3 border-b px-4 py-4 sm:px-5'>
        <div className='flex min-w-0 flex-col gap-1.5'>
          <h3 id={titleId} className='text-base font-semibold tracking-tight'>
            {props.title}
          </h3>
          {props.description != null && (
            <div className='text-muted-foreground text-xs leading-relaxed'>
              {props.description}
            </div>
          )}
        </div>
        {props.headerActions}
      </div>
      <div
        className={cn(
          'min-w-0 flex-1',
          props.empty && 'grid items-center',
          props.contentClassName
        )}
      >
        {content}
      </div>
    </section>
  )
}
