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
import { ArrowUpRight, FileText } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { RichContent } from '@/components/rich-content'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { isHttpUrl, isLikelyHtml } from '@/lib/content-format'

import type { LegalDocumentResponse } from './types'

type LegalDocumentProps = {
  title: string
  queryKey: string
  fetchDocument: () => Promise<LegalDocumentResponse>
  emptyMessage: string
}

export function LegalDocument({
  title,
  queryKey,
  fetchDocument,
  emptyMessage,
}: LegalDocumentProps) {
  const { t } = useTranslation()
  const destinationId = useId()
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: [queryKey],
    queryFn: fetchDocument,
    staleTime: 10 * 60 * 1000,
  })

  const rawContent = data?.data?.trim() ?? ''
  const hasContent = rawContent.length > 0
  const isUrl = hasContent && isHttpUrl(rawContent)
  const contentIsHtml = hasContent && isLikelyHtml(rawContent)
  const success = data?.success ?? false

  if (isLoading) {
    return (
      <PublicLayout>
        <div
          role='status'
          className='mx-auto flex max-w-3xl flex-col gap-4 py-12'
        >
          <span className='sr-only'>{t('Loading...')}</span>
          <Skeleton className='h-8 w-[45%]' />
          <Skeleton className='h-4 w-full' />
          <Skeleton className='h-4 w-[90%]' />
          <Skeleton className='h-4 w-[80%]' />
        </div>
      </PublicLayout>
    )
  }

  if ((isError && !data) || !success) {
    return (
      <PublicLayout>
        <ErrorState
          title={title}
          description={data?.message || t('Unable to load this page')}
          onRetry={() => void refetch()}
        />
      </PublicLayout>
    )
  }

  if (!hasContent) {
    return (
      <PublicLayout>
        <div className='mx-auto max-w-2xl py-12'>
          <EmptyState
            bordered
            title={title}
            description={data?.message || emptyMessage}
          />
        </div>
      </PublicLayout>
    )
  }

  if (isUrl) {
    return (
      <PublicLayout>
        <div className='mx-auto max-w-2xl py-12'>
          <Card
            data-card-hover='false'
            className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1 gap-5 rounded-3xl py-6 sm:py-8'
          >
            <CardHeader className='flex items-center gap-3 px-5 sm:px-8'>
              <IconBadge
                size='lg'
                className='bg-brand-accent-wash text-brand-accent-ink'
              >
                <FileText />
              </IconBadge>
              <h1 className='display-heading min-w-0 text-2xl text-balance wrap-anywhere sm:text-3xl'>
                {title}
              </h1>
            </CardHeader>
            <CardContent className='space-y-6 px-5 sm:px-8'>
              <p
                id={destinationId}
                className='bg-muted/50 rounded-xl border px-4 py-3 font-mono text-sm leading-relaxed wrap-anywhere'
              >
                {rawContent}
              </p>
              <a
                href={rawContent}
                aria-describedby={destinationId}
                target='_blank'
                rel='noopener noreferrer'
                className={buttonVariants({
                  variant: 'brand',
                  className:
                    'h-auto min-h-11 max-w-full rounded-xl px-4 py-2 text-center wrap-anywhere whitespace-normal max-sm:w-full',
                })}
              >
                {t('View document')}{' '}
                <ArrowUpRight
                  aria-hidden='true'
                  className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5 motion-safe:group-hover/button:-translate-y-0.5'
                />
                <span className='sr-only'>{t('Open in new tab')}</span>
              </a>
            </CardContent>
          </Card>
        </div>
      </PublicLayout>
    )
  }

  return (
    <PublicLayout showMainContainer={!contentIsHtml}>
      {contentIsHtml ? (
        <main className='pt-16 lg:pt-18'>
          <RichContent
            mode='html'
            htmlVariant='isolated'
            content={rawContent}
          />
        </main>
      ) : (
        <article className='mx-auto max-w-3xl space-y-7 py-8 wrap-anywhere sm:py-14'>
          <div className='space-y-2'>
            <h1 className='display-heading border-b pb-6 text-3xl text-balance sm:text-4xl'>
              {title}
              <span className='gateway-stop' aria-hidden='true' />
            </h1>
          </div>

          <RichContent
            mode='markdown'
            content={rawContent}
            className='prose-neutral dark:prose-invert max-w-none leading-8 [&_a]:underline-offset-4 [&_h2]:scroll-mt-24 [&_h2]:tracking-tight [&_h3]:scroll-mt-24 [&_h3]:tracking-tight'
          />
        </article>
      )}
    </PublicLayout>
  )
}
