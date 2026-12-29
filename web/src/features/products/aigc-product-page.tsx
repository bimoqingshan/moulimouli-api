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
import {
  ArrowUpRight,
  Clapperboard,
  Film,
  Layers,
  ShieldCheck,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { authModalLink } from '@/features/auth/lib/auth-modal-link'
import {
  buildProductSsoLaunchUrl,
  getLocalizedProductDescription,
  getLocalizedProductName,
  useProductsConfig,
} from '@/features/products/api'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { ProductHeroPreview } from './components/product-hero-preview'
import { ProductInformation } from './components/product-information'

export function AigcProductPage() {
  const { t, i18n } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const productsQuery = useProductsConfig()
  const lang = i18n.resolvedLanguage || i18n.language

  const aigcProduct = (productsQuery.data?.products ?? []).find(
    (item) => item.id === 'moulimouli-aigc' || item.slug === 'aigc'
  )

  const title = aigcProduct
    ? getLocalizedProductName(aigcProduct, lang)
    : t('MouliMouli AIGC')

  const description = aigcProduct
    ? getLocalizedProductDescription(aigcProduct, lang)
    : t('AI storyboard, video, image, and infinite canvas creative studio')

  const status = aigcProduct?.status ?? 'coming-soon'
  const externalUrl = aigcProduct?.externalUrl?.trim() ?? ''
  const launchUrl = externalUrl ? buildProductSsoLaunchUrl(externalUrl) : ''
  const isLive = Boolean(launchUrl) || status !== 'coming-soon'

  const capabilities = [
    {
      icon: Clapperboard,
      title: t('Short-drama storyboard pipeline'),
      description: t(
        'Turn scripts and novels into structured episodes, locked character sheets, storyboards, and coherent video clips.'
      ),
    },
    {
      icon: Layers,
      title: t('Infinite creative canvas'),
      description: t(
        'Connect image, video, text, audio, and 3D world-engine nodes with an AI canvas agent in one workspace.'
      ),
    },
    {
      icon: Film,
      title: t('Image and video studio'),
      description: t(
        'Generate visual assets with reusable production templates, reference media, and unified task history.'
      ),
    },
    {
      icon: ShieldCheck,
      title: t('Unified MouliMouli account and models'),
      description: isLive
        ? t(
            'Sign in with MouliMouli OIDC SSO and transfer credits one-way from your main wallet to your AIGC workspace.'
          )
        : t(
            'Planned integration with MouliMouli subscriptions, wallet balance, and multi-protocol media model channels.'
          ),
    },
  ]

  const highlights = [
    t('Automatic MouliMouli OIDC SSO authorization when launching'),
    t('One-way main wallet credit transfer to your bound AIGC account'),
    t('Multi-modal image, video, and storyboard production studio'),
    t('Unified MouliMouli account identity across desktop and web'),
  ]

  const accountStyle = cn(
    buttonVariants({ variant: launchUrl ? 'outline' : 'default' })
  )

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto w-full max-w-[1248px] px-5 pt-20 pb-24 sm:px-8 sm:pt-28 lg:pt-32'>
        <ProductHeroPreview
          slug='aigc'
          title={title}
          description={description}
          status={status}
        >
          {launchUrl && (
            <Button
              render={
                <a href={launchUrl} target='_blank' rel='noopener noreferrer' />
              }
            >
              {t('Launch MouliMouli AIGC')}
              <ArrowUpRight data-icon='inline-end' aria-hidden='true' />
            </Button>
          )}
          {user ? (
            <Link to='/wallet' className={accountStyle}>
              {t('Manage Subscription & Balance')}
            </Link>
          ) : (
            <Link
              {...authModalLink('sign-in', '/products/aigc')}
              className={accountStyle}
            >
              {t('Sign In')}
            </Link>
          )}
        </ProductHeroPreview>
        <ProductInformation
          slug='aigc'
          features={capabilities}
          highlights={highlights}
          endpoint={
            externalUrl
              ? {
                  title: t('Workspace Entry & SSO'),
                  description: t(
                    'Launching from this page automatically starts MouliMouli OIDC sign-in authorization when you are not yet signed in on AIGC.'
                  ),
                  url: externalUrl,
                  extra: user && (
                    <Link
                      to='/wallet'
                      className='text-muted-foreground hover:text-foreground mt-3 inline-flex items-center text-sm underline underline-offset-4'
                    >
                      {t('Transfer credits to MouliMouli AIGC in Wallet')}
                    </Link>
                  ),
                }
              : undefined
          }
        />
      </main>
    </PublicLayout>
  )
}
