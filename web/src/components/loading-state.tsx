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

import { MouliOrb } from '@/components/brand'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

interface LoadingStateProps {
  className?: string
  message?: string
  size?: 'sm' | 'md' | 'lg'
  inline?: boolean
}

const sizeMap = {
  sm: { inline: 'size-4', orb: 32 },
  md: { inline: 'size-6', orb: 44 },
  lg: { inline: 'size-8', orb: 56 },
} as const

export function LoadingState(props: LoadingStateProps) {
  const { t } = useTranslation()
  const size = sizeMap[props.size ?? 'md']
  const message = props.message ?? t('Loading...')

  if (props.inline) {
    return (
      <span
        role='status'
        className={cn(
          'inline-flex min-w-0 items-center gap-2',
          props.className
        )}
      >
        <Spinner
          aria-hidden='true'
          className={cn(size.inline, 'shrink-0 motion-reduce:animate-none')}
        />
        <span
          className={cn(
            'text-muted-foreground text-sm wrap-anywhere',
            props.message == null && 'sr-only'
          )}
        >
          {message}
        </span>
      </span>
    )
  }

  return (
    <div
      role='status'
      className={cn(
        'flex min-h-[200px] min-w-0 flex-col items-center justify-center gap-3 text-center',
        props.className
      )}
    >
      <MouliOrb size={size.orb} state='work' />
      <p className='text-muted-foreground text-sm wrap-anywhere'>{message}</p>
    </div>
  )
}
