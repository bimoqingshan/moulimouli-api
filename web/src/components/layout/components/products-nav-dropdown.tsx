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
import { useNavigate } from '@tanstack/react-router'
import { ArrowRight, ArrowUpRight, ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  getLocalizedProductDescription,
  getLocalizedProductName,
  type PublicProductItem,
  useProductsConfig,
} from '@/features/products/api'
import { ProductIcon } from '@/features/products/product-icon'
import { cn } from '@/lib/utils'

export function ProductsNavDropdown(props: { pathname: string }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const productsQuery = useProductsConfig()
  const isActive = props.pathname.startsWith('/products')
  const lang = i18n.resolvedLanguage || i18n.language

  const items = (productsQuery.data?.products ?? [])
    .filter(
      (item) => item.enabled && (item.route?.trim() || item.externalUrl?.trim())
    )
    .sort((a, b) => a.sortOrder - b.sortOrder)

  const handleSelect = (item: PublicProductItem) => {
    const route = item.route?.trim()
    if (route) {
      void navigate({ to: route as '/' })
      return
    }
    if (item.externalUrl) {
      window.open(item.externalUrl, '_blank', 'noopener,noreferrer')
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className={cn(
          'inline-flex shrink-0 cursor-pointer items-center gap-1 whitespace-nowrap rounded-lg px-3 py-2 text-sm font-medium transition-colors duration-150 outline-none focus-visible:ring-2 focus-visible:ring-ring/60 data-popup-open:bg-muted',
          isActive
            ? 'bg-muted text-foreground'
            : 'text-muted-foreground hover:text-foreground'
        )}
      >
        <span>{t('Products')}</span>
        <ChevronDown className='size-3.5 opacity-70' aria-hidden='true' />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align='start'
        sideOffset={10}
        className='w-[22rem] max-w-[calc(100vw-2rem)] rounded-2xl p-2'
      >
        {items.map((item) => (
          <DropdownMenuItem
            key={item.id}
            onClick={() => handleSelect(item)}
            className='flex cursor-pointer items-start gap-3 rounded-lg p-3'
          >
            <div className='bg-muted text-foreground mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-md'>
              <ProductIcon icon={item.icon} className='size-4' />
            </div>
            <div className='min-w-0 flex-1'>
              <div className='flex flex-wrap items-center gap-1.5'>
                <span className='text-sm font-semibold wrap-anywhere'>
                  {getLocalizedProductName(item, lang)}
                </span>
                {item.badge && (
                  <span className='bg-muted text-muted-foreground rounded-md px-2 py-1 text-[11px] leading-none font-medium'>
                    {t(item.badge)}
                  </span>
                )}
                {item.status === 'beta' && (
                  <span className='border-border text-muted-foreground rounded-md border px-2 py-1 text-[11px] leading-none font-medium'>
                    {t('Beta')}
                  </span>
                )}
                {item.status === 'coming-soon' && (
                  <span className='border-border text-muted-foreground rounded-md border px-2 py-1 text-[11px] leading-none font-medium'>
                    {t('Coming Soon')}
                  </span>
                )}
                {!item.route?.trim() && item.externalUrl && (
                  <ArrowUpRight
                    className='text-muted-foreground ml-auto size-3.5 shrink-0'
                    aria-hidden='true'
                  />
                )}
              </div>
              <p className='text-muted-foreground mt-1 line-clamp-2 text-xs leading-relaxed'>
                {getLocalizedProductDescription(item, lang)}
              </p>
            </div>
          </DropdownMenuItem>
        ))}
        {items.length > 0 && <DropdownMenuSeparator />}
        <DropdownMenuItem
          onClick={() => void navigate({ to: '/products' as '/' })}
          className='flex cursor-pointer items-center justify-between rounded-lg px-3 py-2.5 text-sm font-medium'
        >
          <span>{t('View all products')}</span>
          <ArrowRight className='size-3.5' aria-hidden='true' />
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
