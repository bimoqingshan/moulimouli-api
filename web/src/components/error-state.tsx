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
import { AlertTriangle, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { cn } from '@/lib/utils'

interface ErrorStateProps {
  icon?: LucideIcon
  title?: string
  description?: string
  onRetry?: () => void
  action?: ReactNode
  className?: string
}

export function ErrorState(props: ErrorStateProps) {
  const { t } = useTranslation()
  const Icon = props.icon ?? AlertTriangle

  return (
    <Empty
      className={cn(
        'min-h-[300px] motion-safe:animate-in motion-safe:fade-in motion-safe:duration-150',
        props.className
      )}
    >
      <EmptyHeader role='alert' className='max-w-full min-w-0 sm:max-w-sm'>
        <EmptyMedia
          variant='icon'
          className='bg-destructive/10 text-destructive size-12 rounded-2xl'
          aria-hidden='true'
        >
          <Icon className='size-6' />
        </EmptyMedia>
        <EmptyTitle className='wrap-anywhere'>
          {props.title ?? t('Oops! Something went wrong')}
        </EmptyTitle>
        {props.description != null && (
          <EmptyDescription className='wrap-anywhere'>
            {props.description}
          </EmptyDescription>
        )}
      </EmptyHeader>
      {(props.onRetry != null || props.action != null) && (
        <EmptyContent>
          {props.onRetry != null && (
            <Button
              variant='outline'
              className='min-h-10 rounded-xl px-5'
              onClick={props.onRetry}
            >
              {t('Retry')}
            </Button>
          )}
          {props.action}
        </EmptyContent>
      )}
    </Empty>
  )
}
