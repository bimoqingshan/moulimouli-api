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
  ArrowRight,
  BookOpen,
  ChevronRight,
  KeyRound,
  Terminal,
} from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { DocumentationLink } from '@/components/documentation-link'
import { buttonVariants } from '@/components/ui/button'
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { routeFamilies } from '@/features/pricing/lib/route-families'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { getGatewayAddress } from '@/lib/gateway-address'
import {
  isApiKeyLinkEnabled,
  parseHeaderNavModulesFromStatus,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { NetworkTopology } from '../network-topology'
import { ProviderStrip } from '../provider-strip'

export function Hero() {
  const { t, i18n } = useTranslation()
  const { status } = useStatus()
  const modules = parseHeaderNavModulesFromStatus(status)
  const authenticated = useAuthStore((s) => !!s.auth.user)
  const canBrowse =
    !!status &&
    modules.pricing.enabled &&
    (!modules.pricing.requireAuth || authenticated)
  const { models, vendors } = usePricingData(canBrowse)
  const modelCount = useMemo(
    () => (canBrowse ? routeFamilies(models).length : 0),
    [canBrowse, models]
  )
  const configuredDocsLink = (status?.docs_link as string | undefined)?.trim()
  const docsUrl =
    configuredDocsLink &&
    configuredDocsLink !== 'https://docs.newapi.pro' &&
    configuredDocsLink !== 'http://docs.newapi.pro'
      ? configuredDocsLink
      : '/docs'
  const baseUrl = `${getGatewayAddress(status)}/v1`
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <section className='relative overflow-hidden pt-16 lg:pt-18'>
      <div className='mx-auto grid w-full max-w-[1280px] grid-cols-1 items-center gap-6 px-5 pt-10 pb-8 sm:px-8 sm:py-14 lg:min-h-[min(42rem,72svh)] lg:grid-cols-[minmax(0,.92fr)_minmax(0,1.08fr)] lg:gap-0 lg:py-14 xl:py-18'>
        <div className='relative z-10 mx-auto flex w-full max-w-[38rem] min-w-0 flex-col items-center text-center lg:items-start lg:text-left'>
          <div className='mb-5 flex flex-wrap items-center justify-center gap-3 text-[13px] font-medium sm:mb-6 lg:justify-start'>
            <span className='inline-flex items-center gap-2'>
              <span className='gateway-mark' aria-hidden='true' />
              {t('Unified AI gateway')}
            </span>
            {modelCount > 0 && (
              <Link
                to='/pricing'
                className='group/models text-muted-foreground hover:text-brand-accent-ink focus-visible:ring-ring/50 inline-flex min-h-8 items-center gap-1 rounded-lg px-2 focus-visible:ring-2 motion-safe:transition-colors'
              >
                {t('{{total}} models available', {
                  total: formatNumber(modelCount, locale),
                })}
                <ChevronRight
                  className='size-3.5 motion-safe:transition-transform motion-safe:group-hover/models:translate-x-0.5'
                  aria-hidden='true'
                />
              </Link>
            )}
          </div>
          <h1 lang={locale} className='gateway-headline text-balance'>
            <span className='block'>{t('One API.')}</span>
            <span>
              {t('Many models')}
              <span className='gateway-stop' aria-hidden='true' />
            </span>
          </h1>
          <p className='text-muted-foreground mt-4 max-w-[30rem] text-[15px] leading-relaxed text-pretty sm:mt-6 sm:text-lg sm:leading-relaxed'>
            {t('Use one key for text, images, video, audio and music.')}
          </p>
          <div className='relative z-10 mt-6 flex flex-wrap items-center justify-center gap-x-3 gap-y-1.5 sm:mt-8 lg:justify-start'>
            {isApiKeyLinkEnabled(status) && (
              <Link
                to='/keys'
                preload={false}
                onClick={promptForSignIn}
                className={cn(
                  buttonVariants({ size: 'lg' }),
                  'gateway-action h-12 gap-2 rounded-xl px-4 text-[15px] font-semibold sm:px-6'
                )}
              >
                <KeyRound className='size-4.5' aria-hidden='true' />
                {t('Get API Key')}
              </Link>
            )}
            {modules.pricing.enabled && (
              <Link
                to='/pricing'
                className={cn(
                  buttonVariants({ size: 'lg', variant: 'outline' }),
                  'border-input bg-card h-12 gap-2 rounded-xl px-4 text-[15px] shadow-xs sm:px-6'
                )}
              >
                {t('View Pricing')}
                <ArrowRight
                  aria-hidden='true'
                  className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-1'
                />
              </Link>
            )}
            {modules.docs && (
              <DocumentationLink
                className='text-muted-foreground hover:text-foreground inline-flex min-h-11 items-center gap-2 px-2 text-sm font-medium motion-safe:transition-colors'
                href={docsUrl}
              >
                <BookOpen className='size-4' aria-hidden='true' />
                {t('Quick Integration')}
              </DocumentationLink>
            )}
          </div>
          <div className='bg-card/80 text-muted-foreground hover:border-foreground/25 focus-within:border-brand-accent mt-4 flex max-w-full items-center gap-2.5 rounded-xl border py-0.5 pr-0.5 pl-3.5 font-mono text-[13px] shadow-xs motion-safe:transition-colors sm:mt-6'>
            <Terminal
              className='text-brand-accent-ink size-4 shrink-0'
              aria-hidden='true'
            />
            <code className='truncate select-all' title={baseUrl}>
              {baseUrl}
            </code>
            <CopyButton
              value={baseUrl}
              tooltip={t('Copy base URL')}
              className='size-10 rounded-lg'
            />
          </div>
        </div>
        <NetworkTopology docsUrl={modules.docs ? docsUrl : undefined} />
      </div>
      <ProviderStrip vendors={canBrowse ? vendors : []} />
    </section>
  )
}
