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
import { useQuery, useInfiniteQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { KeyRound } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from '@/components/ui/select'
import { getApiKey, getApiKeys, getTokenAutoGroups } from '@/features/keys/api'
import { useRouteMetrics } from '@/features/performance-metrics/use-route-metrics'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { requireServerSuccess } from '@/lib/server-error-message'

import { RoutingEditor } from './RoutingEditor'

export function SmartRouting(props: { model?: string; keyId?: number }) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState(props.keyId)
  const list = useInfiniteQuery({
    queryKey: ['keys', 'routing'],
    initialPageParam: 1,
    queryFn: async ({ pageParam }) =>
      requireServerSuccess(await getApiKeys({ p: pageParam, size: 50 })),
    getNextPageParam: (last, pages) =>
      pages.flatMap((p) => p.data?.items ?? []).length < (last.data?.total ?? 0)
        ? pages.length + 1
        : undefined,
  })
  const keys = list.data?.pages.flatMap((p) => p.data?.items ?? []) ?? []
  const id = selected ?? keys[0]?.id
  const key = useQuery({
    queryKey: ['api-key', id],
    queryFn: async () => requireServerSuccess(await getApiKey(id ?? 0)),
    enabled: !!id,
  })
  const groups = useQuery({
    queryKey: ['token-auto-groups'],
    queryFn: async () => requireServerSuccess(await getTokenAutoGroups()),
  })
  const pricing = usePricingData()
  const target = key.data?.data
  const { metrics, state: metricState } = useRouteMetrics(
    !!target && pricing.models.length > 0
  )
  const choices =
    target && !keys.some((k) => k.id === target.id) ? [target, ...keys] : keys
  const failed = list.isError || key.isError || groups.isError || pricing.error
  const pending =
    list.isLoading || key.isLoading || groups.isLoading || pricing.isLoading
  const keySelector = choices.length > 0 && (
    <div className='flex min-w-0 flex-wrap items-center gap-2'>
      <Select
        items={choices.map((k) => ({
          value: k.id,
          label: `${k.name} (#${k.id})`,
        }))}
        value={id}
        onValueChange={(v) => {
          if (v) setSelected(v)
        }}
      >
        <SelectTrigger
          aria-label={t('API Key')}
          className='bg-background min-w-0 flex-[1_1_12rem] data-[size=default]:h-10'
        >
          <KeyRound className='text-muted-foreground' aria-hidden='true' />
          <SelectValue className='min-w-0 truncate' />
        </SelectTrigger>
        <SelectContent
          alignItemWithTrigger={false}
          align='start'
          className='[&_[data-slot=select-item-text]]:min-w-0 [&_[data-slot=select-item-text]]:wrap-anywhere [&_[data-slot=select-item-text]]:whitespace-normal'
        >
          {choices.map((k) => (
            <SelectItem key={k.id} value={k.id}>
              {k.name} (#{k.id})
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {list.hasNextPage && (
        <Button
          size='sm'
          variant='outline'
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {t('Load more')}
        </Button>
      )}
    </div>
  )

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Smart Routing')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          className='max-sm:size-10'
          title={t('API Keys')}
          render={<Link to='/keys' />}
        >
          <KeyRound aria-hidden='true' />
          <span className='max-sm:sr-only'>{t('API Keys')}</span>
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto flex h-full w-full max-w-[100rem] flex-col gap-4'>
          {keySelector &&
            (failed || pending || !target || !groups.data?.data) && (
              <div className='max-w-sm'>{keySelector}</div>
            )}
          {failed && (
            <ErrorState
              onRetry={() => {
                void list.refetch()
                if (id) void key.refetch()
                void groups.refetch()
                void pricing.refetch()
              }}
            />
          )}
          {!failed && pending && <LoadingState />}
          {!failed && !pending && !target && (
            <EmptyState
              title={t('Create API Key')}
              action={
                <Button variant='brand' size='lg' render={<Link to='/keys' />}>
                  <KeyRound aria-hidden />
                  {t('API Keys')}
                </Button>
              }
            />
          )}
          {metrics.isError && (
            <div
              role='alert'
              className='text-muted-foreground flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-sm'
            >
              {t('Metrics unavailable')}
              <Button
                variant='outline'
                size='sm'
                onClick={() => void metrics.refetch()}
              >
                {t('Retry')}
              </Button>
            </div>
          )}
          {!failed && !pending && target && groups.data?.data && (
            <RoutingEditor
              key={target.id}
              token={target}
              keySelector={keySelector}
              config={groups.data.data}
              pricing={pricing}
              metrics={metrics.data}
              metricState={metricState}
              initialModel={props.model}
            />
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
