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
  CheckCircle2,
  Clapperboard,
  Film,
  Layers,
  ShieldCheck,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { PublicLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  buildProductSsoLaunchUrl,
  getLocalizedProductDescription,
  getLocalizedProductName,
  useProductsConfig,
} from '@/features/products/api'
import { useAuthStore } from '@/stores/auth-store'

import { ProductHeroPreview } from './components/product-hero-preview'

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

  let statusLabel = t('Coming Soon')
  if (status === 'available') {
    statusLabel = t('Available')
  } else if (status === 'beta') {
    statusLabel = t('Beta')
  }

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

  let primaryAction = (
    <Button
      render={<Link to='/sign-in' search={{ redirect: '/products/aigc' }} />}
    >
      {t('Sign In')}
    </Button>
  )
  let secondaryAction: React.ReactNode = null

  if (launchUrl) {
    primaryAction = (
      <Button
        render={
          <a href={launchUrl} target='_blank' rel='noopener noreferrer' />
        }
      >
        <span>{t('Launch MouliMouli AIGC')}</span>
        <ArrowUpRight className='ml-1.5 size-4' aria-hidden='true' />
      </Button>
    )
    secondaryAction = user ? (
      <Button variant='outline' render={<Link to='/wallet' />}>
        {t('Manage Subscription & Balance')}
      </Button>
    ) : (
      <Button
        variant='outline'
        render={<Link to='/sign-in' search={{ redirect: '/products/aigc' }} />}
      >
        {t('Sign In')}
      </Button>
    )
  } else if (user) {
    primaryAction = (
      <Button render={<Link to='/wallet' />}>
        {t('Manage Subscription & Balance')}
      </Button>
    )
  }

  return (
    <PublicLayout>
      <div className='mx-auto w-full max-w-[1320px] px-4 pt-12 pb-20 sm:px-6 lg:px-8 lg:pt-16'>
        <section className='orbis-dot-grid border-border/80 bg-card relative grid overflow-hidden rounded-[28px] border lg:min-h-[440px] lg:grid-cols-[1fr_0.9fr]'>
          <div className='relative z-10 flex flex-col justify-center px-7 py-10 sm:px-12 lg:px-14 lg:py-14'>
            <div className='flex items-center gap-2'>
              <span className='border-border/80 bg-secondary/75 text-muted-foreground inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium'>
                <Sparkles className='size-3.5' aria-hidden='true' />
                {t('MouliMouli Product Suite')}
              </span>
              <Badge variant={status === 'available' ? 'default' : 'outline'}>
                {statusLabel}
              </Badge>
            </div>
            <h1 className='display-heading mt-5 text-4xl font-semibold tracking-tight sm:text-5xl lg:text-6xl'>
              {title}
            </h1>
            <p className='text-muted-foreground mt-4 max-w-xl text-base leading-relaxed sm:text-lg'>
              {description}
            </p>
            <div className='mt-6 flex flex-wrap items-center gap-3'>
              {primaryAction}
              {secondaryAction}
              <Button variant='outline' render={<Link to='/pricing' />}>
                {t('Browse Model Square')}
              </Button>
              <Button variant='ghost' render={<Link to={'/products' as '/'} />}>
                {t('View all products')}
              </Button>
            </div>
          </div>
          <ProductHeroPreview
            icon={<Sparkles className='size-4' aria-hidden='true' />}
            title={title}
            statusLabel={statusLabel}
            sectionLabel={t('Infinite creative canvas')}
            sectionIcon={
              <Layers className='text-primary size-4' aria-hidden='true' />
            }
            items={[t('Storyboard'), t('Canvas'), t('Image'), t('Video')]}
            footerLabel={t('Unified MouliMouli account and models')}
          />
        </section>

        <div className='mt-12 grid gap-4 sm:grid-cols-2'>
          {capabilities.map((item) => {
            const Icon = item.icon
            return (
              <div
                key={item.title}
                className='border-border bg-card rounded-2xl border p-6 text-left'
              >
                <div className='bg-muted text-foreground mb-4 flex size-10 items-center justify-center rounded-xl'>
                  <Icon className='size-5' aria-hidden='true' />
                </div>
                <h2 className='text-base font-medium'>{item.title}</h2>
                <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
                  {item.description}
                </p>
              </div>
            )
          })}
        </div>

        <section className='border-border bg-card mt-8 rounded-2xl border p-6'>
          <h2 className='text-base font-medium'>{t('Key highlights')}</h2>
          <ul className='mt-4 grid gap-2.5 sm:grid-cols-2'>
            {highlights.map((item) => (
              <li
                key={item}
                className='text-muted-foreground flex items-start gap-2 text-sm'
              >
                <CheckCircle2
                  className='text-foreground mt-0.5 size-4 shrink-0'
                  aria-hidden='true'
                />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </section>

        {externalUrl && (
          <div className='border-border bg-muted/40 mt-12 rounded-2xl border p-6'>
            <h2 className='text-base font-medium'>
              {t('Workspace Entry & SSO')}
            </h2>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t(
                'Launching from this page automatically starts MouliMouli OIDC sign-in authorization when you are not yet signed in on AIGC.'
              )}
            </p>
            <div className='mt-4 flex flex-wrap items-center gap-2'>
              <code className='bg-background border-border min-w-0 flex-1 overflow-x-auto rounded-lg border px-4 py-2.5 text-sm'>
                {externalUrl}
              </code>
              <CopyButton
                value={externalUrl}
                variant='outline'
                size='default'
                tooltip={t('Copy')}
                successTooltip={t('Copied')}
              >
                {t('Copy')}
              </CopyButton>
            </div>
            {user && (
              <div className='mt-3'>
                <Link
                  to='/wallet'
                  className='text-muted-foreground hover:text-foreground inline-flex items-center text-xs underline underline-offset-4'
                >
                  {t('Transfer credits to MouliMouli AIGC in Wallet')}
                </Link>
              </div>
            )}
          </div>
        )}
      </div>
    </PublicLayout>
  )
}
