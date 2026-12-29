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
import { Link } from '@tanstack/react-router'
import { ArrowLeft, Clapperboard, Film, Image, Layers } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { buttonVariants } from '@/components/ui/button'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { ProductStatus } from '../api'
import { ProductArtwork } from '../product-icon'
import { ProductStatusLabel } from './product-status'

interface ProductHeroPreviewProps {
  slug: 'desktop' | 'aigc'
  title: string
  status: ProductStatus
  description: string
  children: ReactNode
}

export function ProductHeroPreview(props: ProductHeroPreviewProps) {
  const { t } = useTranslation()
  const tools =
    props.slug === 'desktop'
      ? ['OpenAI', 'Claude', 'Gemini'].map((name) => ({
          label: name,
          icon: getLobeIcon(name, 18),
        }))
      : [
          { label: t('Storyboard'), icon: <Clapperboard className='size-4' /> },
          { label: t('Canvas'), icon: <Layers className='size-4' /> },
          { label: t('Image'), icon: <Image className='size-4' /> },
          { label: t('Video'), icon: <Film className='size-4' /> },
        ]

  return (
    <header className='grid gap-y-4 lg:grid-cols-2 lg:gap-x-12'>
      <div className='flex flex-wrap items-center justify-between gap-3 lg:justify-start lg:self-end'>
        <Link
          to='/products'
          className='text-muted-foreground hover:text-foreground inline-flex min-h-10 items-center gap-2 rounded-sm text-sm font-medium'
        >
          <ArrowLeft className='size-4' aria-hidden='true' />
          {t('View all products')}
        </Link>
        <span
          className='bg-border hidden h-4 w-px lg:block'
          aria-hidden='true'
        />
        <ProductStatusLabel status={props.status} />
      </div>
      <ProductArtwork
        slug={props.slug}
        className='aspect-2/1 w-full self-center rounded-3xl lg:col-start-2 lg:row-span-2 lg:row-start-1 lg:aspect-[1.75]'
      />
      <div className='@container mt-2 min-w-0 lg:mt-0 lg:self-start'>
        <h1 className='display-heading text-[clamp(1.875rem,8.7vw,3.5rem)] leading-[1.1] text-balance wrap-anywhere lg:text-[clamp(2.75rem,4.35vw,3.5rem)]'>
          {props.title}
        </h1>
        <p className='text-muted-foreground mt-4 max-w-xl text-base leading-relaxed text-balance wrap-anywhere sm:text-lg'>
          {props.description}
        </p>
        <ul className='text-muted-foreground mt-5 flex flex-wrap gap-x-5 gap-y-2 text-sm'>
          {tools.map((tool) => (
            <li key={tool.label} className='flex items-center gap-1.5'>
              <span aria-hidden='true'>{tool.icon}</span>
              {tool.label}
            </li>
          ))}
        </ul>
        <div className='mt-7 flex flex-wrap gap-2.5 *:h-auto *:min-h-11 *:max-w-full *:min-w-0 *:flex-auto *:rounded-xl *:px-4 *:py-2.5 *:text-center *:whitespace-normal sm:mt-8 @lg:*:flex-none @max-lg:[&>:first-child]:basis-full'>
          {props.children}
          <Link
            to='/pricing'
            className={cn(buttonVariants({ variant: 'outline' }))}
          >
            {t('Browse Model Square')}
          </Link>
        </div>
      </div>
    </header>
  )
}
