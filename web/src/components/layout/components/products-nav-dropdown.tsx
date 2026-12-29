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

import { Badge } from '@/components/ui/badge'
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
import { ProductStatusLabel } from '@/features/products/components/product-status'
import { ProductArtwork } from '@/features/products/product-icon'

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
        aria-current={isActive ? 'location' : undefined}
        className='site-nav-item group/products focus-visible:ring-ring/60 shrink-0 focus-visible:ring-2'
      >
        {t('Products')}
        <ChevronDown
          className='size-3.5 opacity-70 group-data-popup-open/products:rotate-180 motion-safe:transition-transform'
          aria-hidden='true'
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align='center'
        sideOffset={24}
        className='gateway-public bg-card w-[26rem] max-w-[calc(100vw-2rem)] rounded-2xl p-2 shadow-xl shadow-black/10 motion-reduce:animate-none'
      >
        {items.map((item) => (
          <DropdownMenuItem
            key={item.id}
            aria-current={
              item.route?.trim() === props.pathname ? 'page' : undefined
            }
            onClick={() => handleSelect(item)}
            className='aria-[current=page]:bg-muted/60 focus:bg-muted focus-visible:inset-ring-brand-accent cursor-pointer gap-3.5 rounded-xl p-3 focus-visible:inset-ring-2'
          >
            <ProductArtwork
              slug={item.slug}
              icon={item.icon}
              className='h-16 w-21 rounded-xl'
            />
            <div className='min-w-0 flex-1'>
              <div className='flex flex-wrap items-center gap-1.5'>
                <span className='text-[15px] font-semibold wrap-anywhere'>
                  {getLocalizedProductName(item, lang)}
                </span>
                {item.badge && (
                  <Badge
                    variant='secondary'
                    className='text-muted-foreground h-auto max-w-full rounded-sm px-1.5 wrap-anywhere whitespace-normal'
                  >
                    {t(item.badge)}
                  </Badge>
                )}
                {item.status !== 'available' && (
                  <ProductStatusLabel status={item.status} />
                )}
                {!item.route?.trim() && item.externalUrl && (
                  <ArrowUpRight
                    className='text-muted-foreground ml-auto'
                    aria-hidden='true'
                  />
                )}
              </div>
              <p className='text-muted-foreground mt-1 line-clamp-2 text-[13px] leading-5 text-balance wrap-anywhere'>
                {getLocalizedProductDescription(item, lang)}
              </p>
            </div>
          </DropdownMenuItem>
        ))}
        {items.length > 0 && <DropdownMenuSeparator className='mx-2 my-1' />}
        <DropdownMenuItem
          aria-current={props.pathname === '/products' ? 'page' : undefined}
          onClick={() => void navigate({ to: '/products' })}
          className='group/all focus:bg-muted focus-visible:inset-ring-brand-accent cursor-pointer justify-between rounded-xl px-3 py-2.5 text-sm font-medium focus-visible:inset-ring-2'
        >
          {t('View all products')}
          <ArrowRight
            className='motion-safe:transition-transform motion-safe:group-focus/all:translate-x-0.5'
            aria-hidden='true'
          />
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
