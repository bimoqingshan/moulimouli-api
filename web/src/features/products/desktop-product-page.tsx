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
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Layers, Monitor, ShieldCheck, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { PublicLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { authModalLink } from '@/features/auth/lib/auth-modal-link'
import {
  getLocalizedProductName,
  isChineseLanguage,
  useProductsConfig,
} from '@/features/products/api'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { DesktopDownloads } from './components/desktop-downloads'
import { ProductHeroPreview } from './components/product-hero-preview'
import { ProductInformation } from './components/product-information'

interface SyncedModelsEnvelope {
  code: number
  data?: {
    providers?: Record<
      string,
      {
        displayName?: string
        models?: Array<{ id: string; name?: string; api?: string }>
      }
    >
  }
}

export function DesktopProductPage() {
  const { t, i18n } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const accessToken = useAuthStore((s) => s.auth.accessToken)
  const productsQuery = useProductsConfig()
  const lang = i18n.resolvedLanguage || i18n.language
  const isZh = isChineseLanguage(lang)

  const desktopProduct = (productsQuery.data?.products ?? []).find(
    (item) => item.id === 'moulimouli-desktop' || item.slug === 'desktop'
  )
  const title = desktopProduct
    ? getLocalizedProductName(desktopProduct, lang)
    : t('MouliMouli Agent')
  const desktop = productsQuery.data?.desktop
  const origin =
    typeof window !== 'undefined'
      ? window.location.origin
      : 'http://127.0.0.1:3000'
  const apiEndpoint = `${origin}/api/v1`
  const envSnippet = `ASTRAVIA_SERVER_URL=${apiEndpoint}`

  const syncedModelsQuery = useQuery({
    queryKey: ['desktop-product', 'synced-models', user?.id],
    enabled: Boolean(user && accessToken),
    queryFn: async () => {
      const res = await api.get<SyncedModelsEnvelope>(
        '/api/v1/providers/models.json',
        { skipErrorHandler: true }
      )
      if (res.data.code !== 0 || !res.data.data?.providers) return []
      return Object.values(res.data.data.providers).flatMap(
        (provider) => provider.models ?? []
      )
    },
    staleTime: 30_000,
  })

  const tagline =
    (isZh ? desktop?.taglineZh : desktop?.tagline) ||
    t('Local-first AI agent desktop workspace for macOS, Windows, and Linux')

  const highlights = isZh
    ? (desktop?.highlightsZh ?? [])
    : (desktop?.highlights ?? [])

  const features = [
    {
      icon: Monitor,
      title: t('Cross-platform desktop app'),
      description: t(
        'Native macOS, Windows, and Linux workspace powered by one unified codebase.'
      ),
    },
    {
      icon: Layers,
      title: t('Extensible plugins and skills'),
      description: t(
        'Install curated skills, MCP connectors, plugins, and themes directly from the marketplace.'
      ),
    },
    {
      icon: ShieldCheck,
      title: t('Unified account and billing'),
      description: t(
        'Sign in with your existing account here to share wallet balance, subscriptions, and quotas.'
      ),
    },
    {
      icon: Sparkles,
      title: t('Cloud model sync'),
      description: t(
        'Automatically sync available models and protocols from this gateway without distributing raw API keys.'
      ),
    },
  ]

  const syncedModels = syncedModelsQuery.data ?? []

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto w-full max-w-[1248px] px-5 pt-20 pb-24 sm:px-8 sm:pt-28 lg:pt-32'>
        <ProductHeroPreview
          slug='desktop'
          title={title}
          description={tagline}
          status={desktopProduct?.status ?? 'available'}
        >
          {user ? (
            <Link to='/wallet' className={buttonVariants()}>
              {t('Manage Subscription & Balance')}
            </Link>
          ) : (
            <Link {...authModalLink('sign-in')} className={buttonVariants()}>
              {t('Sign In to Connect MouliMouli Agent')}
            </Link>
          )}
        </ProductHeroPreview>
        <DesktopDownloads desktop={desktop} />

        {user && syncedModels.length > 0 && (
          <section className='border-border bg-card mt-8 rounded-2xl border p-6'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div>
                <h2 className='text-base font-medium'>
                  {t('Synced Agent models')}
                </h2>
                <p className='text-muted-foreground mt-0.5 text-sm'>
                  {t(
                    'Available immediately after signing in on MouliMouli Agent.'
                  )}
                </p>
              </div>
              <Badge variant='secondary'>
                {t('{{count}} models', { count: syncedModels.length })}
              </Badge>
            </div>
            <div className='mt-4 flex flex-wrap gap-2'>
              {syncedModels.slice(0, 12).map((model) => (
                <Badge
                  key={model.id}
                  variant='outline'
                  className='h-auto max-w-full wrap-anywhere whitespace-normal'
                >
                  {model.name || model.id}
                </Badge>
              ))}
              {syncedModels.length > 12 && (
                <Badge variant='secondary'>+{syncedModels.length - 12}</Badge>
              )}
            </div>
          </section>
        )}

        <ProductInformation
          slug='desktop'
          features={features}
          highlights={highlights}
          endpoint={{
            title: t('MouliMouli Agent Server Endpoint'),
            description: t(
              'Configure this endpoint as ASTRAVIA_SERVER_URL in MouliMouli Agent to sign in and sync models.'
            ),
            url: apiEndpoint,
            extra: (
              <div className='mt-2 flex items-center gap-2 pr-1.5 pl-4'>
                <code className='text-muted-foreground min-w-0 flex-1 text-xs wrap-anywhere'>
                  {envSnippet}
                </code>
                <CopyButton
                  value={envSnippet}
                  className='size-10'
                  tooltip={t('Copy env line')}
                  successTooltip={t('Copied')}
                />
              </div>
            ),
          }}
        />
      </main>
    </PublicLayout>
  )
}
