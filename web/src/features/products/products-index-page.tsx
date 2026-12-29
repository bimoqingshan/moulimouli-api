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
import { Link } from '@tanstack/react-router'
import { ArrowRight, ArrowUpRight, Boxes } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { PublicLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import {
  Card,
  CardDescription,
  CardHeader,
  CardFooter,
} from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  getLocalizedProductDescription,
  getLocalizedProductName,
  useProductsConfig,
} from '@/features/products/api'

import { ProductIcon } from './product-icon'

export function ProductsIndexPage() {
  const { t, i18n } = useTranslation()
  const productsQuery = useProductsConfig()
  const lang = i18n.resolvedLanguage || i18n.language

  const products = (productsQuery.data?.products ?? [])
    .filter((item) => item.enabled)
    .sort((a, b) => a.sortOrder - b.sortOrder)

  const statusLabel = (status: string) => {
    if (status === 'beta') return t('Beta')
    if (status === 'coming-soon') return t('Coming Soon')
    return t('Available')
  }

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto min-h-svh w-full max-w-6xl px-5 pt-28 pb-20 sm:px-8 lg:pt-36'>
        <header className='max-w-3xl'>
          <p className='flex items-center gap-2 text-sm font-medium'>
            <span className='gateway-mark' aria-hidden='true' />
            {t('MouliMouli Product Suite')}
          </p>
          <h1 className='display-heading mt-4 text-4xl text-balance sm:text-5xl lg:text-[3.5rem]'>
            {t('Products')}
          </h1>
          <p className='text-muted-foreground mt-4 text-lg leading-relaxed text-pretty'>
            {t('One account for your AI tools')}
          </p>
        </header>

        {productsQuery.isPlaceholderData && (
          <div
            role='status'
            aria-label={t('Loading...')}
            className='mt-9 grid gap-5 md:grid-cols-2'
          >
            <Skeleton className='h-72 rounded-2xl' />
            <Skeleton className='h-72 rounded-2xl' />
          </div>
        )}
        {!productsQuery.isPlaceholderData && products.length === 0 && (
          <EmptyState
            bordered
            icon={Boxes}
            title={t('No products are available yet.')}
            className='mt-9'
          />
        )}
        {!productsQuery.isPlaceholderData && products.length > 0 && (
          <div className='mt-9 grid gap-5 md:grid-cols-[repeat(auto-fit,minmax(min(100%,24rem),1fr))]'>
            {products.map((product) => {
              const route = product.route?.trim()
              const externalUrl = product.externalUrl?.trim()
              const name = getLocalizedProductName(product, lang)
              const actionStyle = buttonVariants({
                variant:
                  product.status === 'coming-soon' ? 'outline' : 'default',
                className: 'h-10 w-full gap-2 px-4 sm:w-auto',
              })
              return (
                <Card key={product.id} className='gap-6 pt-6 sm:pt-8'>
                  <CardHeader className='flex flex-1 flex-col gap-3 px-6 sm:px-8'>
                    <div className='mb-3 flex w-full flex-wrap items-center justify-between gap-3'>
                      <div className='bg-brand-accent-wash text-brand-accent-ink grid size-14 place-items-center rounded-2xl'>
                        <ProductIcon icon={product.icon} className='size-7' />
                      </div>
                      <div className='flex flex-wrap items-center gap-2'>
                        {product.badge && (
                          <Badge
                            variant='secondary'
                            className='h-auto max-w-full py-1 wrap-anywhere whitespace-normal'
                          >
                            {t(product.badge)}
                          </Badge>
                        )}
                        <Badge variant='outline' className='gap-1.5 py-1'>
                          {product.status === 'available' && (
                            <span
                              aria-hidden='true'
                              className='size-1.5 rounded-full bg-emerald-500'
                            />
                          )}
                          {statusLabel(product.status)}
                        </Badge>
                      </div>
                    </div>
                    <h2 className='text-2xl leading-snug font-semibold tracking-tight wrap-anywhere'>
                      {name}
                    </h2>
                    <CardDescription className='text-[15px] leading-7 text-pretty wrap-anywhere'>
                      {getLocalizedProductDescription(product, lang)}
                    </CardDescription>
                  </CardHeader>
                  {(route || externalUrl) && (
                    <CardFooter className='border-0 bg-transparent px-6 pt-0 pb-6 sm:px-8 sm:pb-8'>
                      {route ? (
                        <Link
                          to={route as '/'}
                          aria-label={`${t('Explore')} ${name}`}
                          className={actionStyle}
                        >
                          {t('Explore')}
                          <ArrowRight aria-hidden='true' />
                        </Link>
                      ) : (
                        <a
                          href={externalUrl}
                          aria-label={`${t('Open product')} ${name}`}
                          target='_blank'
                          rel='noopener noreferrer'
                          className={actionStyle}
                        >
                          {t('Open product')}
                          <ArrowUpRight aria-hidden='true' />
                        </a>
                      )}
                    </CardFooter>
                  )}
                </Card>
              )
            })}
          </div>
        )}
      </main>
    </PublicLayout>
  )
}
