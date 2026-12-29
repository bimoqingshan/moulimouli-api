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
import { ArrowRight, BookOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import aboutScene from '@/assets/scenes/about.webp'
import { DocumentationLink } from '@/components/documentation-link'
import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { RichContent } from '@/components/rich-content'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { getDocumentationUrl, useTopNavLinks } from '@/hooks/use-top-nav-links'
import { isHttpUrl, isLikelyHtml } from '@/lib/content-format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getAboutContent } from './api'

function EmptyAboutState() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { systemName } = useSystemConfig()
  const docs = getDocumentationUrl(status)
  const pricing = useTopNavLinks().find((link) => link.href === '/pricing')
  const currentYear = new Date().getFullYear()

  return (
    <main className='mx-auto w-full max-w-[1248px] px-5 pt-26 pb-16 wrap-anywhere sm:px-8 sm:pt-32 lg:pt-40'>
      <section className='grid items-center gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] lg:gap-12'>
        <div className='mx-auto flex max-w-xl min-w-0 flex-col items-center text-center lg:items-start lg:text-start'>
          <div className='inline-flex items-center gap-2.5 text-sm font-medium'>
            <span aria-hidden='true' className='gateway-mark' />
            {t('Unified AI gateway')}
          </div>
          <h1 className='display-heading mt-4 max-w-full text-[clamp(2.25rem,5vw,4rem)] leading-[1.1] text-balance'>
            {systemName}
            <span aria-hidden='true' className='gateway-stop' />
          </h1>
          <p className='text-muted-foreground mt-5 text-base leading-relaxed text-pretty sm:text-lg'>
            {t(
              'Use one key for text, images, video, audio and music. Keep your OpenAI SDK and switch between compatible models by changing the model ID.'
            )}
          </p>
          {(docs || (pricing && !pricing.requiresAuth)) && (
            <div className='mt-7 flex max-w-full flex-wrap justify-center gap-3 lg:justify-start'>
              {docs && (
                <DocumentationLink
                  href={docs}
                  className={buttonVariants({
                    size: 'lg',
                    className:
                      'gateway-action h-auto min-h-11 max-w-full rounded-xl px-5 py-2 whitespace-normal',
                  })}
                >
                  <BookOpen aria-hidden='true' />
                  {t('Quick Integration')}
                </DocumentationLink>
              )}
              {pricing && !pricing.requiresAuth && (
                <Link
                  to='/pricing'
                  className={buttonVariants({
                    variant: 'outline',
                    size: 'lg',
                    className:
                      'h-auto min-h-11 max-w-full rounded-xl px-5 py-2 whitespace-normal',
                  })}
                >
                  {t('View Pricing')}
                  <ArrowRight
                    aria-hidden='true'
                    className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-1'
                  />
                </Link>
              )}
            </div>
          )}
        </div>
        <div className='bg-brand-accent-wash motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 mx-auto w-full max-w-2xl overflow-hidden rounded-3xl motion-safe:duration-500'>
          <img
            src={aboutScene}
            alt=''
            width={1774}
            height={887}
            className='aspect-2/1 w-full object-cover dark:brightness-90'
          />
        </div>
      </section>
      <footer className='text-muted-foreground [&_a]:hover:text-brand-accent-ink mt-10 grid gap-2 border-t pt-7 text-center text-sm leading-relaxed sm:mt-16 lg:mt-24 [&_a]:underline-offset-4 [&_a]:focus-visible:underline [&_a]:motion-safe:transition-colors'>
        <p>
          {t('New API Project Repository:')}{' '}
          <a
            href='https://github.com/QuantumNous/new-api'
            target='_blank'
            rel='noopener noreferrer'
            className='text-primary hover:underline'
          >
            {t('https://github.com/QuantumNous/new-api')}
          </a>
        </p>
        <p className='text-muted-foreground'>
          <a
            href='https://github.com/QuantumNous/new-api'
            target='_blank'
            rel='noopener noreferrer'
            className='text-primary hover:underline'
          >
            {t('NewAPI')}
          </a>{' '}
          © {currentYear}{' '}
          <a
            href='https://github.com/QuantumNous'
            target='_blank'
            rel='noopener noreferrer'
            className='text-primary hover:underline'
          >
            {t('QuantumNous')}
          </a>{' '}
          {t('| Based on')}{' '}
          <a
            href='https://github.com/songquanpeng/one-api'
            target='_blank'
            rel='noopener noreferrer'
            className='text-primary hover:underline'
          >
            {t('One API')}
          </a>{' '}
          © 2023{' '}
          <a
            href='https://github.com/songquanpeng'
            target='_blank'
            rel='noopener noreferrer'
            className='text-primary hover:underline'
          >
            {t('JustSong')}
          </a>
        </p>
        <p className='text-muted-foreground'>
          {t('This project must be used in compliance with the')}{' '}
          <a
            href='https://github.com/QuantumNous/new-api/blob/main/LICENSE'
            target='_blank'
            rel='noopener noreferrer'
            className='text-primary hover:underline'
          >
            {t('AGPL v3.0 License')}
          </a>
          .
        </p>
      </footer>
    </main>
  )
}

export function About() {
  const { t } = useTranslation()
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['about-content'],
    queryFn: async () => requireServerSuccess(await getAboutContent()),
  })

  const rawContent = data?.data?.trim() ?? ''
  const hasContent = rawContent.length > 0
  const isUrl = hasContent && isHttpUrl(rawContent)
  const contentIsHtml = hasContent && isLikelyHtml(rawContent)

  if (isLoading) {
    return (
      <PublicLayout>
        <div className='mx-auto flex max-w-4xl flex-col gap-4 py-12'>
          <Skeleton className='h-8 w-[45%]' />
          <Skeleton className='h-4 w-full' />
          <Skeleton className='h-4 w-[90%]' />
          <Skeleton className='h-4 w-[80%]' />
        </div>
      </PublicLayout>
    )
  }

  if (isError && !data) {
    return (
      <PublicLayout>
        <ErrorState
          title={t('Unable to load this page')}
          onRetry={() => void refetch()}
        />
      </PublicLayout>
    )
  }

  if (!hasContent) {
    return (
      <PublicLayout showMainContainer={false}>
        <EmptyAboutState />
      </PublicLayout>
    )
  }

  if (isUrl) {
    return (
      <PublicLayout showMainContainer={false}>
        <main className='h-dvh pt-16 lg:pt-18'>
          <iframe
            src={rawContent}
            className='block size-full border-0'
            title={t('About')}
            sandbox='allow-forms allow-popups allow-popups-to-escape-sandbox allow-scripts'
          />
        </main>
      </PublicLayout>
    )
  }

  if (contentIsHtml) {
    return (
      <PublicLayout showMainContainer={false}>
        <main className='pt-16 lg:pt-18'>
          <RichContent
            mode='html'
            htmlVariant='isolated'
            content={rawContent}
            className='prose-neutral dark:prose-invert max-w-none'
          />
        </main>
      </PublicLayout>
    )
  }

  return (
    <PublicLayout>
      <div className='mx-auto max-w-3xl py-8 wrap-anywhere sm:py-14'>
        <RichContent
          mode='markdown'
          content={rawContent}
          className='prose-neutral dark:prose-invert max-w-none'
        />
      </div>
    </PublicLayout>
  )
}
