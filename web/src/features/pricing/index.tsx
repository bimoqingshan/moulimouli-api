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
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Button } from '@/components/ui/button'
import { formatNumber } from '@/lib/format'

import {
  LoadingSkeleton,
  EmptyState,
  SearchBar,
  PricingTable,
  PricingToolbar,
  ModelDetailsDrawer,
} from './components'
import { ModelRoutes } from './components/ModelRoutes'
import {
  EXCLUDED_GROUPS,
  VIEW_MODES,
  FILTER_ALL,
  getQuotaTypeLabels,
} from './constants'
import { useDiscovery } from './hooks/use-discovery'
import { useFilters } from './hooks/use-filters'
import { usePricingData } from './hooks/use-pricing-data'
import {
  CATEGORY_ORDER,
  modelFamily,
  modelResolutions,
  getModelCategory,
  type ModelCategory,
} from './lib/model-category'

export function Pricing() {
  const { t } = useTranslation()
  const [selectedModelName, setSelectedModelName] = useState<string | null>(
    null
  )

  const {
    models,
    vendors,
    groupRatio,
    usableGroup,
    endpointMap,
    autoGroups,
    modelOrder,
    isLoading,
    error,
    refetch,
    priceRate,
    usdExchangeRate,
  } = usePricingData()

  const {
    searchInput,
    sortBy,
    vendorFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setVendorFilter,
    setGroupFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    filteredModels: matches,
    hasActiveFilters,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  } = useFilters(models || [], modelOrder)

  const discovery = useDiscovery(matches, groupFilter)
  const [category, setCategory] = useState<ModelCategory>()
  const counts = new Map<ModelCategory, number>()
  for (const model of discovery.results) {
    const kind = getModelCategory(model)
    counts.set(kind, (counts.get(kind) ?? 0) + 1)
  }
  const [family, setFamily] = useState(FILTER_ALL)
  const [resolution, setResolution] = useState(FILTER_ALL)
  const categoryModels = category
    ? discovery.results.filter((model) => getModelCategory(model) === category)
    : discovery.results
  const families = new Map<string, number>()
  const resolutions = new Set<string>()
  for (const { model_name: name } of categoryModels) {
    const key = modelFamily(name)
    families.set(key, (families.get(key) ?? 0) + 1)
    for (const size of modelResolutions(name)) resolutions.add(size)
  }
  const filteredModels = categoryModels.filter(
    ({ model_name: name }) =>
      (family === FILTER_ALL || modelFamily(name) === family) &&
      (resolution === FILTER_ALL || modelResolutions(name).includes(resolution))
  )
  const extraCount =
    Number(!!category) +
    Number(family !== FILTER_ALL) +
    Number(resolution !== FILTER_ALL)
  function chooseCategory(value?: ModelCategory) {
    setCategory(value)
    setFamily(FILTER_ALL)
    setResolution(FILTER_ALL)
  }
  const handleModelClick = useCallback((modelName: string) => {
    setSelectedModelName(modelName)
  }, [])

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models || []).find(
            (model) => model.model_name === selectedModelName
          ) || null
        : null,
    [models, selectedModelName]
  )

  const availableGroups = useMemo(
    () =>
      Object.keys(usableGroup || {}).filter(
        (g) => !EXCLUDED_GROUPS.includes(g)
      ),
    [usableGroup]
  )

  function handleClearAll() {
    chooseCategory()
    discovery.setMode('all')
    clearFilters()
    clearSearch()
  }

  const renderPricingContent = () => {
    if (discovery.query?.isLoading) {
      return <LoadingSkeleton viewMode={viewMode} />
    }
    if (discovery.query?.isError) {
      return <ErrorState onRetry={() => void discovery.query?.refetch()} />
    }
    if (filteredModels.length === 0) {
      return (
        <EmptyState
          searchQuery={searchInput}
          hasActiveFilters={
            hasActiveFilters || extraCount > 0 || discovery.mode !== 'all'
          }
          onClearFilters={handleClearAll}
        />
      )
    }

    if (viewMode === VIEW_MODES.CARD) {
      return (
        <ModelRoutes
          favorites={discovery.favorites}
          onFavorite={discovery.toggle}
          models={filteredModels}
          onDetails={handleModelClick}
          options={{
            priceRate,
            usdExchangeRate,
            tokenUnit,
            showRechargePrice,
            selectedGroup: groupFilter,
          }}
        />
      )
    }

    return (
      <PricingTable
        models={filteredModels}
        priceRate={priceRate}
        usdExchangeRate={usdExchangeRate}
        tokenUnit={tokenUnit}
        showRechargePrice={showRechargePrice}
        selectedGroup={groupFilter}
        onModelClick={handleModelClick}
      />
    )
  }

  if (isLoading) {
    return (
      <PublicLayout showMainContainer={false}>
        <div className='mx-auto w-full max-w-[1800px] px-3 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
          <LoadingSkeleton viewMode={viewMode} />
        </div>
      </PublicLayout>
    )
  }

  return (
    <PublicLayout showMainContainer={false}>
      <div className='relative'>
        <PageTransition className='relative mx-auto w-full max-w-[1440px] space-y-4 px-3 pt-20 pb-10 sm:px-6 sm:pt-24 xl:px-10'>
          <header className='from-primary/15 via-primary/5 to-card flex flex-wrap items-center justify-between gap-4 rounded-2xl border bg-linear-to-br p-5 sm:p-7'>
            <div>
              <h1 className='text-2xl font-bold tracking-tight sm:text-3xl'>
                {t('Model Square')}
              </h1>
              {models.length > 0 && !error && (
                <div className='mt-3 flex flex-wrap items-baseline gap-x-5 gap-y-1 text-sm'>
                  <span>
                    <strong className='text-xl tabular-nums'>
                      {formatNumber(models.length)}
                    </strong>{' '}
                    {t('models')}
                  </span>
                  {vendors.length > 0 && (
                    <span>
                      <strong className='text-xl tabular-nums'>
                        {formatNumber(vendors.length)}
                      </strong>{' '}
                      {t('Connected providers')}
                    </span>
                  )}
                </div>
              )}
              <p className='text-muted-foreground mt-2 text-sm'>
                {t('Browse model families and compare prices across routes.')}
              </p>
            </div>
            <div className='flex gap-2'>
              <Button variant='outline' render={<Link to='/docs' />}>
                {t('Docs')}
              </Button>
              <Button render={<Link to='/smart-routing' />}>
                {t('Smart Routing')}
              </Button>
            </div>
          </header>
          <div className='flex flex-wrap gap-2'>
            {discovery.choices.map(([value, label]) => (
              <Button
                key={value}
                size='sm'
                aria-pressed={value === discovery.mode}
                className='rounded-full'
                variant={value === discovery.mode ? 'default' : 'outline'}
                onClick={() => {
                  chooseCategory()
                  discovery.setMode(value)
                }}
              >
                {label}
              </Button>
            ))}
          </div>
          {['value', 'drops'].includes(discovery.mode) && (
            <p className='text-muted-foreground text-xs'>
              {t('Per chat: 1,000 input + 500 output tokens')}
            </p>
          )}
          {error && <ErrorState onRetry={() => void refetch()} />}
          <section className='bg-card divide-y rounded-2xl border px-4 shadow-xs'>
            <div className='flex flex-wrap-reverse items-center justify-between gap-3 py-3'>
              <div className='flex flex-wrap items-center gap-1'>
                <Button
                  size='sm'
                  aria-pressed={!category}
                  variant={category ? 'ghost' : 'default'}
                  onClick={() => chooseCategory()}
                >
                  {t('All')} · {formatNumber(discovery.results.length)}
                </Button>
                {CATEGORY_ORDER.filter(
                  (k) => counts.has(k) || k === category
                ).map((k) => (
                  <Button
                    key={k}
                    size='sm'
                    aria-pressed={category === k}
                    variant={category === k ? 'default' : 'ghost'}
                    onClick={() => chooseCategory(k)}
                  >
                    {t(k)} · {formatNumber(counts.get(k) ?? 0)}
                  </Button>
                ))}
              </div>
              <SearchBar
                className='text-foreground w-full sm:max-w-sm'
                value={searchInput}
                onChange={setSearchInput}
                onClear={clearSearch}
                placeholder={t(
                  'Search model name, provider, endpoint, or tag...'
                )}
              />
            </div>
            {[
              {
                label: t('Billing mode'),
                values: Object.entries(getQuotaTypeLabels(t)),
                current: quotaTypeFilter,
                change: setQuotaTypeFilter,
              },
              {
                label: t('Model families'),
                values: [
                  [FILTER_ALL, t('All')],
                  ...[...families].map(([key, count]) => [
                    key,
                    `${key} · ${formatNumber(count)}`,
                  ]),
                ],
                current: family,
                change: setFamily,
              },
              ...(resolutions.size || resolution !== FILTER_ALL
                ? [
                    {
                      label: t('Resolution'),
                      values: [
                        [FILTER_ALL, t('All')],
                        ...[...resolutions].map((size) => [size, size]),
                      ],
                      current: resolution,
                      change: setResolution,
                    },
                  ]
                : []),
              {
                label: t('Provider'),
                values: [
                  [FILTER_ALL, t('All')],
                  ...vendors.map((v) => [v.name, v.name]),
                ],
                current: vendorFilter,
                change: setVendorFilter,
              },
              {
                label: t('Group'),
                values: [
                  [FILTER_ALL, t('All')],
                  ...availableGroups.map((g) => [g, g]),
                ],
                current: groupFilter,
                change: setGroupFilter,
              },
            ]
              .filter(
                (row) => row.values.length > 1 || row.current !== FILTER_ALL
              )
              .map((row) => (
                <div
                  key={row.label}
                  className='flex min-w-0 items-center gap-3 py-2'
                >
                  <span className='text-muted-foreground w-20 shrink-0 text-xs'>
                    {row.label}
                  </span>
                  <div className='hover-scrollbar flex gap-1 overflow-x-auto py-1'>
                    {row.values.map(([value, label]) => (
                      <Button
                        key={value}
                        size='sm'
                        variant={row.current === value ? 'secondary' : 'ghost'}
                        aria-pressed={row.current === value}
                        onClick={() => row.change(value)}
                      >
                        {label}
                      </Button>
                    ))}
                  </div>
                </div>
              ))}
          </section>
          <main className='min-w-0 space-y-4'>
            <PricingToolbar
              filteredCount={filteredModels.length}
              totalCount={models?.length}
              sortBy={sortBy}
              onSortChange={setSortBy}
              tokenUnit={tokenUnit}
              onTokenUnitChange={setTokenUnit}
              showRechargePrice={showRechargePrice}
              onRechargePriceChange={setShowRechargePrice}
              viewMode={viewMode}
              onViewModeChange={setViewMode}
              quotaTypeFilter={quotaTypeFilter}
              endpointTypeFilter={endpointTypeFilter}
              vendorFilter={vendorFilter}
              groupFilter={groupFilter}
              tagFilter={tagFilter}
              onQuotaTypeChange={setQuotaTypeFilter}
              onEndpointTypeChange={setEndpointTypeFilter}
              onVendorChange={setVendorFilter}
              onGroupChange={setGroupFilter}
              onTagChange={setTagFilter}
              vendors={vendors || []}
              groups={availableGroups}
              groupRatios={groupRatio}
              tags={availableTags}
              models={models || []}
              hasActiveFilters={hasActiveFilters || extraCount > 0}
              activeFilterCount={activeFilterCount + extraCount}
              onClearFilters={handleClearAll}
            />

            {!error && renderPricingContent()}
          </main>

          {selectedModel && (
            <ModelDetailsDrawer
              open={Boolean(selectedModel)}
              onOpenChange={(open) => {
                if (!open) setSelectedModelName(null)
              }}
              model={selectedModel}
              groupRatio={groupRatio || {}}
              usableGroup={usableGroup || {}}
              endpointMap={
                (endpointMap as Record<
                  string,
                  { path?: string; method?: string }
                >) || {}
              }
              autoGroups={autoGroups || []}
              priceRate={priceRate ?? 1}
              usdExchangeRate={usdExchangeRate ?? 1}
              tokenUnit={tokenUnit}
              showRechargePrice={showRechargePrice}
            />
          )}
        </PageTransition>
      </div>
    </PublicLayout>
  )
}
