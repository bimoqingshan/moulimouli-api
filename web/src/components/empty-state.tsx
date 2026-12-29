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
import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import emptyIllustration from '@/assets/scenes/empty-cutout.webp'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { cn } from '@/lib/utils'

interface EmptyStateProps {
  illustration?: string
  icon?: LucideIcon
  iconElement?: ReactNode
  title?: string
  description?: string
  action?: ReactNode
  className?: string
  bordered?: boolean
}

export function EmptyState(props: EmptyStateProps) {
  const { t } = useTranslation()
  const Icon = props.icon
  const icon = props.iconElement ?? (Icon && <Icon className='size-6' />)

  return (
    <Empty
      className={cn(
        'min-h-[300px] motion-safe:animate-in motion-safe:fade-in motion-safe:duration-150',
        props.bordered && 'bg-card rounded-2xl border border-solid',
        props.className
      )}
    >
      <EmptyHeader className='w-full'>
        {icon ? (
          <EmptyMedia variant='icon' aria-hidden='true' className='rounded-2xl'>
            {icon}
          </EmptyMedia>
        ) : (
          <img
            src={props.illustration ?? emptyIllustration}
            alt=''
            width={96}
            height={96}
            loading='lazy'
            className='mb-2 size-24 max-w-full object-contain dark:brightness-90'
          />
        )}
        <EmptyTitle className='wrap-anywhere'>
          {props.title ?? t('No Data')}
        </EmptyTitle>
        {props.description != null && (
          <EmptyDescription className='wrap-anywhere'>
            {props.description}
          </EmptyDescription>
        )}
      </EmptyHeader>
      {props.action != null && <EmptyContent>{props.action}</EmptyContent>}
    </Empty>
  )
}
