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
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { PublicLayout } from '@/components/layout'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardDescription } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import {
  getLocalizedProductDescription,
  getLocalizedProductName,
  type PublicProductItem,
  useProductsConfig,
} from './api'
import { ProductStatusLabel } from './components/product-status'
import { ProductArtwork, ProductIcon } from './product-icon'

function ProductCard(props: { product: PublicProductItem; single: boolean }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.resolvedLanguage || i18n.language
  const product = props.product
  const name = getLocalizedProductName(product, lang)
  const route = product.route?.trim()
  const externalUrl = product.externalUrl?.trim()
  const descriptionId = useId()
  const action = route ? t('Explore') : t('Open product')
  const interactive = Boolean(route || externalUrl)
  const card = (
    <Card
      className={cn(
        '@container h-full gap-0 rounded-3xl py-0 shadow-xs',
        interactive &&
          'transition-shadow duration-300 hover:shadow-lg hover:shadow-black/5 motion-reduce:transition-none',
        props.single && 'lg:flex-row lg:items-center'
      )}
    >
      <div className={cn('overflow-hidden', props.single && 'lg:w-1/2')}>
        <ProductArtwork
          slug={product.slug}
          icon={product.icon}
          className='aspect-2/1 w-full motion-safe:transition-transform motion-safe:duration-500 motion-safe:group-hover/product:scale-[1.035] motion-safe:group-focus-visible/product:scale-[1.035]'
        />
      </div>
      <div className='flex min-w-0 flex-1 flex-col items-start p-4 @xs:p-5 @sm:p-7 @lg:p-8'>
        <div className='flex w-full flex-wrap items-center gap-x-3 gap-y-2 @sm:justify-between'>
          <h2 className='display-heading text-xl leading-tight wrap-anywhere @xs:text-[1.375rem] @sm:text-2xl @lg:text-[1.875rem]'>
            {name}
          </h2>
          <ProductStatusLabel status={product.status} />
        </div>
        <CardDescription
          id={descriptionId}
          className='mt-3 flex-1 text-[15px] leading-6 text-balance wrap-anywhere'
        >
          {getLocalizedProductDescription(product, lang)}
        </CardDescription>
        {(interactive || product.badge) && (
          <div className='mt-6 flex w-full flex-wrap items-center justify-between gap-3'>
            {interactive && (
              <span
                className={cn(
                  buttonVariants({
                    variant:
                      product.status === 'coming-soon' ? 'outline' : 'default',
                    className:
                      'h-auto min-h-11 max-w-full gap-2 rounded-xl px-3 py-2 whitespace-normal @xs:px-5',
                  })
                )}
              >
                {action}
                {route ? (
                  <ArrowRight aria-hidden='true' />
                ) : (
                  <ArrowUpRight aria-hidden='true' />
                )}
              </span>
            )}
            {product.badge && (
              <span className='text-muted-foreground inline-flex min-w-0 items-center gap-1.5 text-sm wrap-anywhere'>
                <ProductIcon icon={product.icon} className='size-4 shrink-0' />
                {t(product.badge)}
              </span>
            )}
          </div>
        )}
      </div>
    </Card>
  )

  const linkProps = {
    'aria-label': `${action} ${name}`,
    'aria-describedby': descriptionId,
    className:
      'group/product focus-visible:ring-ring/60 block h-full rounded-3xl focus-visible:ring-3',
  }
  if (route) {
    return (
      <Link to={route as '/'} {...linkProps}>
        {card}
      </Link>
    )
  }
  if (externalUrl) {
    return (
      <a
        href={externalUrl}
        target='_blank'
        rel='noopener noreferrer'
        {...linkProps}
      >
        {card}
      </a>
    )
  }
  return card
}

export function ProductsIndexPage() {
  const { t } = useTranslation()
  const productsQuery = useProductsConfig()
  const products = (productsQuery.data?.products ?? [])
    .filter((item) => item.enabled)
    .sort((a, b) => a.sortOrder - b.sortOrder)

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto w-full max-w-[1248px] px-5 pt-27 pb-20 sm:px-8 sm:pt-32 lg:pt-36'>
        <header className='mb-8 text-center sm:mb-12'>
          <h1 className='display-heading text-[clamp(1.875rem,5vw,3.5rem)] leading-[1.15] text-balance break-keep'>
            {t('MouliMouli Product Suite')}
            <span className='gateway-stop' aria-hidden='true' />
          </h1>
          <p className='text-muted-foreground mt-4 text-base text-pretty sm:text-lg'>
            {t('One account for your AI tools')}
          </p>
        </header>

        {productsQuery.isPlaceholderData && (
          <div
            role='status'
            aria-label={t('Loading...')}
            className='grid gap-6 md:grid-cols-2'
          >
            {[0, 1].map((index) => (
              <Skeleton key={index} className='rounded-3xl pb-48'>
                <div className='aspect-2/1' />
              </Skeleton>
            ))}
          </div>
        )}
        {!productsQuery.isPlaceholderData && products.length === 0 && (
          <EmptyState
            bordered
            icon={Boxes}
            title={t('No products are available yet.')}
          />
        )}
        {!productsQuery.isPlaceholderData && products.length > 0 && (
          <ul
            className={cn(
              'grid gap-6',
              products.length > 1 && 'md:grid-cols-2'
            )}
          >
            {products.map((product) => (
              <li key={product.id} className='min-w-0'>
                <ProductCard product={product} single={products.length === 1} />
              </li>
            ))}
          </ul>
        )}
      </main>
    </PublicLayout>
  )
}
