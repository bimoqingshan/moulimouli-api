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
      <div className='mx-auto w-full max-w-5xl px-6 py-16 lg:py-24'>
        <div className='space-y-4 text-center'>
          <span className='bg-muted text-muted-foreground inline-flex items-center rounded-full px-3 py-1 text-xs font-medium'>
            {t('MouliMouli Product Suite')}
          </span>
          <h1 className='text-4xl font-semibold tracking-tight sm:text-5xl'>
            {t('Products')}
          </h1>
          <p className='text-muted-foreground mx-auto max-w-2xl text-base leading-relaxed'>
            {t(
              'Explore desktop clients, unified AI gateways, and hosted capabilities powered by one account.'
            )}
          </p>
        </div>

        <div className='mt-12 grid gap-6 sm:grid-cols-2'>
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
              <Card key={product.id} className='flex flex-col'>
                <CardHeader>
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
                <CardContent className='flex-1' />
                <CardFooter>{footerAction}</CardFooter>
              </Card>
            )
          })}
        </div>
      </div>
    </PublicLayout>
  )
}
