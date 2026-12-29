/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Link, useSearch } from '@tanstack/react-router'
import {
  AudioLines,
  BookOpen,
  Braces,
  ChevronDown,
  ChevronRight,
  ImageIcon,
  KeyRound,
  List,
  MessageSquareText,
  Music,
  SearchIcon,
  SearchX,
  SquareTerminal,
  Video,
  WrapText,
  type LucideIcon,
} from 'lucide-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { EmptyState } from '@/components/empty-state'
import { PublicLayout } from '@/components/layout'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { Markdown } from '@/components/ui/markdown'
import { Toggle } from '@/components/ui/toggle'
import { useMediaQuery } from '@/hooks/use-media-query'
import { useStatus } from '@/hooks/use-status'
import { getGatewayAddress } from '@/lib/gateway-address'
import {
  isApiKeyLinkEnabled,
  parseHeaderNavModulesFromStatus,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

import { legacyOperationAliases, referenceGroups } from './reference'

const groupIcons: Record<string, LucideIcon> = {
  'Quick Start': BookOpen,
  Text: MessageSquareText,
  Images: ImageIcon,
  Video,
  Audio: AudioLines,
  Music,
}

const articles = referenceGroups.flatMap((group) =>
  group.articles.map((article) => ({
    ...article,
    group: group.title,
    // Index headings and endpoint paths without matching words in example payloads.
    terms:
      article.body
        .match(/^#{1,4} .+|\/[\w./:{}-]+/gm)
        ?.join(' ')
        .toLowerCase() ?? '',
  }))
)

function ReferenceNav(props: { current: string }) {
  const { t } = useTranslation()
  const mobile = useMediaQuery('(width < 48rem)')
  const [expanded, setExpanded] = useState(false)
  const [filter, setFilter] = useState('')
  const filterRef = useRef<HTMLInputElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const labels: Record<string, string> = {
    'quick-start': t('Quick Start'),
    'openai-image': t('Images API'),
    'openai-video': t('Video API'),
    audio: t('Audio API'),
    music: t('Music API'),
  }
  const query = filter.trim().toLowerCase()
  // Chat examples declare the version and path suffix separately.
  const path = query.replace(/^\/v1\//, '/')
  const matches = articles.filter(({ id, title, group, terms }) => {
    const names = [title, id, labels[id], t(group)].join(' ').toLowerCase()
    return names.includes(query) || terms.includes(path)
  })

  return (
    <nav
      aria-label={t('API Reference')}
      className='bg-background sticky top-18 z-10 min-w-0 border-b py-2 md:top-26 md:max-h-[calc(100dvh-8rem)] md:overflow-y-auto md:border-r md:border-b-0 md:py-0 md:pr-5'
    >
      <Collapsible
        open={!mobile || expanded}
        onOpenChange={setExpanded}
        onKeyDown={(event) => {
          if (mobile && expanded && event.key === 'Escape') {
            setExpanded(false)
            triggerRef.current?.focus({ preventScroll: true })
          }
        }}
      >
        <CollapsibleTrigger
          ref={triggerRef}
          render={
            <Button
              variant='ghost'
              className='group h-10 w-full justify-start gap-2 px-0 md:hidden'
            />
          }
        >
          <List aria-hidden />
          {t('API Reference')}
          <ChevronDown
            aria-hidden
            className='ml-auto group-aria-expanded:rotate-180'
          />
        </CollapsibleTrigger>
        <CollapsibleContent>
          <span className='mb-5 hidden text-xl font-semibold tracking-tight md:block'>
            {t('API Reference')}
          </span>
          <div className='relative mb-4'>
            <SearchIcon
              aria-hidden
              className='text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2'
            />
            <Input
              ref={filterRef}
              type='search'
              value={filter}
              onChange={(event) => setFilter(event.currentTarget.value)}
              placeholder={t('Filter documentation...')}
              aria-label={t('Filter documentation...')}
              className='bg-card h-10 rounded-lg pl-9'
            />
          </div>
          {matches.length === 0 && (
            <EmptyState
              icon={SearchX}
              title={t('No results found')}
              className='min-h-0 p-4'
              action={
                <Button
                  variant='outline'
                  onClick={() => {
                    setFilter('')
                    filterRef.current?.focus()
                  }}
                >
                  {t('Clear search')}
                </Button>
              }
            />
          )}
          <ul className='max-h-[45dvh] space-y-1 overflow-y-auto md:max-h-none'>
            {matches.map((article, index) => {
              const Icon = groupIcons[article.group] ?? BookOpen
              const selected = props.current === article.id
              const previous = matches[index - 1]
              const startGroup =
                article.id !== 'quick-start' &&
                (!previous ||
                  previous.id === 'quick-start' ||
                  (previous.group === 'Text' && article.group !== 'Text'))
              return (
                <li key={article.id}>
                  {startGroup && (
                    <h2 className='text-muted-foreground mt-5 mb-2 px-3 text-xs font-semibold tracking-wide'>
                      {article.group === 'Text' ? t('Text') : t('Multimodal')}
                    </h2>
                  )}
                  <Link
                    to='/docs'
                    search={{ operation: article.id }}
                    aria-current={selected ? 'page' : undefined}
                    onClick={() => {
                      if (mobile) {
                        setExpanded(false)
                        triggerRef.current?.focus({ preventScroll: true })
                      }
                    }}
                    className={cn(
                      'focus-visible:ring-ring flex min-h-10 items-center gap-2.5 rounded-lg px-3 py-2 text-sm wrap-break-word transition-colors focus-visible:ring-2 focus-visible:ring-inset',
                      selected
                        ? 'bg-brand-accent/10 text-brand-accent-ink font-semibold'
                        : 'text-muted-foreground hover:bg-muted hover:text-foreground'
                    )}
                  >
                    <Icon aria-hidden className='size-4 shrink-0' />
                    {labels[article.id] ?? article.title}
                    {selected && (
                      <ChevronRight
                        aria-hidden
                        className='ml-auto size-4 shrink-0'
                      />
                    )}
                  </Link>
                </li>
              )
            })}
          </ul>
        </CollapsibleContent>
      </Collapsible>
    </nav>
  )
}

function ReferenceExample(props: { source: string; gateway: string }) {
  const { t } = useTranslation()
  const [wrap, setWrap] = useState(true)
  const [language, ...lines] = props.source.trimEnd().split(/\r?\n/)
  const code = lines
    .join('\n')
    .replace(
      /^export BASE_URL='[^']*'$/m,
      () => `export BASE_URL='${props.gateway.replaceAll("'", "'\\''")}'`
    )
  const label = language === 'bash' ? 'cURL' : language.toUpperCase()
  const Icon = language === 'bash' ? SquareTerminal : Braces

  return (
    <figure
      aria-label={label}
      className='my-6 overflow-hidden rounded-xl border border-white/10 bg-[#1e1e1c] text-[#f5f4ef] shadow-sm'
    >
      <figcaption className='flex items-center gap-2 border-b border-white/10 py-1.5 pr-2 pl-4'>
        <Icon aria-hidden className='size-4 text-orange-300' />
        <span className='mr-auto font-mono text-xs font-medium'>{label}</span>
        <Toggle
          pressed={wrap}
          onPressedChange={setWrap}
          aria-label={t('Wrap lines')}
          title={t('Wrap lines')}
          className='size-9 text-white/75 hover:bg-white/10 hover:text-white aria-pressed:bg-white/10 aria-pressed:text-orange-300'
        >
          <WrapText aria-hidden />
        </Toggle>
        <CopyButton
          value={code}
          aria-label={t('Copy code')}
          size='sm'
          className='h-9 rounded-lg hover:bg-white/10 hover:text-white dark:hover:bg-white/10'
        >
          {t('Copy')}
        </CopyButton>
      </figcaption>
      <pre
        className={cn(
          'overflow-x-auto p-4 font-mono text-[13px] leading-6 sm:px-5',
          wrap && 'wrap-anywhere whitespace-pre-wrap'
        )}
      >
        <code>{code}</code>
      </pre>
    </figure>
  )
}

export function Docs() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { operation } = useSearch({ from: '/docs/' })
  const resolvedOperation =
    operation && (legacyOperationAliases[operation] ?? operation)
  const selected =
    articles.find(({ id }) => id === resolvedOperation) ?? articles[0]
  const gatewayAddress = getGatewayAddress(status)
  const modules = parseHeaderNavModulesFromStatus(status)
  const sections = selected.body.split(
    /^```((?:bash|json|text)\r?\n[\s\S]*?)^```[ \t]*$/gm
  )

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto grid max-w-[1280px] grid-cols-1 items-start gap-6 px-4 pt-18 pb-16 sm:px-6 md:grid-cols-[15rem_minmax(0,1fr)] md:gap-8 md:pt-26 lg:grid-cols-[17rem_minmax(0,1fr)] lg:gap-12 lg:px-8'>
        <ReferenceNav current={selected.id} />
        <div className='min-w-0'>
          <header className='mb-8 flex flex-wrap items-center gap-2.5'>
            <div className='bg-card flex min-w-0 grow basis-72 items-center gap-3 rounded-lg border py-0.5 pr-1 pl-3'>
              <span className='text-muted-foreground shrink-0 text-xs font-medium'>
                {t('Base URL')}
              </span>
              <code
                className='grow truncate font-mono text-[13px]'
                title={gatewayAddress}
              >
                {gatewayAddress}
              </code>
              <CopyButton
                value={gatewayAddress}
                aria-label={t('Copy base URL')}
                className='size-9 rounded-md'
              />
            </div>
            <div className='flex grow flex-wrap items-center gap-2.5 empty:hidden lg:grow-0'>
              {modules.pricing.enabled && (
                <Link
                  to='/pricing'
                  className={cn(
                    buttonVariants({ variant: 'outline' }),
                    'h-10 grow px-4'
                  )}
                >
                  {t('View Pricing')}
                </Link>
              )}
              {isApiKeyLinkEnabled(status) && (
                <Link
                  to='/keys'
                  className={cn(
                    buttonVariants(),
                    'gateway-action h-10 grow px-4 font-semibold'
                  )}
                >
                  <KeyRound aria-hidden />
                  {t('Get API Key')}
                </Link>
              )}
            </div>
          </header>

          <article key={selected.id} className='min-w-0'>
            {selected.id !== 'quick-start' && (
              <p className='text-muted-foreground mb-4 flex flex-wrap items-center gap-2 text-sm'>
                <Link
                  to='/docs'
                  className='text-brand-accent-ink underline-offset-4 hover:underline'
                >
                  {t('Quick Start')}
                </Link>
                <ChevronRight aria-hidden className='size-3.5' />
                <code>$BASE_URL</code> · <code>$API_KEY</code>
              </p>
            )}
            {sections.map((section, index) => {
              if (!section.trim()) return null
              const sectionKey = `${selected.id}-${index}`
              if (index % 2 === 1) {
                return (
                  <ReferenceExample
                    key={sectionKey}
                    source={section}
                    gateway={gatewayAddress}
                  />
                )
              }
              return (
                <Markdown
                  key={sectionKey}
                  className='[&_li::marker]:text-brand-accent-ink [&_code]:bg-brand-accent/8 [&_code]:text-brand-accent-ink [&_tr:nth-child(even)]:bg-card/70 text-[15px] leading-7 [&_code]:rounded-md [&_code]:text-[0.9em] [&_h1]:mb-5 [&_h1]:text-3xl [&_h1]:tracking-tight [&_h2]:mt-9 [&_h2]:text-2xl [&_li]:my-3 [&_li::marker]:font-semibold [&_p]:leading-7 [&_table]:text-sm [&_td]:min-w-24 [&_td]:align-top [&_td]:leading-6 [&_td:last-child]:min-w-52 [&_th]:whitespace-nowrap'
                  baseUrl={window.location.href}
                >
                  {section}
                </Markdown>
              )
            })}
          </article>
        </div>
      </main>
    </PublicLayout>
  )
}
