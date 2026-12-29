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
import { Inbox, RotateCw, TriangleAlert, type LucideIcon } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

interface PanelWrapperProps {
  title: string
  icon: LucideIcon
  tone: IconBadgeTone
  description?: ReactNode
  loading?: boolean
  error?: boolean
  empty?: boolean
  emptyMessage?: string
  emptyIllustration?: string
  onRefresh?: () => void
  refreshing?: boolean
  children?: ReactNode
}

export function PanelWrapper(props: PanelWrapperProps) {
  const { t } = useTranslation()
  const titleId = useId()
  const Icon = props.icon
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
    const emptyIcon = props.emptyIllustration ? undefined : Inbox
    content = (
      <EmptyState
        icon={props.error ? TriangleAlert : emptyIcon}
        illustration={props.emptyIllustration}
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
      className='bg-card flex h-full min-w-0 flex-col overflow-hidden rounded-2xl border shadow-xs @xl:rounded-3xl'
    >
      <div className='border-border/65 flex items-center gap-3 border-b p-4 sm:px-5'>
        <IconBadge tone={props.tone} size='title' className='rounded-xl'>
          <Icon />
        </IconBadge>
        <div className='flex min-w-0 flex-1 flex-col gap-0.5'>
          <h2
            id={titleId}
            className='text-base font-semibold tracking-tight wrap-anywhere'
          >
            {props.title}
          </h2>
          {props.description != null && (
            <div className='text-muted-foreground text-xs leading-relaxed wrap-anywhere'>
              {props.description}
            </div>
          )}
        </div>
        {props.onRefresh && (
          <Button
            variant='outline'
            size='icon-lg'
            className='text-muted-foreground hover:text-brand-accent-ink rounded-xl'
            onClick={props.onRefresh}
            disabled={props.refreshing}
            aria-label={t('Refresh')}
            title={t('Refresh')}
          >
            <RotateCw
              aria-hidden
              className={cn(props.refreshing && 'motion-safe:animate-spin')}
            />
          </Button>
        )}
      </div>
      <div
        role={props.error && props.empty ? 'alert' : undefined}
        className={cn('min-w-0 flex-1', props.empty && 'grid items-center')}
      >
        {content}
      </div>
    </section>
  )
}
