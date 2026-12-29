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
import type { ReactElement } from 'react'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'

type RankingHistoryProps = {
  description: string
  ready: boolean
  series: { name: string }[]
  colours: Record<string, string>
  kind: 'models' | 'vendors'
  children: ReactElement | null
}

export function RankingHistory(props: RankingHistoryProps) {
  const { t } = useTranslation()
  if (!props.children) {
    return (
      <p className='text-muted-foreground px-4 pb-5 text-sm sm:px-6'>
        {t('No history data available')}
      </p>
    )
  }

  const models = props.kind === 'models'
  const fallback = models ? t('Other models') : t('Other')
  return (
    <div className='min-w-0 px-3 pb-4 sm:px-6 sm:pb-6'>
      <div
        className='h-48 min-w-0 sm:h-60'
        role='img'
        aria-label={props.description}
        aria-busy={!props.ready}
      >
        {props.ready ? (
          props.children
        ) : (
          <Skeleton className='size-full rounded-xl' />
        )}
      </div>
      <ul
        aria-label={models ? t('Models') : t('Vendors')}
        className='hover-scrollbar mt-3 flex gap-x-4 gap-y-2 overflow-x-auto px-1 pb-1 text-xs sm:flex-wrap'
      >
        {props.series.map(({ name }) => (
          <li
            key={name}
            className='text-muted-foreground inline-flex max-w-full shrink-0 items-center gap-1.5 wrap-anywhere'
          >
            <span
              aria-hidden='true'
              className='size-2.5 shrink-0 rounded-xs'
              style={{ backgroundColor: props.colours[name] }}
            />
            {name === 'Others' ? fallback : name}
          </li>
        ))}
      </ul>
    </div>
  )
}
