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
  AudioLines,
  BookOpen,
  Boxes,
  Braces,
  Code2,
  Clock3,
  Disc3,
  Flame,
  Image,
  KeyRound,
  Layers3,
  MessageSquareText,
  Route,
  Star,
  TrendingDown,
  Video,
  Zap,
  Activity,
  Coins,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { DocumentationLink } from '@/components/documentation-link'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import { useStatus } from '@/hooks/use-status'
import { getDocumentationUrl } from '@/hooks/use-top-nav-links'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { isApiKeyLinkEnabled } from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

import type { DiscoveryMode } from '../lib/discovery'
import { CATEGORY_ORDER, type ModelCategory } from '../lib/model-category'
import { SearchBar, type SearchBarProps } from './search-bar'

const categoryIcons = {
  Text: MessageSquareText,
  Image,
  Video,
  Audio: AudioLines,
  Music: Disc3,
  Embeddings: Braces,
}
const discoveryIcons = {
  hot: Flame,
  value: Coins,
  fast: Zap,
  stable: Activity,
  code: Code2,
  favorites: Star,
  drops: TrendingDown,
  new: Sparkles,
  recent: Clock3,
}

interface CatalogHeaderProps {
  modelCount: number
  providerCount: number
  successRate?: number
  search: SearchBarProps
  resultCount: number
  counts: Map<ModelCategory, number>
  category?: ModelCategory
  onCategoryChange: (category?: ModelCategory) => void
  mode: DiscoveryMode
  choices: [DiscoveryMode, string][]
  onModeChange: (mode: DiscoveryMode) => void
}

export function CatalogHeader(props: CatalogHeaderProps) {
  const { t, i18n } = useTranslation()
  const { status } = useStatus()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const docsUrl = getDocumentationUrl(status)
  const showKeys = isApiKeyLinkEnabled(status)
  const rate = props.successRate
  const categories = [
    undefined,
    ...CATEGORY_ORDER.filter(
      (key) => props.counts.has(key) || key === props.category
    ),
  ]
  return (
    <header className='flex flex-col gap-5 sm:gap-6'>
      <div className='flex flex-wrap items-center justify-between gap-4'>
        <div>
          <h1 className='display-heading text-foreground text-[2rem] leading-tight font-semibold tracking-tight sm:text-[2.625rem]'>
            {t('Models & pricing')}
            <span aria-hidden='true' className='gateway-stop' />
          </h1>
          {props.modelCount > 0 && (
            <div className='text-muted-foreground mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs tabular-nums sm:text-sm'>
              <span className='inline-flex items-center gap-1.5'>
                <Boxes aria-hidden='true' className='size-4' />
                <strong className='text-foreground font-medium'>
                  {formatNumber(props.modelCount, locale)}
                </strong>
                {props.modelCount === 1 ? t('model') : t('models')}
              </span>
              {props.providerCount > 0 && (
                <span className='inline-flex items-center gap-1.5'>
                  <strong className='text-foreground font-medium'>
                    {formatNumber(props.providerCount, locale)}
                  </strong>
                  {t('Connected providers')}
                </span>
              )}
              {rate != null &&
                Number.isFinite(rate) &&
                rate >= 0 &&
                rate <= 100 && (
                  <span className='inline-flex items-center gap-1.5'>
                    <span
                      className={cn(
                        'size-2 rounded-full',
                        getSuccessRateDotClass(rate)
                      )}
                      aria-hidden='true'
                    />
                    <strong
                      className={cn(
                        'font-medium',
                        getSuccessRateTextClass(rate)
                      )}
                    >
                      {formatUptimePct(rate)}
                    </strong>
                    {t('24h success rate')}
                  </span>
                )}
            </div>
          )}
        </div>
        {(docsUrl || showKeys) && (
          <div className='flex flex-wrap gap-2'>
            {docsUrl && (
              <DocumentationLink
                href={docsUrl}
                className={cn(
                  buttonVariants({ variant: 'outline' }),
                  'h-10 px-3 sm:px-4'
                )}
              >
                <BookOpen aria-hidden='true' />
                <span className='max-sm:sr-only'>{t('Docs')}</span>
              </DocumentationLink>
            )}
            {showKeys && (
              <>
                <Link
                  to='/smart-routing'
                  className={cn(
                    buttonVariants({ variant: 'outline' }),
                    'h-10 px-3 sm:px-4'
                  )}
                >
                  <Route aria-hidden='true' />
                  {t('Smart Routing')}
                </Link>
                <Link
                  to='/keys'
                  className={cn(
                    buttonVariants(),
                    'gateway-action h-10 px-3 font-semibold sm:px-4'
                  )}
                >
                  <KeyRound aria-hidden='true' />
                  {t('Get API Key')}
                </Link>
              </>
            )}
          </div>
        )}
      </div>
      <div className='flex flex-col gap-3'>
        <SearchBar
          {...props.search}
          className='w-full'
          placeholder={t('Search model name, provider, endpoint, or tag...')}
        />
        <div
          role='group'
          aria-label={t('Explore')}
          className='hover-scrollbar flex gap-1.5 overflow-x-auto px-0.5 py-1 sm:flex-wrap'
        >
          {props.choices.map(([value, label]) => {
            if (value === 'all' || value === 'Image' || value === 'Video') {
              return null
            }
            const Icon = discoveryIcons[value]
            const active = props.mode === value
            return (
              <Button
                key={value}
                size='sm'
                aria-pressed={active}
                variant={active ? 'default' : 'outline'}
                className='h-8 gap-1.5 rounded-full px-3 text-xs'
                onClick={() => props.onModeChange(active ? 'all' : value)}
              >
                <Icon
                  aria-hidden='true'
                  className={cn(!active && 'text-brand-accent-ink')}
                />
                {label}
              </Button>
            )
          })}
        </div>
        {['value', 'drops'].includes(props.mode) && (
          <p className='text-muted-foreground text-xs'>
            {t('Per chat: 1,000 input + 500 output tokens')}
          </p>
        )}
        <div
          role='group'
          aria-label={t('Modalities')}
          className='hover-scrollbar flex gap-5 overflow-x-auto border-b sm:gap-7'
        >
          {categories.map((category) => {
            const Icon = category ? categoryIcons[category] : Layers3
            const active = props.category === category
            return (
              <Button
                key={category ?? 'all'}
                aria-pressed={active}
                variant='ghost'
                className={cn(
                  'h-11 gap-2 rounded-none border-0 border-b-2 px-0 transition-colors hover:bg-transparent focus-visible:ring-inset dark:hover:bg-transparent',
                  active
                    ? 'text-brand-accent-ink border-brand-accent'
                    : 'text-muted-foreground border-transparent'
                )}
                onClick={() => props.onCategoryChange(category)}
              >
                <Icon aria-hidden='true' />
                {category ? t(category) : t('All')}
                <span className='font-mono text-xs tabular-nums'>
                  {formatNumber(
                    category
                      ? (props.counts.get(category) ?? 0)
                      : props.resultCount,
                    locale
                  )}
                </span>
              </Button>
            )
          })}
        </div>
      </div>
    </header>
  )
}
