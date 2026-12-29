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
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { getPerfMetricsSummary } from '@/features/performance-metrics/api'
import { modelHealth } from '@/features/performance-metrics/lib/route-metrics'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { useRouteMetrics } from '@/features/performance-metrics/use-route-metrics'
import { getUserLogs } from '@/features/usage-logs/api'
import { LOG_TYPE_ENUM } from '@/features/usage-logs/constants'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getCatalogUpdates } from '../api'
import { FILTER_ALL } from '../constants'
import { discoveryModels, type DiscoveryMode } from '../lib/discovery'
import { routeFamilies } from '../lib/route-families'
import type { PricingModel } from '../types'

export function useCatalogMetrics(account: string, enabled: boolean) {
  const metrics = useQuery({
    queryKey: ['catalog-perf-summary', 24, account],
    enabled,
    queryFn: async () =>
      requireServerSuccess(await getPerfMetricsSummary(24)).data,
    staleTime: 60000,
    retry: false,
    meta: { errorToast: false },
  })
  const perfByModel = useMemo<ReadonlyMap<string, PerfModelSummary>>(() => {
    const map = new Map<string, PerfModelSummary>()
    for (const model of metrics.data?.models ?? []) {
      map.set(model.model_name, model)
    }
    for (const [name, series] of Object.entries(
      metrics.data?.recent_success_series ?? {}
    )) {
      const existing = map.get(name)
      if (existing) {
        map.set(name, { ...existing, recent_success_series: series })
      } else {
        map.set(name, {
          model_name: name,
          avg_latency_ms: Number.NaN,
          avg_tps: Number.NaN,
          success_rate: Number.NaN,
          recent_success_series: series,
        })
      }
    }
    return map
  }, [metrics.data])
  return { metrics, perfByModel }
}

export function useDiscovery(
  models: PricingModel[],
  group: string,
  catalog = models
) {
  const { t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const account = `${user?.id ?? 'guest'}:${user?.group ?? ''}`
  const [mode, setMode] = useState<DiscoveryMode>('all')
  const key = `catalog-favorites:${user?.id ?? 'guest'}`
  const [stored, setStored] = useState<{ key: string; items: string[] }>()
  const favorites =
    stored?.key === key
      ? stored.items
      : (JSON.parse(localStorage.getItem(key) ?? '[]') as string[])
  const toggle = (name: string) => {
    const items = favorites.includes(name)
      ? favorites.filter((x) => x !== name)
      : [name, ...favorites]
    localStorage.setItem(key, JSON.stringify(items))
    setStored({ key, items })
  }
  const { metrics, state: metricState } = useRouteMetrics(catalog.length > 0)
  const restrictedGroup = group === FILTER_ALL ? undefined : group
  const perfByModel = useMemo(() => {
    const index = new Map<string, PerfModelSummary>()
    if (!metrics.data?.enabled) return index
    for (const family of routeFamilies(catalog)) {
      const health = modelHealth(
        metrics.data,
        family.model_name,
        family.members,
        restrictedGroup
      )
      if (!health) continue
      for (const member of family.members) {
        index.set(member.model_name, health)
      }
    }
    return index
  }, [catalog, metrics.data, restrictedGroup])
  const updates = useQuery({
    queryKey: ['catalog-updates', account],
    enabled: !!user && (mode === 'new' || mode === 'drops'),
    queryFn: async () => requireServerSuccess(await getCatalogUpdates()).data,
    staleTime: 30000,
  })
  const recent = useQuery({
    queryKey: ['catalog-recent', account],
    enabled: !!user && mode === 'recent',
    queryFn: async () => {
      const logs = requireServerSuccess(
        await getUserLogs({ type: LOG_TYPE_ENUM.CONSUME, page_size: 100 })
      )
      return [
        ...new Set(
          (logs.data?.items ?? []).flatMap((item) =>
            'model_name' in item && item.model_name ? [item.model_name] : []
          )
        ),
      ]
    },
    staleTime: 30000,
  })
  const choices: [DiscoveryMode, string][] = [
    ['all', t('All')],
    ['hot', t('Popular today')],
    ['value', t('Lowest chat cost')],
    ['stable', t('Success rate')],
    ['fast', t('Low latency')],
    ['code', t('Coding')],
    ['favorites', t('Favorites')],
  ]
  if (user) {
    choices.push(
      ['new', t('New models')],
      ['drops', t('Price drops · 7d')],
      ['recent', t('Recently used')]
    )
  }
  const query = {
    hot: metrics,
    fast: metrics,
    stable: metrics,
    new: updates,
    drops: updates,
    recent,
  }[mode as 'hot' | 'stable' | 'fast' | 'new' | 'drops' | 'recent']
  const results = discoveryModels(
    models,
    mode,
    Array.from(perfByModel, ([name, perf]) => ({
      ...perf,
      model_name: name,
      request_count:
        mode === 'hot' ? perf.days?.at(-1)?.request_count : perf.request_count,
    })),
    updates.data?.changes ?? [],
    mode === 'recent' ? (recent.data ?? []) : favorites,
    group === FILTER_ALL ? undefined : group
  )
  return {
    mode,
    setMode,
    choices,
    favorites,
    toggle,
    results,
    query,
    perfByModel,
    metricState,
    metrics,
    perfSummary: {
      summary: metrics.data?.enabled ? metrics.data.today : undefined,
    },
  }
}
