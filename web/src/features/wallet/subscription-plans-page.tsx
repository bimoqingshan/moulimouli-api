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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { SectionPageLayout } from '@/components/layout'
import { getSelf } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import { SubscriptionPlansCard } from './components/subscription-plans-card'
import { useTopupInfo } from './hooks/use-topup-info'

export function SubscriptionPlansPage() {
  const { t } = useTranslation()
  const { topupInfo } = useTopupInfo()
  const [hasSubscriptions, setHasSubscriptions] = useState(true)
  const { data: quota, refetch } = useQuery({
    queryKey: ['wallet', 'subscription-balance'],
    queryFn: async (): Promise<number | undefined> => {
      const response = requireServerSuccess(await getSelf())
      return response.data?.quota
    },
  })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Subscriptions')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='mx-auto w-full max-w-7xl'>
          <SubscriptionPlansCard
            topupInfo={topupInfo}
            userQuota={quota}
            onAvailabilityChange={setHasSubscriptions}
            onPurchaseSuccess={async () => {
              await refetch()
            }}
          />
          {!hasSubscriptions && (
            <EmptyState title={t('No plans available')} bordered />
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
