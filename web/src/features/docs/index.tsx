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
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { PublicLayout } from '@/components/layout'
import { Markdown } from '@/components/ui/markdown'
import { useStatus } from '@/hooks/use-status'
import { cn } from '@/lib/utils'

import { referenceGroups } from './reference'

export function Docs() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { operation } = useSearch({ from: '/docs/' })
  const selected =
    referenceGroups
      .flatMap((group) => group.articles)
      .find(({ id }) => id === operation) ?? referenceGroups[0].articles[0]
  const gatewayAddress =
    (status?.data?.server_address as string | undefined)
      ?.trim()
      .replace(/\/+$/, '') || window.location.origin
  const sections = selected.body.split(/^```bash\n([\s\S]*?)^```[ \t]*$/gm)

  return (
    <PublicLayout>
      <main className='mx-auto max-w-7xl space-y-6 px-4 py-8 pt-20 sm:px-6'>
        <header className='space-y-2'>
          <h1 className='text-3xl font-semibold tracking-tight'>
            {t('API Reference')}
          </h1>
          <p className='text-muted-foreground text-sm break-all'>
            {t('Base URL')} <code>{gatewayAddress}</code>
          </p>
        </header>
        <div className='grid items-start gap-6 md:grid-cols-[13.5rem_minmax(0,1fr)]'>
          <nav
            aria-label={t('API Reference')}
            className='grid max-h-[50vh] grid-cols-2 gap-4 overflow-y-auto border-b pb-4 sm:grid-cols-4 md:sticky md:top-24 md:max-h-[calc(100vh-8rem)] md:grid-cols-1 md:border-r md:border-b-0 md:pr-4'
          >
            {referenceGroups.map((group) => (
              <div key={group.title} className='min-w-0'>
                <h2 className='text-muted-foreground px-2 py-1 text-xs font-semibold'>
                  {t(group.title)}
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
                          'block rounded-md px-2 py-1.5 text-sm wrap-break-word hover:bg-muted',
                          selected.id === article.id &&
                            'bg-muted font-medium text-foreground'
                        )}
                      >
                        {article.title}
                      </Link>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </nav>
          <article key={selected.id} className='min-w-0'>
            {selected !== referenceGroups[0].articles[0] && (
              <p className='text-muted-foreground mb-4 text-sm'>
                <code>$BASE_URL</code> · <code>$API_KEY</code> ·{' '}
                <Link
                  to='/docs'
                  className='text-primary underline-offset-4 hover:underline'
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
                    className='bg-muted/50 my-4 overflow-hidden rounded-lg border'
                  >
                    <div className='flex items-center justify-between border-b px-3 py-1'>
                      <span className='text-muted-foreground font-mono text-xs'>
                        cURL
                      </span>
                      <CopyButton value={section.trimEnd()} size='sm'>
                        {t('Copy')}
                      </CopyButton>
                    </div>
                    <pre className='overflow-x-auto p-3 text-sm'>
                      <code>{section.trimEnd()}</code>
                    </pre>
                  </div>
                )
              }
              if (!section.trim()) return null
              return (
                <Markdown
                  key={sectionKey}
                  className='text-sm'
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
