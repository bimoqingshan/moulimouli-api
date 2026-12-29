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

import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

import type { ProductStatus } from '../api'

export function ProductStatusLabel(props: { status: ProductStatus }) {
  const { t } = useTranslation()
  const labels = {
    available: t('Available'),
    beta: t('Beta'),
    'coming-soon': t('Coming Soon'),
  }

  return (
    <Badge
      variant='outline'
      className='text-muted-foreground h-auto gap-2 rounded-full px-2.5 py-1 text-xs'
    >
      <span
        aria-hidden='true'
        className={cn(
          'size-1.5 rounded-full',
          props.status === 'available' && 'bg-success ring-success/15 ring-3',
          props.status === 'beta' && 'bg-info',
          props.status === 'coming-soon' && 'bg-warning'
        )}
      />
      {labels[props.status]}
    </Badge>
  )
}
