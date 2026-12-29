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

import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { formatNumber } from '@/lib/format'

import { formatCreemPrice } from '../lib/format'
import type { CreemProduct } from '../types'

interface CreemProductsSectionProps {
  products: CreemProduct[]
  onProductSelect: (product: CreemProduct) => void
  loading?: boolean
}

export function CreemProductsSection({
  products,
  onProductSelect,
  loading,
}: CreemProductsSectionProps) {
  const { t } = useTranslation()

  if (loading) {
    return (
      <div className='grid grid-cols-[repeat(auto-fit,minmax(min(100%,9rem),1fr))] gap-2'>
        {['first', 'second', 'third'].map((id) => (
          <Skeleton key={id} className='h-24 rounded-lg' />
        ))}
      </div>
    )
  }

  if (!Array.isArray(products) || products.length === 0) {
    return null
  }

  return (
    <div className='grid grid-cols-[repeat(auto-fit,minmax(min(100%,9rem),1fr))] gap-2'>
      {products.map((product) => (
        <Button
          key={product.productId}
          variant='outline'
          aria-haspopup='dialog'
          className='hover:border-brand-accent/60 hover:bg-brand-accent-wash/40 h-auto min-w-0 flex-col items-start justify-start gap-2 rounded-2xl p-4 text-left wrap-anywhere whitespace-normal hover:shadow-xs motion-safe:hover:-translate-y-0.5'
          onClick={() => onProductSelect(product)}
        >
          <span className='text-sm font-semibold'>{product.name}</span>
          <span className='text-muted-foreground text-xs'>
            {t('Quota')}: {formatNumber(product.quota)}
          </span>
          <span className='text-brand-accent-ink console-page-title mt-auto text-xl tabular-nums'>
            {formatCreemPrice(product.price, product.currency)}
          </span>
        </Button>
      ))}
    </div>
  )
}
