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
import { Link, useCanGoBack, useRouter } from '@tanstack/react-router'
import { ArrowLeft, Home, TriangleAlert } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import errorScene from '@/assets/scenes/error.webp'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
} from '@/components/ui/empty'
import { cn } from '@/lib/utils'

type ErrorPageProps = {
  status?: number
  title: string
  description: string
  primaryAction?: ReactNode
  footer?: ReactNode
  className?: string
}

export function ErrorPage(props: ErrorPageProps) {
  const { t } = useTranslation()
  const { history } = useRouter()
  const canGoBack = useCanGoBack()
  const titleId = useId()
  const Title = props.status === undefined ? 'h1' : 'h2'

  return (
    <div
      role='region'
      aria-labelledby={titleId}
      className={cn(
        'gateway-public bg-background text-foreground h-svh w-full overflow-y-auto',
        props.className
      )}
    >
      <Empty className='mx-auto min-h-full max-w-6xl gap-6 px-5 py-8 sm:px-8 lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] lg:gap-14 lg:py-16'>
        <EmptyMedia className='bg-muted motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 mb-0 w-full max-w-md overflow-hidden rounded-3xl motion-safe:duration-500 lg:order-last lg:max-w-none'>
          <img
            src={errorScene}
            alt=''
            width={1774}
            height={887}
            className='aspect-2/1 w-full object-cover dark:brightness-85'
          />
        </EmptyMedia>
        <div className='flex w-full min-w-0 flex-col items-center gap-6 lg:items-start lg:text-start'>
          <EmptyHeader className='w-full max-w-xl gap-3 lg:items-start'>
            {props.status !== undefined ? (
              <h1 className='display-heading text-[clamp(4rem,12vw,8rem)] leading-none tabular-nums'>
                {props.status}
                <span aria-hidden='true' className='gateway-stop' />
              </h1>
            ) : (
              <EmptyMedia variant='icon' className='size-12 rounded-2xl'>
                <TriangleAlert aria-hidden className='size-6' />
              </EmptyMedia>
            )}
            <Title
              id={titleId}
              className='display-heading text-2xl leading-tight wrap-anywhere sm:text-3xl lg:text-4xl'
            >
              {props.title}
            </Title>
            <EmptyDescription className='max-w-md text-base leading-7 text-pretty wrap-anywhere'>
              {props.description}
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent className='max-w-full sm:flex-row sm:flex-wrap sm:justify-center lg:justify-start'>
            {props.primaryAction}
            <Link
              to='/'
              replace
              className={cn(
                buttonVariants({
                  variant: props.primaryAction ? 'outline' : 'default',
                }),
                'h-auto min-h-11 gap-2 px-5 py-2 whitespace-normal max-sm:w-full max-sm:max-w-72',
                !props.primaryAction && 'gateway-action font-semibold'
              )}
            >
              <Home aria-hidden />
              {t('Back to Home')}
            </Link>
            {canGoBack && (
              <Button
                variant='ghost'
                className='h-auto min-h-11 gap-2 px-5 py-2 whitespace-normal max-sm:w-full max-sm:max-w-72'
                onClick={() => history.back()}
              >
                <ArrowLeft
                  aria-hidden
                  className='motion-safe:transition-transform motion-safe:group-hover/button:-translate-x-1'
                />
                {t('Go Back')}
              </Button>
            )}
          </EmptyContent>
          {props.footer}
        </div>
      </Empty>
    </div>
  )
}
