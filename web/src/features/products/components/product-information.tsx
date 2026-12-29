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
import { Check, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { IconBadge } from '@/components/ui/icon-badge'
import { cn } from '@/lib/utils'

interface ProductInformationProps {
  slug: 'desktop' | 'aigc'
  features: { icon: LucideIcon; title: string; description: string }[]
  highlights: string[]
  endpoint?: {
    title: string
    description: string
    url: string
    extra: ReactNode
  }
}

export function ProductInformation(props: ProductInformationProps) {
  const { t } = useTranslation()
  const endpoint = props.endpoint
  const split = props.highlights.length > 0 && endpoint

  return (
    <>
      <div className='mt-12 grid gap-x-8 gap-y-7 border-t pt-10 sm:grid-cols-2 lg:mt-16 lg:grid-cols-4 lg:pt-12'>
        {props.features.map((feature) => (
          <section
            key={feature.title}
            className='grid min-w-0 grid-cols-[auto_1fr] items-center gap-x-3 sm:block'
          >
            <IconBadge
              size='lg'
              className={
                props.slug === 'desktop'
                  ? 'bg-brand-accent-wash text-brand-accent-ink'
                  : 'bg-violet-100 text-violet-800 dark:bg-violet-400/15 dark:text-violet-300'
              }
            >
              <feature.icon />
            </IconBadge>
            <h2 className='text-lg leading-snug font-semibold tracking-tight text-balance sm:mt-4'>
              {feature.title}
            </h2>
            <p className='text-muted-foreground col-span-2 mt-2 text-sm leading-6 text-pretty'>
              {feature.description}
            </p>
          </section>
        ))}
      </div>

      {(props.highlights.length > 0 || endpoint) && (
        <div
          className={cn(
            'mt-10 grid gap-8 border-t pt-10 lg:mt-12 lg:pt-12',
            split && 'lg:grid-cols-2 lg:gap-12'
          )}
        >
          {props.highlights.length > 0 && (
            <section>
              <h2 className='display-heading text-2xl'>
                {t('Key highlights')}
              </h2>
              <ul className={cn('mt-5 grid gap-4', !split && 'sm:grid-cols-2')}>
                {props.highlights.map((item) => (
                  <li
                    key={item}
                    className='text-muted-foreground flex items-start gap-3 text-sm leading-6 wrap-anywhere'
                  >
                    <Check
                      className='text-foreground mt-1 size-4 shrink-0'
                      aria-hidden='true'
                    />
                    <span className='text-balance'>{item}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {endpoint && (
            <section className='min-w-0'>
              <h2 className='display-heading text-2xl'>{endpoint.title}</h2>
              <p className='text-muted-foreground mt-3 text-sm leading-6 wrap-anywhere'>
                {endpoint.description}
              </p>
              <div className='bg-card mt-5 flex items-center gap-2 rounded-xl border py-1.5 pr-1.5 pl-4'>
                <code className='min-w-0 flex-1 text-sm wrap-anywhere'>
                  {endpoint.url}
                </code>
                <CopyButton
                  value={endpoint.url}
                  variant='secondary'
                  size='default'
                  className='h-10'
                  tooltip={t('Copy')}
                  successTooltip={t('Copied')}
                >
                  {t('Copy')}
                </CopyButton>
              </div>
              {endpoint.extra}
            </section>
          )}
        </div>
      )}
    </>
  )
}
