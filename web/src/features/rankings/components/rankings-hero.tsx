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
import { ArrowUpRight } from 'lucide-react'
import { useContext } from 'react'
import { useTranslation } from 'react-i18next'

import rankingsScene from '@/assets/scenes/rankings-cutout.webp'
import { TabsList, TabsTrigger } from '@/components/ui/tabs'

import { PricingLinksEnabled } from '../lib/pricing-links'
import type { RankingPeriod } from '../types'

export function RankingsHero(props: { periods: RankingPeriod[] }) {
  const { t } = useTranslation()
  const pricingEnabled = useContext(PricingLinksEnabled)
  const labels = {
    today: t('24 hours'),
    week: t('7 days'),
    month: t('30 days'),
    year: t('365 days'),
  }
  return (
    <header className='min-w-0 space-y-4'>
      <div className='discovery-cover rounded-3xl border p-5 shadow-xs [--scene-color:#ffa360] sm:p-6 md:flex md:min-h-40 md:flex-col md:justify-center md:py-8 md:pe-[min(32%,19rem)] lg:ps-8'>
        <img
          src={rankingsScene}
          width={384}
          height={384}
          className='discovery-art end-4 top-2 -z-10 size-14 drop-shadow-md sm:end-6 sm:size-15 md:end-[min(7%,5rem)] md:top-1/2 md:size-34 md:-translate-y-1/2 dark:brightness-90'
          alt=''
        />
        <h1 className='display-heading'>
          {t('Rankings')}
          <span aria-hidden='true' className='gateway-stop' />
        </h1>
        <p className='text-muted-foreground mt-4 text-sm leading-relaxed text-pretty sm:text-[15px] md:mt-3'>
          {t(
            'Compare token usage, provider share, and changes in model rankings.'
          )}{' '}
          {pricingEnabled && (
            <Link
              to='/pricing'
              className='group/pricing text-brand-accent-ink focus-visible:ring-ring/50 inline-flex items-center gap-0.5 rounded-sm font-semibold whitespace-nowrap underline-offset-4 hover:underline focus-visible:ring-2'
            >
              {t('View Pricing')}
              <ArrowUpRight
                aria-hidden='true'
                className='size-4 motion-safe:transition-transform motion-safe:group-hover/pricing:translate-x-0.5 motion-safe:group-hover/pricing:-translate-y-0.5'
              />
            </Link>
          )}
        </p>
      </div>
      <TabsList
        aria-label={t('Period')}
        className='bg-muted/70 grid w-full min-w-0 grid-cols-4 gap-1 rounded-2xl group-data-horizontal/tabs:h-auto'
      >
        {props.periods.map((value) => (
          <TabsTrigger
            value={value}
            key={value}
            className='data-active:bg-card data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-auto min-h-11 min-w-0 rounded-xl px-1 text-[13px] leading-tight wrap-anywhere whitespace-normal data-active:font-semibold sm:px-5 sm:text-sm'
          >
            {labels[value]}
          </TabsTrigger>
        ))}
      </TabsList>
    </header>
  )
}
