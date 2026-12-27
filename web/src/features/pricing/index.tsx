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
import {
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import { formatNumber } from '@/lib/format'

import {
  LoadingSkeleton,
  EmptyState,
  SearchBar,
  PricingSidebar,
  PricingTable,
  PricingToolbar,
  ModelDetailsDrawer,
} from './components'
import { ModelRoutes } from './components/ModelRoutes'
import { EXCLUDED_GROUPS, VIEW_MODES, FILTER_ALL } from './constants'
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
  const overallSuccessRate = discovery.perfSummary?.summary?.success_rate
  const hasOverallSuccessRate =
    overallSuccessRate != null &&
    Number.isFinite(overallSuccessRate) &&
    overallSuccessRate >= 0 &&
    overallSuccessRate <= 100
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
          perfByModel={discovery.perfByModel}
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
        perfByModel={discovery.perfByModel}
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
        <PageTransition className='relative mx-auto w-full max-w-[1320px] space-y-5 px-4 pt-24 pb-12 sm:px-6 xl:px-8'>
          <header className='flex flex-wrap items-end justify-between gap-4 pb-2'>
            <div className='space-y-2.5'>
              <h1 className='display-heading text-3xl font-semibold tracking-tight sm:text-4xl'>
                {t('Model Square')}
              </h1>
              <p className='text-muted-foreground max-w-2xl text-sm'>
                {t('Browse model families and compare prices across routes.')}
              </p>
            </div>
            <div className='flex flex-wrap items-center gap-2.5'>
              {models.length > 0 && !error && (
                <div className='border-border/80 bg-card inline-flex items-center gap-2 rounded-full border px-3.5 py-1.5 font-mono text-xs'>
                  <span
                    aria-hidden='true'
                    className={
                      hasOverallSuccessRate
                        ? `${getSuccessRateDotClass(overallSuccessRate)} size-2 rounded-full`
                        : 'bg-success size-2 rounded-full'
                    }
                  />
                  <span className='tabular-nums'>
                    <strong className='text-foreground font-semibold'>
                      {formatNumber(models.length)}
                    </strong>{' '}
                    <span className='text-muted-foreground'>{t('models')}</span>
                  </span>
                  {vendors.length > 0 && (
                    <>
                      <span className='text-border'>·</span>
                      <span className='tabular-nums'>
                        <strong className='text-foreground font-semibold'>
                          {formatNumber(vendors.length)}
                        </strong>{' '}
                        <span className='text-muted-foreground'>
                          {t('Connected providers')}
                        </span>
                      </span>
                    </>
                  )}
                  {hasOverallSuccessRate && (
                    <>
                      <span className='text-border'>·</span>
                      <span className='tabular-nums'>
                        <strong
                          className={`font-semibold ${getSuccessRateTextClass(overallSuccessRate)}`}
                        >
                          {formatUptimePct(overallSuccessRate)}
                        </strong>{' '}
                        <span className='text-muted-foreground'>
                          {t('24h success rate')}
                        </span>
                      </span>
                    </>
                  )}
                </div>
              )}
              <Button
                variant='outline'
                size='sm'
                className='h-9 rounded-full px-4'
                render={<Link to='/docs' />}
              >
                {t('Docs')}
              </Button>
              <Button
                size='sm'
                className='h-9 rounded-full px-4'
                render={<Link to='/smart-routing' />}
              >
                {t('Smart Routing')}
              </Button>
            </div>
          </header>
          <div className='space-y-4'>
            <SearchBar
              className='text-foreground w-full'
              value={searchInput}
              onChange={setSearchInput}
              onClear={clearSearch}
              placeholder={t(
                'Search model name, provider, endpoint, or tag...'
              )}
            />

            <div className='flex flex-wrap items-center justify-between gap-3'>
              <div className='flex flex-wrap items-center gap-1.5'>
                <Button
                  size='sm'
                  aria-pressed={!category}
                  className='rounded-full px-3.5'
                  variant={category ? 'ghost' : 'secondary'}
                  onClick={() => chooseCategory()}
                >
                  {t('All')}
                  <span className='text-muted-foreground ms-1 font-mono text-[11px] tabular-nums'>
                    {formatNumber(discovery.results.length)}
                  </span>
                </Button>
                {CATEGORY_ORDER.filter(
                  (k) => counts.has(k) || k === category
                ).map((k) => (
                  <Button
                    key={k}
                    size='sm'
                    aria-pressed={category === k}
                    className='rounded-full px-3.5'
                    variant={category === k ? 'secondary' : 'ghost'}
                    onClick={() => chooseCategory(k)}
                  >
                    {t(k)}
                    <span className='text-muted-foreground ms-1 font-mono text-[11px] tabular-nums'>
                      {formatNumber(counts.get(k) ?? 0)}
                    </span>
                  </Button>
                ))}
              </div>

              <div className='flex flex-wrap items-center gap-1.5'>
                {discovery.choices.map(([value, label]) => (
                  <Button
                    key={value}
                    size='sm'
                    aria-pressed={value === discovery.mode}
                    className='rounded-full px-3 text-xs'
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
            </div>

            {['value', 'drops'].includes(discovery.mode) && (
              <p className='text-muted-foreground text-xs'>
                {t('Per chat: 1,000 input + 500 output tokens')}
              </p>
            )}
          </div>

          {error && <ErrorState onRetry={() => void refetch()} />}

          <div className='grid grid-cols-1 gap-6 lg:grid-cols-[264px_minmax(0,1fr)] lg:items-start'>
            <div className='hidden lg:sticky lg:top-20 lg:block'>
              <PricingSidebar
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
                onClearFilters={handleClearAll}
              />
            </div>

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

              {(families.size > 1 ||
                resolutions.size > 0 ||
                family !== FILTER_ALL ||
                resolution !== FILTER_ALL) && (
                <div className='flex flex-wrap items-center gap-x-4 gap-y-2 pb-1'>
                  {families.size > 1 && (
                    <div className='hover-scrollbar flex items-center gap-1 overflow-x-auto'>
                      <span className='text-muted-foreground me-1 shrink-0 text-xs'>
                        {t('Model families')}
                      </span>
                      {[
                        [FILTER_ALL, t('All')],
                        ...[...families].map(([key, count]) => [
                          key,
                          `${key} · ${formatNumber(count)}`,
                        ]),
                      ].map(([value, label]) => (
                        <Button
                          key={value}
                          size='sm'
                          className='h-7 rounded-full px-2.5 text-xs'
                          variant={family === value ? 'secondary' : 'ghost'}
                          aria-pressed={family === value}
                          onClick={() => setFamily(value)}
                        >
                          {label}
                        </Button>
                      ))}
                    </div>
                  )}
                  {(resolutions.size > 0 || resolution !== FILTER_ALL) && (
                    <div className='hover-scrollbar flex items-center gap-1 overflow-x-auto'>
                      <span className='text-muted-foreground me-1 shrink-0 text-xs'>
                        {t('Resolution')}
                      </span>
                      {[
                        [FILTER_ALL, t('All')],
                        ...[...resolutions].map((size) => [size, size]),
                      ].map(([value, label]) => (
                        <Button
                          key={value}
                          size='sm'
                          className='h-7 rounded-full px-2.5 text-xs'
                          variant={resolution === value ? 'secondary' : 'ghost'}
                          aria-pressed={resolution === value}
                          onClick={() => setResolution(value)}
                        >
                          {label}
                        </Button>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {!error && renderPricingContent()}
            </main>
          </div>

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
