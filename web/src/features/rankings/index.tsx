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
import { useNavigate, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { useStatus } from '@/hooks/use-status'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  MarketShareSection,
  ModelsSection,
  PulseSection,
  RankingsHero,
} from './components'
import { useRankings } from './hooks/use-rankings'
import { PricingLinksEnabled } from './lib/pricing-links'
import type { RankingPeriod } from './types'

const periods: RankingPeriod[] = ['today', 'week', 'month', 'year']

export function Rankings() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const pricingEnabled = getModuleAccessFromStatus(status, 'pricing').enabled
  const { period = 'week' } = useSearch({ from: '/rankings/' })
  const navigate = useNavigate({ from: '/rankings/' })
  const rankingsQuery = useRankings(period)
  const snapshot = rankingsQuery.data?.data

  let rankingsContent: React.ReactNode
  if (rankingsQuery.isLoading) {
    rankingsContent = (
      <div role='status' className='space-y-5'>
        <span className='sr-only'>{t('Loading...')}</span>
        <Skeleton className='h-72 rounded-2xl' />
        <div className='grid gap-4 md:grid-cols-2'>
          {['first', 'second', 'third', 'fourth'].map((item) => (
            <Skeleton key={item} className='h-16 rounded-xl' />
          ))}
        </div>
      </div>
    )
  } else if (!snapshot) {
    rankingsContent = (
      <ErrorState
        className='bg-card rounded-2xl border'
        title={t('Unable to load rankings')}
        description={getServerErrorMessage(
          rankingsQuery.error,
          t('Unable to load rankings data')
        )}
        onRetry={() => void rankingsQuery.refetch()}
      />
    )
  } else if (
    !snapshot.models.length &&
    !snapshot.vendors.length &&
    !snapshot.top_movers.length &&
    !snapshot.top_droppers.length &&
    !snapshot.models_history.models.length &&
    !snapshot.vendor_share_history.vendors.length &&
    !snapshot.models_history.points.length &&
    !snapshot.vendor_share_history.points.length
  ) {
    rankingsContent = (
      <div role='status'>
        <EmptyState
          bordered
          className='bg-card min-h-72 rounded-3xl [&_[data-slot=empty-title]]:text-lg'
          title={t('No usage in this period')}
          description={t('Choose another period to check for activity.')}
        />
      </div>
    )
  } else {
    rankingsContent = (
      <>
        <ModelsSection
          history={snapshot.models_history}
          rows={snapshot.models}
          period={period}
        />
        <MarketShareSection
          history={snapshot.vendor_share_history}
          rows={snapshot.vendors}
          period={period}
        />
        <PulseSection
          movers={snapshot.top_movers}
          droppers={snapshot.top_droppers}
        />
      </>
    )
  }

  return (
    <PublicLayout showMainContainer={false}>
      <main className='mx-auto w-full max-w-7xl px-5 pt-24 pb-12 sm:px-8 sm:pt-28'>
        <PageTransition>
          <PricingLinksEnabled value={pricingEnabled}>
            <Tabs
              value={period}
              className='min-w-0 gap-5 sm:gap-6'
              onValueChange={(value) => {
                const next = periods.find((key) => key === value)
                if (!next || next === period) return
                void navigate({
                  to: '/rankings',
                  search: (prev) => ({ ...prev, period: next }),
                  resetScroll: false,
                })
              }}
            >
              <RankingsHero periods={periods} />
              {periods.map((key) => (
                <TabsContent
                  key={key}
                  value={key}
                  className='focus-visible:ring-ring/60 motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1 min-w-0 space-y-5 rounded-3xl focus-visible:ring-2 focus-visible:ring-offset-2 motion-safe:duration-200 sm:space-y-6'
                >
                  {key === period && rankingsContent}
                </TabsContent>
              ))}
            </Tabs>
          </PricingLinksEnabled>
        </PageTransition>
      </main>
    </PublicLayout>
  )
}
