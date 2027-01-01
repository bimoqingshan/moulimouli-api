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
  Box,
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

import docsScene from '@/assets/scenes/docs-cutout.webp'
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
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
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
  '3D': Box,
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
    'openai-3d': t('3D API'),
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
      className='bg-background hover-scrollbar sticky top-16 z-10 min-w-0 border-b py-2 md:top-24 md:max-h-[calc(100dvh-7.5rem)] md:overflow-y-auto md:border-0 md:py-0'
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
        <div className='discovery-cover rounded-2xl border'>
          <img
            src={docsScene}
            width={384}
            height={384}
            className='discovery-art end-3 top-1/2 z-1 size-10 -translate-y-1/2 drop-shadow-sm md:size-15 dark:brightness-90'
            alt=''
          />
          <span className='display-heading hidden min-h-18 items-center py-3 ps-4 pe-22 text-lg leading-tight text-balance wrap-anywhere md:flex'>
            {t('API Reference')}
          </span>
          <CollapsibleTrigger
            ref={triggerRef}
            render={
              <Button
                variant='ghost'
                className='group h-auto min-h-11 w-full justify-start gap-2 rounded-2xl py-3 ps-3 pe-16 text-start wrap-anywhere whitespace-normal hover:bg-transparent focus-visible:ring-inset md:hidden dark:hover:bg-transparent'
              />
            }
          >
            <List aria-hidden />
            {t('API Reference')}
            <ChevronDown
              aria-hidden
              className='group-aria-expanded:rotate-180 motion-safe:transition-transform'
            />
          </CollapsibleTrigger>
        </div>
        <CollapsibleContent>
          <div className='bg-background sticky top-0 z-10 py-3.5'>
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
              className='bg-card focus-visible:border-brand-accent/80 focus-visible:ring-brand-accent/15 h-11 rounded-xl pl-9 shadow-xs'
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
          <ul className='hover-scrollbar max-h-[min(45dvh,calc(100dvh-12.5rem))] space-y-1 overflow-y-auto md:max-h-none'>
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
                      'group/reference focus-visible:ring-ring flex min-h-11 items-center gap-2.5 rounded-xl px-3 py-2 text-sm wrap-anywhere focus-visible:ring-2 focus-visible:ring-inset motion-safe:transition-colors',
                      selected
                        ? 'bg-brand-accent-wash text-brand-accent-ink font-semibold'
                        : 'text-muted-foreground hover:bg-muted hover:text-foreground'
                    )}
                  >
                    <Icon
                      aria-hidden
                      className='size-4 shrink-0 motion-safe:transition-transform motion-safe:group-hover/reference:translate-x-0.5'
                    />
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
      className='my-6 overflow-hidden rounded-2xl border border-white/10 bg-[#1b1c20] text-[#f5f4ef] shadow-sm'
    >
      <figcaption className='flex items-center gap-2 border-b border-white/10 bg-white/4 py-1.5 pr-2 pl-4'>
        <Icon aria-hidden className='size-4 text-orange-300' />
        <span className='mr-auto font-mono text-xs font-medium'>{label}</span>
        <Toggle
          pressed={wrap}
          onPressedChange={setWrap}
          aria-label={t('Wrap lines')}
          title={t('Wrap lines')}
          className='size-10 text-white/75 hover:bg-white/10 hover:text-white focus-visible:ring-orange-300 aria-pressed:bg-white/10 aria-pressed:text-orange-300'
        >
          <WrapText aria-hidden />
        </Toggle>
        <CopyButton
          value={code}
          aria-label={t('Copy code')}
          size='sm'
          className='h-10 max-w-[48%] rounded-lg whitespace-normal hover:bg-white/10 hover:text-white focus-visible:ring-orange-300 dark:hover:bg-white/10'
        >
          {t('Copy')}
        </CopyButton>
      </figcaption>
      <pre
        tabIndex={wrap ? undefined : 0}
        className={cn(
          'overflow-x-auto overscroll-x-contain p-4 font-mono text-[13px] leading-6 selection:bg-orange-200 selection:text-black focus-visible:ring-2 focus-visible:ring-orange-300 focus-visible:ring-inset focus-visible:outline-none sm:px-5',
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
      <main className='mx-auto grid max-w-[1280px] grid-cols-1 items-start gap-5 px-4 pt-16 pb-16 sm:px-6 md:grid-cols-[14rem_minmax(0,1fr)] md:gap-8 md:pt-24 lg:grid-cols-[16rem_minmax(0,1fr)] lg:gap-12 lg:px-8'>
        <ReferenceNav current={selected.id} />
        <div className='min-w-0'>
          <header className='mb-7 flex flex-wrap items-center gap-2.5 sm:mb-9'>
            <div className='bg-card focus-within:border-brand-accent flex min-w-0 grow basis-72 items-center gap-3 rounded-xl border py-0.5 pr-1 pl-3.5 shadow-xs motion-safe:transition-colors'>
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
                className='size-10 rounded-lg'
              />
            </div>
            <div className='flex grow flex-wrap items-center gap-2.5 empty:hidden lg:grow-0'>
              {modules.pricing.enabled && (
                <Link
                  to='/pricing'
                  className={cn(
                    buttonVariants({ variant: 'outline' }),
                    'h-auto min-h-11 max-w-full grow rounded-xl px-4 py-2 text-center wrap-anywhere whitespace-normal'
                  )}
                >
                  {t('View Pricing')}
                </Link>
              )}
              {isApiKeyLinkEnabled(status) && (
                <Link
                  to='/keys'
                  preload={false}
                  onClick={promptForSignIn}
                  className={cn(
                    buttonVariants(),
                    'gateway-action h-auto min-h-11 max-w-full grow rounded-xl px-4 py-2 text-center font-semibold wrap-anywhere whitespace-normal'
                  )}
                >
                  <KeyRound aria-hidden />
                  {t('Get API Key')}
                </Link>
              )}
            </div>
          </header>

          <article key={selected.id} className='discovery-article min-w-0'>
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
                  className={cn(
                    'text-[15px] leading-7 wrap-anywhere [&_li::marker]:text-brand-accent-ink [&_li]:my-3 [&_li::marker]:font-semibold [&_p]:leading-7',
                    '[&_h1]:mb-6 [&_h1]:text-3xl [&_h1]:tracking-tight [&_h1]:sm:text-[2.375rem] [&_h2]:mt-10 [&_h2]:mb-4 [&_h2]:text-2xl [&_h2]:tracking-tight',
                    '[&_code]:bg-brand-accent-wash [&_code]:text-brand-accent-ink [&_code]:inline-block [&_code]:max-w-full [&_code]:rounded-md [&_code]:text-[0.9em] [&_code]:leading-snug [&_code]:wrap-break-word',
                    '[&_table]:overscroll-x-contain [&_table]:rounded-xl [&_table]:border [&_table]:text-sm [&_th]:border-0 [&_th]:py-3 [&_th]:whitespace-nowrap',
                    '[&_tbody_tr:nth-child(even)]:bg-muted/30 [&_tbody_tr:hover]:bg-brand-accent-wash/45 motion-safe:[&_tbody_tr]:transition-colors',
                    '[&_td]:min-w-24 [&_td]:border-x-0 [&_td]:py-3 [&_td]:align-top [&_td]:leading-6 [&_td:last-child]:min-w-52'
                  )}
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
