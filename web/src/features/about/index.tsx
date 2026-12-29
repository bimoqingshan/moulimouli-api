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

import { MouliBrandLogo } from '@/components/brand'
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
  const { systemName, logo, loading, logoLoaded } = useSystemConfig()
  const docs = getDocumentationUrl(status)
  const pricing = useTopNavLinks().find((link) => link.href === '/pricing')
  const currentYear = new Date().getFullYear()

  return (
    <div className='mx-auto max-w-3xl px-1 pt-12 pb-8 text-center wrap-anywhere sm:pt-20'>
      <div className='mx-auto flex max-w-2xl flex-col items-center gap-6'>
        <div className='bg-card grid size-20 place-items-center rounded-3xl border shadow-xs'>
          <MouliBrandLogo
            src={logo}
            alt=''
            loading={loading}
            logoLoaded={logoLoaded}
            className='size-14 rounded-xl object-contain'
          />
        </div>
        <div>
          <div className='text-brand-accent-ink text-sm font-medium'>
            {t('Unified AI gateway')}
          </div>
          <h1 className='display-heading mt-3 text-4xl text-balance sm:text-5xl'>
            {systemName}
          </h1>
          <p className='text-muted-foreground mx-auto mt-5 max-w-xl text-base leading-8 text-pretty sm:text-lg'>
            {t(
              'Use one key for text, images, video, audio and music. Keep your OpenAI SDK and switch between compatible models by changing the model ID.'
            )}
          </p>
        </div>
        {(docs || (pricing && !pricing.requiresAuth)) && (
          <div className='flex flex-wrap justify-center gap-3'>
            {docs && (
              <DocumentationLink
                href={docs}
                className={buttonVariants({
                  size: 'lg',
                  className: 'gateway-action h-11 px-5',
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
                  className: 'h-11 px-5',
                })}
              >
                {t('View Pricing')}
                <ArrowRight aria-hidden='true' />
              </Link>
            )}
          </div>
        )}
        <div className='text-muted-foreground mt-6 w-full space-y-2 border-t pt-7 text-sm leading-relaxed [&_a]:underline-offset-4'>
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
        </div>
      </div>
    </div>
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
      <PublicLayout>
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
