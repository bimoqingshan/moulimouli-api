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
  const choices =
    target && !keys.some((k) => k.id === target.id) ? [target, ...keys] : keys
  const failed = list.isError || key.isError || groups.isError || pricing.error
  const pending =
    list.isLoading || key.isLoading || groups.isLoading || pricing.isLoading
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Smart Routing')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button variant='outline' render={<Link to='/keys' />}>
          {t('API Keys')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto w-full max-w-6xl space-y-4 pb-4'>
          <section className='bg-card text-card-foreground flex flex-col gap-3 rounded-xl border px-4 py-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between'>
            <div className='flex min-w-0 items-center gap-3'>
              <span className='bg-primary/10 flex size-9 shrink-0 items-center justify-center rounded-lg'>
                <KeyRound className='size-4' aria-hidden='true' />
              </span>
              <div>
                <h2 className='text-sm font-semibold'>{t('API Key')}</h2>
                <p className='text-muted-foreground mt-0.5 text-xs'>
                  {t('Each key has its own routing rules.')}
                </p>
              </div>
            </div>
            <div className='flex max-w-full min-w-0 flex-wrap gap-2'>
              {choices.length > 0 && (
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
                    className='bg-background w-full max-w-full min-w-0 sm:w-64'
                  >
                    <SelectValue className='min-w-0 truncate' />
                  </SelectTrigger>
                  <SelectContent>
                    {choices.map((k) => (
                      <SelectItem key={k.id} value={k.id}>
                        {k.name} (#{k.id})
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
              {list.hasNextPage && (
                <Button
                  variant='outline'
                  disabled={list.isFetchingNextPage}
                  onClick={() => void list.fetchNextPage()}
                >
                  {t('Load more')}
                </Button>
              )}
            </div>
          </section>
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
                <Button render={<Link to='/keys' />}>{t('API Keys')}</Button>
              }
            />
          )}
          {!failed && !pending && target && groups.data?.data && (
            <RoutingEditor
              key={target.id}
              token={target}
              config={groups.data.data}
              pricing={pricing}
              initialModel={props.model}
            />
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
