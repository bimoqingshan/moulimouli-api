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
import { ArrowRight, ArrowUpRight, Cpu, Monitor, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { MouliDynamicLogo } from '@/components/brand'
import { PublicLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  getLocalizedProductDescription,
  getLocalizedProductName,
  useProductsConfig,
} from '@/features/products/api'

function ProductGlyph(props: { icon: string }) {
  if (props.icon === 'desktop') return <Monitor className='size-5' />
  if (props.icon === 'aigc') return <Sparkles className='size-5' />
  return <Cpu className='size-5' />
}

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
    <PublicLayout>
      <div className='mx-auto w-full max-w-[1320px] px-4 pt-14 pb-20 sm:px-6 lg:px-8 lg:pt-20'>
        <section className='orbis-dot-grid border-border/80 bg-card relative overflow-hidden rounded-[28px] border px-7 py-12 sm:px-12 lg:px-16 lg:py-16'>
          <div className='pointer-events-none absolute -top-32 -right-24 size-96 rounded-full bg-[var(--brand-accent)]/12 blur-3xl' />
          <div className='relative max-w-3xl'>
            <div className='mb-6'>
              <MouliDynamicLogo variant='lockup' brandName='MouliMouli' />
            </div>
            <span className='border-border/80 bg-secondary/75 text-muted-foreground inline-flex items-center rounded-full border px-3 py-1 text-xs font-medium'>
              {t('MouliMouli Product Suite')}
            </span>
            <h1 className='display-heading mt-5 text-4xl font-semibold tracking-tight sm:text-6xl'>
              {t('Products')}
            </h1>
            <p className='text-muted-foreground mt-4 max-w-2xl text-base leading-relaxed sm:text-lg'>
              {t(
                'Explore desktop clients, unified AI gateways, and hosted capabilities powered by one account.'
              )}
            </p>
            <div className='text-muted-foreground mt-8 flex flex-wrap items-center gap-x-6 gap-y-2 text-sm'>
              <span className='inline-flex items-center gap-2'>
                <Monitor className='size-4' aria-hidden='true' />
                {t('Desktop')}
              </span>
              <span className='inline-flex items-center gap-2'>
                <Sparkles className='size-4' aria-hidden='true' />
                {t('AIGC')}
              </span>
            </div>
          </div>
        </section>

        <div className='mt-8 grid gap-5 lg:grid-cols-2'>
          {products.map((product) => {
            const route = product.route?.trim()
            let footerAction: React.ReactNode = null
            if (route) {
              footerAction = (
                <Button
                  className='w-full justify-between'
                  render={<Link to={route as '/'} />}
                >
                  <span>{t('Explore')}</span>
                  <ArrowRight className='size-4' aria-hidden='true' />
                </Button>
              )
            } else if (product.externalUrl) {
              footerAction = (
                <Button
                  className='w-full justify-between'
                  render={
                    <a
                      href={product.externalUrl}
                      target='_blank'
                      rel='noopener noreferrer'
                    />
                  }
                >
                  <span>{t('Open product')}</span>
                  <ArrowUpRight className='size-4' aria-hidden='true' />
                </Button>
              )
            }

            return (
              <Card
                key={product.id}
                className='group flex flex-col overflow-hidden rounded-3xl'
              >
                <div className='from-muted/80 via-muted/30 to-primary/10 relative min-h-48 overflow-hidden bg-gradient-to-br p-6'>
                  <div className='border-border bg-background/90 absolute inset-x-6 top-6 bottom-0 overflow-hidden rounded-t-2xl border shadow-lg transition-transform duration-300 group-hover:-translate-y-1'>
                    <div className='border-border flex h-9 items-center gap-1.5 border-b px-3'>
                      <span className='bg-muted-foreground/30 size-2 rounded-full' />
                      <span className='bg-muted-foreground/30 size-2 rounded-full' />
                      <span className='bg-muted-foreground/30 size-2 rounded-full' />
                      <span className='bg-muted ml-3 h-2 w-24 rounded-full' />
                    </div>
                    <div className='flex h-[calc(100%-2.25rem)] items-center justify-center gap-3'>
                      <div className='bg-[var(--brand-accent)]/12 text-[var(--brand-accent-ink)] flex size-12 items-center justify-center rounded-2xl'>
                        <ProductGlyph icon={product.icon} />
                      </div>
                      <div className='space-y-2'>
                        <div className='bg-foreground/80 h-2.5 w-32 rounded-full' />
                        <div className='bg-muted-foreground/25 h-2 w-48 max-w-[40vw] rounded-full' />
                      </div>
                    </div>
                  </div>
                  <div className='absolute top-9 right-9 flex gap-1.5'>
                    {product.badge && (
                      <Badge variant='secondary'>{t(product.badge)}</Badge>
                    )}
                  </div>
                </div>
                <CardHeader className='pb-3'>
                  <div className='flex items-start justify-between gap-3'>
                    <div className='bg-muted flex size-10 items-center justify-center rounded-xl'>
                      <ProductGlyph icon={product.icon} />
                    </div>
                    <div className='flex items-center gap-1.5'>
                      {product.badge && (
                        <Badge variant='secondary'>{t(product.badge)}</Badge>
                      )}
                      <Badge
                        variant={
                          product.status === 'available' ? 'default' : 'outline'
                        }
                      >
                        {statusLabel(product.status)}
                      </Badge>
                    </div>
                  </div>
                  <CardTitle className='mt-3 text-xl'>
                    {getLocalizedProductName(product, lang)}
                  </CardTitle>
                  <CardDescription className='leading-relaxed'>
                    {getLocalizedProductDescription(product, lang)}
                  </CardDescription>
                </CardHeader>
                <CardContent className='flex-1 pt-0'>
                  <div className='text-muted-foreground flex items-center gap-2 text-xs'>
                    <span className='bg-primary size-1.5 rounded-full' />
                    {statusLabel(product.status)}
                  </div>
                </CardContent>
                <CardFooter className='pt-2'>{footerAction}</CardFooter>
              </Card>
            )
          })}
        </div>
      </div>
    </PublicLayout>
  )
}
