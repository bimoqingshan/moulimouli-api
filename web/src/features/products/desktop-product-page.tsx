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
import {
  CheckCircle2,
  Download,
  ExternalLink,
  Layers,
  Monitor,
  ShieldCheck,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { PublicLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { isChineseLanguage, useProductsConfig } from '@/features/products/api'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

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

  const platforms = [
    {
      id: 'mac-arm64',
      label: t('macOS (Apple Silicon)'),
      arch: 'arm64 / .dmg',
      url: desktop?.downloads.macArm64 ?? '',
    },
    {
      id: 'mac-x64',
      label: t('macOS (Intel)'),
      arch: 'x64 / .dmg',
      url: desktop?.downloads.macX64 ?? '',
    },
    {
      id: 'win-x64',
      label: t('Windows'),
      arch: 'x64 / .exe',
      url: desktop?.downloads.winX64 ?? '',
    },
    {
      id: 'linux',
      label: t('Linux'),
      arch: 'x64 / AppImage',
      url: desktop?.downloads.linuxAppImage ?? '',
    },
  ]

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
    <PublicLayout>
      <div className='mx-auto w-full max-w-5xl px-6 py-16 lg:py-24'>
        <div className='space-y-6 text-center'>
          <div className='flex items-center justify-center gap-2'>
            <span className='bg-muted text-muted-foreground inline-flex items-center rounded-full px-3 py-1 text-xs font-medium'>
              {t('MouliMouli Product Suite')}
            </span>
            {desktop?.latestVersion && (
              <Badge variant='secondary'>v{desktop.latestVersion}</Badge>
            )}
          </div>
          <h1 className='text-4xl font-semibold tracking-tight sm:text-5xl'>
            {t('MouliMouli Desktop')}
          </h1>
          <p className='text-muted-foreground mx-auto max-w-2xl text-base leading-relaxed sm:text-lg'>
            {tagline}
          </p>
          <div className='flex flex-wrap items-center justify-center gap-3 pt-2'>
            {user ? (
              <Button render={<Link to='/wallet' />}>
                {t('Manage Subscription & Balance')}
              </Button>
            ) : (
              <Button render={<Link to='/sign-in' />}>
                {t('Sign In to Connect Desktop')}
              </Button>
            )}
            <Button variant='outline' render={<Link to='/pricing' />}>
              {t('Browse Model Square')}
            </Button>
            {desktop?.releaseNotesUrl && (
              <Button
                variant='ghost'
                render={
                  <a
                    href={desktop.releaseNotesUrl}
                    target='_blank'
                    rel='noopener noreferrer'
                  />
                }
              >
                {t('Release notes')}
                <ExternalLink className='ml-1.5 size-3.5' aria-hidden='true' />
              </Button>
            )}
          </div>
        </div>

        <section className='mt-12'>
          <h2 className='mb-4 text-lg font-medium'>{t('Downloads')}</h2>
          <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
            {platforms.map((platform) => (
              <div
                key={platform.id}
                className='border-border bg-card flex flex-col justify-between gap-4 rounded-xl border p-4'
              >
                <div>
                  <p className='text-sm font-medium'>{platform.label}</p>
                  <p className='text-muted-foreground mt-0.5 text-xs'>
                    {platform.arch}
                  </p>
                </div>
                {platform.url ? (
                  <Button
                    size='sm'
                    className='w-full'
                    render={
                      <a
                        href={platform.url}
                        target='_blank'
                        rel='noopener noreferrer'
                      />
                    }
                  >
                    <Download className='mr-2 size-3.5' aria-hidden='true' />
                    {t('Download')}
                  </Button>
                ) : (
                  <Badge variant='outline' className='w-fit'>
                    {t('Coming Soon')}
                  </Badge>
                )}
              </div>
            ))}
          </div>
        </section>

        {user && syncedModels.length > 0 && (
          <section className='border-border bg-card mt-8 rounded-2xl border p-6'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div>
                <h2 className='text-base font-medium'>
                  {t('Synced desktop models')}
                </h2>
                <p className='text-muted-foreground mt-0.5 text-sm'>
                  {t('Available immediately after signing in on MouliMouli Desktop.')}
                </p>
              </div>
              <Badge variant='secondary'>
                {t('{{count}} models', { count: syncedModels.length })}
              </Badge>
            </div>
            <div className='mt-4 flex flex-wrap gap-2'>
              {syncedModels.slice(0, 12).map((model) => (
                <Badge key={model.id} variant='outline'>
                  {model.name || model.id}
                </Badge>
              ))}
              {syncedModels.length > 12 && (
                <Badge variant='secondary'>+{syncedModels.length - 12}</Badge>
              )}
            </div>
          </section>
        )}

        <div className='mt-12 grid gap-4 sm:grid-cols-2'>
          {features.map((feature) => {
            const Icon = feature.icon
            return (
              <div
                key={feature.title}
                className='border-border bg-card rounded-2xl border p-6 text-left'
              >
                <div className='bg-muted text-foreground mb-4 flex size-10 items-center justify-center rounded-xl'>
                  <Icon className='size-5' aria-hidden='true' />
                </div>
                <h2 className='text-base font-medium'>{feature.title}</h2>
                <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
                  {feature.description}
                </p>
              </div>
            )
          })}
        </div>

        {highlights.length > 0 && (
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
        )}

        <div className='border-border bg-muted/40 mt-12 rounded-2xl border p-6'>
          <h2 className='text-base font-medium'>
            {t('Desktop Client Server Endpoint')}
          </h2>
          <p className='text-muted-foreground mt-1 text-sm'>
            {t(
              'Configure this endpoint as ASTRAVIA_SERVER_URL in MouliMouli Desktop to sign in and sync models.'
            )}
          </p>
          <div className='mt-4 flex flex-wrap items-center gap-2'>
            <code className='bg-background border-border min-w-0 flex-1 overflow-x-auto rounded-lg border px-4 py-2.5 text-sm'>
              {apiEndpoint}
            </code>
            <CopyButton
              value={apiEndpoint}
              variant='outline'
              size='default'
              tooltip={t('Copy')}
              successTooltip={t('Copied')}
            >
              {t('Copy')}
            </CopyButton>
          </div>
          <div className='mt-3 flex flex-wrap items-center gap-2'>
            <code className='bg-background border-border min-w-0 flex-1 overflow-x-auto rounded-lg border px-4 py-2 text-xs'>
              {envSnippet}
            </code>
            <CopyButton
              value={envSnippet}
              variant='ghost'
              size='sm'
              tooltip={t('Copy env line')}
              successTooltip={t('Copied')}
            />
          </div>
        </div>
      </div>
    </PublicLayout>
  )
}
