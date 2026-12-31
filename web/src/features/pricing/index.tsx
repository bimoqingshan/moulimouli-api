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
import { useNavigate, useRouter, useSearch } from '@tanstack/react-router'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Button } from '@/components/ui/button'
import { ComboboxInput } from '@/components/ui/combobox-input'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { isApiKeyLinkEnabled } from '@/lib/nav-modules'

import {
  LoadingSkeleton,
  EmptyState,
  PricingSidebar,
  PricingTable,
  PricingToolbar,
  ModelDetailsDrawer,
} from './components'
import { CatalogHeader } from './components/catalog-header'
import { ModelRoutes } from './components/ModelRoutes'
import { VIEW_MODES, FILTER_ALL } from './constants'
import { useDiscovery } from './hooks/use-discovery'
import { useFilters } from './hooks/use-filters'
import { usePricingData } from './hooks/use-pricing-data'
import {
  extractAllTags,
  filterByCategory,
  filterByTag,
  filterByVendor,
} from './lib/filters'
import {
  modelFamily,
  modelResolutions,
  getModelCategory,
  type ModelCategory,
} from './lib/model-category'
import { routeFamilies, matchingFamilies } from './lib/route-families'
import type { ChannelRoute } from './types'

export function Pricing() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { status } = useStatus()
  const router = useRouter()
  const navigate = useNavigate({ from: '/pricing/' })
  const { model: selectedModelName } = useSearch({ from: '/pricing/' })

  const {
    models,
    vendors,
    groupRatio,
    usableGroup,
    endpointMap,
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
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setVendorFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    filteredModels: matches,
    hasActiveFilters,
    activeFilterCount,
    clearFilters,
    clearSearch,
  } = useFilters(models || [], modelOrder)

  const discovery = useDiscovery(matches, FILTER_ALL, models)
  const [category, setCategory] = useState<ModelCategory>()
  const catalog = useMemo(() => routeFamilies(models), [models])
  const sidebar = useMemo(() => {
    const scoped = filterByCategory(models, category)
    return {
      models: category ? routeFamilies(scoped) : catalog,
      tags: extractAllTags(scoped),
    }
  }, [models, category, catalog])
  const displayedModels = [
    ...matchingFamilies(discovery.results, catalog).keys(),
  ]
  const modelCount = catalog.length
  const counts = new Map<ModelCategory, number>()
  for (const model of displayedModels) {
    const kind = getModelCategory(model)
    counts.set(kind, (counts.get(kind) ?? 0) + 1)
  }
  const [family, setFamily] = useState(FILTER_ALL)
  const [resolution, setResolution] = useState(FILTER_ALL)
  const categoryModels = filterByCategory(discovery.results, category)
  const matchingModels = filterByTag(
    filterByVendor(categoryModels, vendorFilter),
    tagFilter
  )
  const families = new Map<string, number>()
  const resolutions = new Set<string>()
  for (const { model_name: name } of matchingModels) {
    const key = modelFamily(name)
    families.set(key, (families.get(key) ?? 0) + 1)
    for (const size of modelResolutions(name)) resolutions.add(size)
  }
  const filteredModels = matchingModels.filter(
    ({ model_name: name }) =>
      (family === FILTER_ALL || modelFamily(name) === family) &&
      (resolution === FILTER_ALL || modelResolutions(name).includes(resolution))
  )
  const filteredFamilies = matchingFamilies(filteredModels, catalog)
  const filteredCount = filteredFamilies.size
  const extraCount =
    Number(!!category) +
    Number(family !== FILTER_ALL) +
    Number(resolution !== FILTER_ALL)
  function chooseCategory(value?: ModelCategory) {
    setCategory(value)
    setFamily(FILTER_ALL)
    setResolution(FILTER_ALL)
    if (!value || value === category) return

    const nextModels = filterByCategory(discovery.results, value)
    const vendorModels = filterByVendor(nextModels, vendorFilter)
    if (!vendorModels.length) setVendorFilter(FILTER_ALL)
    const tagCandidates = vendorModels.length ? vendorModels : nextModels
    if (!filterByTag(tagCandidates, tagFilter).length) {
      setTagFilter(FILTER_ALL)
    }
  }
  const [initialChannel, setInitialChannel] = useState<ChannelRoute>()
  const handleModelClick = useCallback(
    (model: string, channel?: ChannelRoute) => {
      setInitialChannel(channel)
      void navigate({
        to: '/pricing',
        search: (prev) => ({ ...prev, model }),
        state: { pricingDrawer: true },
        resetScroll: false,
      })
    },
    [navigate]
  )

  function closeModelDetails() {
    // Only pop an entry that was opened from this list. A shared URL can be
    // the first visit or come from another page, such as the home page.
    if (
      router.state.location.state.pricingDrawer &&
      router.history.canGoBack()
    ) {
      router.history.back()
      return
    }
    void navigate({
      to: '/pricing',
      search: (prev) => ({ ...prev, model: undefined }),
      replace: true,
      resetScroll: false,
    })
  }

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models || []).find(
            (model) => model.model_name === selectedModelName
          ) || null
        : null,
    [models, selectedModelName]
  )

  function handleClearAll() {
    chooseCategory()
    discovery.setMode('all')
    clearFilters()
    clearSearch()
  }

  const renderPricingContent = () => {
    if (discovery.query?.isLoading) {
      return <LoadingSkeleton viewMode={viewMode} resultsOnly />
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
          showRouting={isApiKeyLinkEnabled(status)}
          favorites={discovery.favorites}
          onFavorite={discovery.toggle}
          models={filteredModels}
          catalog={models}
          onDetails={handleModelClick}
          perfByModel={discovery.perfByModel}
          metrics={discovery.metrics.data}
          metricState={discovery.metricState}
          options={{
            priceRate,
            usdExchangeRate,
            tokenUnit,
            showRechargePrice,
          }}
        />
      )
    }

    return (
      <PricingTable
        showRouting={isApiKeyLinkEnabled(status)}
        models={Array.from(filteredFamilies, ([family, match]) => ({
          ...match,
          route_root: family.model_name,
        }))}
        priceRate={priceRate}
        usdExchangeRate={usdExchangeRate}
        tokenUnit={tokenUnit}
        showRechargePrice={showRechargePrice}
        perfByModel={discovery.perfByModel}
        metricState={discovery.metricState}
        onModelClick={handleModelClick}
      />
    )
  }

  if (isLoading) {
    return (
      <PublicLayout showMainContainer={false}>
        <main className='dark:bg-background min-h-svh bg-white'>
          <div className='mx-auto w-full max-w-7xl px-4 pt-19 pb-12 sm:px-8 sm:pt-26'>
            <LoadingSkeleton viewMode={viewMode} />
          </div>
        </main>
      </PublicLayout>
    )
  }

  const filterProps = {
    quotaTypeFilter,
    endpointTypeFilter,
    vendorFilter,
    tagFilter,
    onQuotaTypeChange: setQuotaTypeFilter,
    onEndpointTypeChange: setEndpointTypeFilter,
    onVendorChange: setVendorFilter,
    onTagChange: setTagFilter,
    vendors,
    tags: sidebar.tags,
    models: sidebar.models,
    hasActiveFilters:
      hasActiveFilters ||
      extraCount > 0 ||
      discovery.mode !== 'all' ||
      Boolean(searchInput),
    onClearFilters: handleClearAll,
    variantFilters: (
      <>
        {(families.size > 1 || family !== FILTER_ALL) && (
          <ComboboxInput
            openOnFocus={false}
            aria-label={t('Model families')}
            placeholder={t('Model families')}
            options={[
              { value: FILTER_ALL, label: t('All families') },
              ...Array.from(families, ([key, count]) => ({
                value: key,
                label: key,
                description: formatNumber(count, locale),
              })),
            ]}
            value={family}
            onValueChange={setFamily}
          />
        )}
        {(resolutions.size > 0 || resolution !== FILTER_ALL) && (
          <ComboboxInput
            openOnFocus={false}
            aria-label={t('Resolution')}
            placeholder={t('Resolution')}
            options={[
              { value: FILTER_ALL, label: t('All resolutions') },
              ...Array.from(resolutions, (size) => ({
                value: size,
                label: size,
              })),
            ]}
            value={resolution}
            onValueChange={setResolution}
          />
        )}
      </>
    ),
  }

  return (
    <PublicLayout showMainContainer={false}>
      <main className='dark:bg-background relative min-h-svh bg-white'>
        <PageTransition className='relative mx-auto flex w-full max-w-7xl flex-col gap-3 px-4 pt-19 pb-12 sm:gap-5 sm:px-8 sm:pt-26'>
          <CatalogHeader
            modelCount={modelCount}
            providerCount={vendors.length}
            successRate={discovery.perfSummary?.summary?.success_rate}
            search={{
              value: searchInput,
              onChange: setSearchInput,
              onClear: clearSearch,
            }}
            resultCount={displayedModels.length}
            counts={counts}
            category={category}
            onCategoryChange={chooseCategory}
            mode={discovery.mode}
            choices={discovery.choices}
            onModeChange={(value) => {
              chooseCategory()
              discovery.setMode(value)
            }}
          />
          {error && <ErrorState onRetry={() => void refetch()} />}
          {selectedModelName && !selectedModel && !error && (
            <div
              role='status'
              className='bg-muted flex flex-wrap items-center justify-between gap-3 rounded-xl px-4 py-3 text-sm'
            >
              {t('Model not found')}
              <Button variant='outline' onClick={closeModelDetails}>
                {t('Back to Models')}
              </Button>
            </div>
          )}
          <div className='grid min-w-0 grid-cols-1 gap-5 lg:grid-cols-[240px_minmax(0,1fr)] lg:items-start xl:gap-6'>
            <div className='hover-scrollbar hidden min-w-0 lg:sticky lg:top-24 lg:block lg:max-h-[calc(100dvh-7rem)] lg:overflow-y-auto lg:rounded-2xl'>
              <PricingSidebar {...filterProps} />
            </div>
            <div className='flex min-w-0 flex-col gap-3 sm:gap-4'>
              <PricingToolbar
                filteredCount={filteredCount}
                totalCount={modelCount}
                sortBy={sortBy}
                onSortChange={setSortBy}
                tokenUnit={tokenUnit}
                onTokenUnitChange={setTokenUnit}
                showRechargePrice={showRechargePrice}
                onRechargePriceChange={setShowRechargePrice}
                viewMode={viewMode}
                onViewModeChange={setViewMode}
                {...filterProps}
                activeFilterCount={activeFilterCount + extraCount}
              />
              {!error &&
                discovery.metrics.isError &&
                !discovery.query?.isError && (
                  <div
                    role='alert'
                    className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-sm'
                  >
                    {t('Metrics unavailable')}
                    <Button
                      variant='outline'
                      size='sm'
                      onClick={() => void discovery.metrics.refetch()}
                    >
                      {t('Retry')}
                    </Button>
                  </div>
                )}
              {!error && renderPricingContent()}
            </div>
          </div>

          {selectedModel && (
            <ModelDetailsDrawer
              open={Boolean(selectedModel)}
              onOpenChange={(open) => {
                if (!open) closeModelDetails()
              }}
              model={selectedModel}
              initialChannel={initialChannel}
              groupRatio={groupRatio || {}}
              usableGroup={usableGroup || {}}
              endpointMap={
                (endpointMap as Record<
                  string,
                  { path?: string; method?: string }
                >) || {}
              }
              priceRate={priceRate ?? 1}
              usdExchangeRate={usdExchangeRate ?? 1}
              tokenUnit={tokenUnit}
              showRechargePrice={showRechargePrice}
            />
          )}
        </PageTransition>
      </main>
    </PublicLayout>
  )
}
