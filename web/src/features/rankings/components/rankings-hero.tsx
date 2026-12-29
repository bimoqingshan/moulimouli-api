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

import { buttonVariants } from '@/components/ui/button'
import { TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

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
    <header className='min-w-0'>
      <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-2'>
        <h1 className='display-heading text-foreground text-[2rem] leading-tight font-semibold tracking-tight sm:text-[2.625rem]'>
          {t('Rankings')}
          <span aria-hidden='true' className='gateway-stop' />
        </h1>
        {pricingEnabled && (
          <Link
            to='/pricing'
            className={cn(buttonVariants(), 'h-10 gap-2 px-4')}
          >
            {t('View Pricing')}
            <ArrowUpRight aria-hidden='true' />
          </Link>
        )}
      </div>
      <p className='text-muted-foreground mt-2 mb-4 max-w-xl text-sm leading-relaxed sm:mb-6'>
        {t(
          'Compare token usage, provider share, and changes in model rankings.'
        )}
      </p>
      <TabsList
        aria-label={t('Period')}
        className='grid w-full min-w-0 grid-cols-4 gap-1 group-data-horizontal/tabs:h-auto sm:w-auto'
      >
        {props.periods.map((value) => (
          <TabsTrigger
            value={value}
            key={value}
            className='h-auto min-h-9 min-w-0 px-1 text-xs leading-tight wrap-anywhere whitespace-normal sm:px-5 sm:text-sm'
          >
            {labels[value]}
          </TabsTrigger>
        ))}
      </TabsList>
    </header>
  )
}
