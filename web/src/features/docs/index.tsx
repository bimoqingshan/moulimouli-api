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
import { SearchIcon } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { MouliLogoMark } from '@/components/brand'
import { CopyButton } from '@/components/copy-button'
import { PublicLayout } from '@/components/layout'
import { Input } from '@/components/ui/input'
import { Markdown } from '@/components/ui/markdown'
import { useStatus } from '@/hooks/use-status'
import { cn } from '@/lib/utils'

import { legacyOperationAliases, referenceGroups } from './reference'

const GROUP_DOT_COLORS: Record<string, string> = {
  'Quick Start': 'var(--brand-accent)',
  Text: 'var(--brand-accent)',
  Images: '#fbbf24',
  Video: '#d9854f',
  Audio: '#6ee7b7',
  Music: '#7dd3fc',
}

export function Docs() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { operation } = useSearch({ from: '/docs/' })
  const [filterText, setFilterText] = useState('')
  const resolvedOperation = operation
    ? (legacyOperationAliases[operation] ?? operation)
    : undefined
  const selected =
    referenceGroups
      .flatMap((group) => group.articles)
      .find(({ id }) => id === resolvedOperation) ??
    referenceGroups[0].articles[0]
  const gatewayAddress =
    (status?.data?.server_address as string | undefined)
      ?.trim()
      .replace(/\/+$/, '') || window.location.origin
  const sections = selected.body.split(/^```bash\n([\s\S]*?)^```[ \t]*$/gm)
  const normalizedFilter = filterText.trim().toLowerCase()
  const filteredGroups = normalizedFilter
    ? referenceGroups
        .map((group) => ({
          ...group,
          articles: group.articles.filter(
            (article) =>
              article.title.toLowerCase().includes(normalizedFilter) ||
              article.id.toLowerCase().includes(normalizedFilter)
          ),
        }))
        .filter((group) => group.articles.length > 0)
    : referenceGroups

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto max-w-[1320px] space-y-10 px-4 pt-24 pb-16 sm:px-6 lg:px-8'>
        <header className='orbis-dot-grid border-border/80 bg-card/60 flex flex-col items-center rounded-[24px] border px-6 py-12 text-center sm:py-16'>
          <span className='border-border/80 bg-secondary/70 text-muted-foreground mb-4 inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium'>
            <span
              aria-hidden='true'
              className='orbis-active-dot size-1.5 rounded-full'
            />
            {t('Docs')}
          </span>
          <h1 className='display-heading text-3xl font-semibold tracking-tight sm:text-5xl'>
            {t('API Reference')}
          </h1>
          <div className='border-border/80 bg-background/70 mt-4 inline-flex max-w-full items-center gap-2 rounded-full border py-1 pr-1.5 pl-4 text-xs'>
            <span className='text-muted-foreground shrink-0'>
              {t('Base URL')}
            </span>
            <code className='text-foreground truncate font-mono'>
              {gatewayAddress}
            </code>
            <CopyButton
              value={gatewayAddress}
              size='sm'
              className='rounded-full'
            />
          </div>
          <div className='relative mt-7 w-full max-w-lg'>
            <MouliLogoMark
              className='text-foreground pointer-events-none absolute -top-6 right-5 z-10 h-7 w-8'
              alt='MouliMouli'
            />
            <SearchIcon
              aria-hidden='true'
              className='text-muted-foreground pointer-events-none absolute top-1/2 left-4 size-4 -translate-y-1/2'
            />
            <Input
              type='search'
              value={filterText}
              onChange={(event) => setFilterText(event.currentTarget.value)}
              placeholder={t('Filter documentation...')}
              aria-label={t('Filter documentation...')}
              className='bg-background/85 border-border/80 h-11 rounded-full pl-11 pr-4 text-sm backdrop-blur-md'
            />
          </div>
        </header>

        <div className='grid items-start gap-8 md:grid-cols-[15rem_minmax(0,1fr)]'>
          <nav
            aria-label={t('API Reference')}
            className='grid max-h-[50vh] grid-cols-2 gap-4 overflow-y-auto border-b pb-4 sm:grid-cols-3 md:sticky md:top-24 md:max-h-[calc(100vh-8rem)] md:grid-cols-1 md:border-r md:border-b-0 md:pr-5'
          >
            {filteredGroups.map((group) => (
              <div key={group.title} className='min-w-0'>
                <h2 className='text-muted-foreground flex items-center gap-2 px-2.5 py-1.5 text-xs font-semibold'>
                  <span
                    aria-hidden='true'
                    className='size-1.5 shrink-0 rounded-full'
                    style={{
                      backgroundColor:
                        GROUP_DOT_COLORS[group.title] ?? 'var(--brand-accent)',
                    }}
                  />
                  <span>{t(group.title)}</span>
                </h2>
                <ul className='space-y-0.5'>
                  {group.articles.map((article) => (
                    <li key={article.id}>
                      <Link
                        to='/docs'
                        search={{ operation: article.id }}
                        aria-current={
                          selected.id === article.id ? 'page' : undefined
                        }
                        className={cn(
                          'flex items-center justify-between rounded-xl px-2.5 py-2 text-sm wrap-break-word transition-colors',
                          selected.id === article.id
                            ? 'bg-secondary text-foreground font-medium'
                            : 'text-muted-foreground hover:bg-muted/70 hover:text-foreground'
                        )}
                      >
                        <span>{article.title}</span>
                        {selected.id === article.id && (
                          <span
                            aria-hidden='true'
                            className='orbis-active-dot size-1.5 shrink-0 rounded-full'
                          />
                        )}
                      </Link>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </nav>
          <article key={selected.id} className='min-w-0'>
            {selected !== referenceGroups[0].articles[0] && (
              <p className='text-muted-foreground mb-5 text-sm'>
                <code>$BASE_URL</code> · <code>$API_KEY</code> ·{' '}
                <Link
                  to='/docs'
                  className='text-[var(--brand-accent-ink)] underline-offset-4 hover:underline'
                >
                  {t('footer.columns.docs.links.quickStart')}
                </Link>
              </p>
            )}
            {sections.map((section, index) => {
              const sectionKey = `${selected.id}-${index}`
              if (index % 2 === 1) {
                return (
                  <div
                    key={sectionKey}
                    className='border-border/80 bg-card my-5 overflow-hidden rounded-2xl border'
                  >
                    <div className='border-border/70 flex items-center justify-between border-b px-4 py-2'>
                      <div className='flex items-center gap-2'>
                        <span className='flex items-center gap-1.5' aria-hidden='true'>
                          <span className='size-2.5 rounded-full bg-rose-500/70' />
                          <span className='size-2.5 rounded-full bg-amber-400/70' />
                          <span className='size-2.5 rounded-full bg-emerald-400/70' />
                        </span>
                        <span className='text-muted-foreground ml-1 font-mono text-xs'>
                          cURL
                        </span>
                      </div>
                      <CopyButton
                        value={section.trimEnd()}
                        size='sm'
                        className='rounded-full'
                      >
                        {t('Copy')}
                      </CopyButton>
                    </div>
                    <pre className='overflow-x-auto p-4 font-mono text-xs leading-relaxed sm:text-sm'>
                      <code>{section.trimEnd()}</code>
                    </pre>
                  </div>
                )
              }
              if (!section.trim()) return null
              return (
                <Markdown
                  key={sectionKey}
                  className='text-sm leading-relaxed'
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
