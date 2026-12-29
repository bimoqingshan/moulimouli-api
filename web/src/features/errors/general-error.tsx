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
import { ArrowUpRight, RotateCw } from 'lucide-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { ErrorPage } from './error-page'

const FEEDBACK_URL = 'https://github.com/QuantumNous/new-api/issues'

type GeneralErrorProps = React.HTMLAttributes<HTMLDivElement> & {
  minimal?: boolean
  error?: unknown
}

function getHttpStatus(error: unknown): number | undefined {
  if (typeof error !== 'object' || error === null) return undefined
  const response = (error as Record<string, unknown>).response
  if (typeof response !== 'object' || response === null) return undefined
  const status = (response as Record<string, unknown>).status
  return typeof status === 'number' ? status : undefined
}

export function GeneralError({
  className,
  minimal = false,
  error,
}: GeneralErrorProps) {
  const { t } = useTranslation()
  useEffect(() => {
    if (
      !(error instanceof Error) ||
      (error.name !== 'ChunkLoadError' &&
        !/^Loading (CSS )?chunk .+ failed\./.test(error.message))
    ) {
      return
    }

    // Recover only when the failed route is displayed, never on intent preload.
    // Keep the marker across reloads so a persistent failure shows this page.
    try {
      const key = `tanstack_router_reload:${error.message}`
      if (sessionStorage.getItem(key)) return
      sessionStorage.setItem(key, '1')
    } catch {
      // Without a persistent marker, reloading could loop indefinitely.
      return
    }
    window.location.reload()
  }, [error])

  const status = getHttpStatus(error)
  const isRateLimited = status === 429
  const title = isRateLimited
    ? t('Too many requests')
    : t('Oops! Something went wrong')
  const description = isRateLimited
    ? t('Please wait a moment before trying again.')
    : t('Please try again later.')

  if (minimal) {
    return (
      <ErrorState
        title={title}
        description={description}
        className={className}
      />
    )
  }

  return (
    <ErrorPage
      status={status}
      title={title}
      description={description}
      className={className}
      primaryAction={
        error != null &&
        !isRateLimited && (
          <Button
            className='gateway-action h-auto min-h-11 gap-2 px-5 py-2 font-semibold whitespace-normal max-sm:w-full max-sm:max-w-72'
            onClick={() => window.location.reload()}
          >
            <RotateCw aria-hidden />
            {t('Retry')}
          </Button>
        )
      }
      footer={
        <div className='text-muted-foreground max-w-md border-t pt-5 text-sm leading-6 wrap-anywhere'>
          <p>
            {t('If this keeps happening, please report it on GitHub Issues.')}
          </p>
          <a
            href={FEEDBACK_URL}
            target='_blank'
            rel='noopener noreferrer'
            className={cn(
              buttonVariants({ variant: 'link' }),
              'min-h-10 whitespace-normal'
            )}
          >
            {t('Report an issue')}
            <ArrowUpRight aria-hidden />
          </a>
        </div>
      }
    />
  )
}
