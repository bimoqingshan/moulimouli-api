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
  Box,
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
  Network,
  Route,
  Star,
  TrendingDown,
  Video,
  Zap,
  Activity,
  Coins,
  Sparkles,
} from 'lucide-react'
import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import modelHub from '@/assets/scenes/model-hub.webp'
import { DocumentationLink } from '@/components/documentation-link'
import { Button, buttonVariants } from '@/components/ui/button'
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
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
  '3D': Box,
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

function DiscoveryRow(props: {
  label: string
  className: string
  children: ReactNode
}) {
  const rowRef = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const row = rowRef.current
    if (!row) return
    const first = row.firstElementChild
    const last = row.lastElementChild
    if (!first || !last) return
    const updateEdges = () => {
      const bounds = row.getBoundingClientRect()
      const start = first.getBoundingClientRect()
      const end = last.getBoundingClientRect()
      row.toggleAttribute(
        'data-fade-left',
        Math.min(start.left, end.left) < bounds.left - 1
      )
      row.toggleAttribute(
        'data-fade-right',
        Math.max(start.right, end.right) > bounds.right + 1
      )
    }
    updateEdges()
    const observer = new ResizeObserver(updateEdges)
    observer.observe(row)
    observer.observe(last)
    row.addEventListener('scroll', updateEdges, { passive: true })
    return () => {
      row.removeEventListener('scroll', updateEdges)
      observer.disconnect()
    }
  }, [props.children])
  return (
    <div
      ref={rowRef}
      role='group'
      aria-label={props.label}
      className={cn(
        'hover-scrollbar flex snap-x scroll-px-6 overflow-x-auto overscroll-x-contain data-fade-left:mask-l-from-[calc(100%-1.5rem)] data-fade-right:mask-r-from-[calc(100%-1.5rem)]',
        props.className
      )}
    >
      {props.children}
    </div>
  )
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
    <header className='flex min-w-0 flex-col gap-3 sm:gap-5'>
      <div className='grid min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1.5 sm:flex sm:flex-wrap sm:justify-between sm:gap-x-6 sm:gap-y-4'>
        <div className='group/hub contents min-w-0 flex-[1_1_25rem] grid-cols-[auto_minmax(0,1fr)] items-center gap-x-5 gap-y-2 sm:grid'>
          <img
            src={modelHub}
            width={104}
            height={104}
            className='size-13 shrink-0 object-contain select-none motion-safe:transition-transform motion-safe:duration-300 motion-safe:group-hover/hub:-translate-y-1 sm:row-span-2 sm:size-21 lg:size-24 xl:size-26'
            alt=''
          />
          <h1
            className={cn(
              'display-heading text-[clamp(1.25rem,6vw,1.625rem)] leading-tight text-balance wrap-anywhere sm:text-[clamp(1.625rem,3vw,2.5rem)]',
              props.modelCount > 0 ? 'sm:self-end' : 'sm:row-span-2'
            )}
          >
            {t('Model Square')}
            <span aria-hidden='true' className='gateway-stop' />
          </h1>
          {props.modelCount > 0 && (
            <div className='text-muted-foreground col-span-full flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs wrap-anywhere tabular-nums max-sm:row-start-2 sm:col-auto sm:gap-x-4 sm:self-start sm:text-[13px]'>
              <span className='hidden items-center gap-1.5 sm:inline-flex'>
                <Boxes aria-hidden='true' className='size-4' />
                <strong className='text-foreground font-semibold'>
                  {formatNumber(props.modelCount, locale)}
                </strong>
                {props.modelCount === 1 ? t('model') : t('models')}
              </span>
              {props.providerCount > 0 && (
                <span className='inline-flex items-center gap-1.5'>
                  <Network aria-hidden className='size-4' />
                  <strong className='text-foreground font-semibold'>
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
          <div className='flex max-w-full items-stretch gap-1 max-sm:col-start-3 max-sm:row-start-1 sm:flex-wrap sm:gap-2'>
            {docsUrl && (
              <DocumentationLink
                href={docsUrl}
                className={cn(
                  buttonVariants({ variant: 'outline' }),
                  'size-9 rounded-xl p-0 sm:h-auto sm:min-h-10 sm:w-auto sm:px-4'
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
                  title={t('Smart Routing')}
                  preload={false}
                  onClick={promptForSignIn}
                  className={cn(
                    buttonVariants({ variant: 'outline' }),
                    'size-9 max-w-full rounded-xl p-0 wrap-anywhere whitespace-normal sm:h-auto sm:min-h-10 sm:w-auto sm:px-4 sm:py-2'
                  )}
                >
                  <Route aria-hidden='true' />
                  <span className='max-sm:sr-only'>{t('Smart Routing')}</span>
                </Link>
                <Link
                  to='/keys'
                  title={t('Get API Key')}
                  preload={false}
                  onClick={promptForSignIn}
                  className={cn(
                    buttonVariants(),
                    'gateway-action size-9 max-w-full rounded-xl p-0 font-semibold wrap-anywhere whitespace-normal sm:h-auto sm:min-h-10 sm:w-auto sm:px-4 sm:py-2'
                  )}
                >
                  <KeyRound aria-hidden='true' />
                  <span className='max-sm:sr-only'>{t('Get API Key')}</span>
                </Link>
              </>
            )}
          </div>
        )}
      </div>
      <div className='flex min-w-0 flex-col gap-1.5 sm:gap-3'>
        <SearchBar
          {...props.search}
          className='w-full max-sm:[&_input]:h-11'
          placeholder={t('Search model name, provider, endpoint, or tag...')}
        />
        <DiscoveryRow
          label={t('Explore')}
          className='gap-1.5 pt-1 sm:flex-wrap sm:gap-2 sm:pb-1'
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
                variant={active ? 'default' : 'ghost'}
                className={cn(
                  'h-9 snap-start gap-1.5 rounded-full px-3 text-[13px] focus-visible:ring-inset last:snap-end',
                  !active &&
                    'bg-muted/65 hover:text-brand-accent-ink hover:bg-brand-accent-wash dark:hover:bg-brand-accent-wash'
                )}
                onClick={() => props.onModeChange(active ? 'all' : value)}
              >
                <Icon
                  aria-hidden='true'
                  className={cn(
                    'motion-safe:transition-transform motion-safe:group-hover/button:-translate-y-0.5',
                    !active && 'text-brand-accent-ink'
                  )}
                />
                {label}
              </Button>
            )
          })}
        </DiscoveryRow>
        {['value', 'drops'].includes(props.mode) && (
          <p className='text-muted-foreground text-xs'>
            {t('Per chat: 1,000 input + 500 output tokens')}
          </p>
        )}
        <DiscoveryRow
          label={t('Modalities')}
          className='gap-5 border-b sm:gap-7'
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
                  'h-10 snap-start gap-1.5 rounded-none border-0 border-b-2 px-0 hover:bg-transparent focus-visible:ring-inset last:snap-end sm:h-12 sm:gap-2 dark:hover:bg-transparent',
                  active
                    ? 'text-brand-accent-ink border-brand-accent'
                    : 'text-muted-foreground border-transparent'
                )}
                onClick={() => props.onCategoryChange(category)}
              >
                <Icon aria-hidden='true' />
                {category ? t(category) : t('All')}
                <span
                  className={cn(
                    'rounded-lg px-1.5 py-0.5 text-xs tabular-nums',
                    active ? 'bg-brand-accent-wash' : 'bg-muted'
                  )}
                >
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
        </DiscoveryRow>
      </div>
    </header>
  )
}
