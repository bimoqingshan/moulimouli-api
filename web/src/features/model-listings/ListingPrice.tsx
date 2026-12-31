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
import { useTranslation } from 'react-i18next'

import { modelPricingDisplay } from '@/features/model-pricing/pricing'
import { DynamicPricingBreakdown } from '@/features/pricing/components/dynamic-pricing-breakdown'
import { ModelPriceCell } from '@/features/pricing/components/model-price-cell'
import {
  getDynamicPricingTiers,
  hasDynamicRequestRules,
} from '@/features/pricing/lib/dynamic-price'
import { formatPricingNumber } from '@/features/system-settings/models/pricing-format'

import type { ModelListing } from './api'

export function UpstreamQuote(props: { listing: ModelListing }) {
  const { t } = useTranslation()
  const listing = props.listing
  if (listing.cost_expr) {
    return <ListingPrice listing={listing} expression={listing.cost_expr} />
  }
  return (
    <span className='text-muted-foreground text-xs whitespace-normal'>
      {listing.upstream_quote ? t('Reference only') : t('No upstream quote')}
    </span>
  )
}

export function MarkupLabel(props: { listing: ModelListing }) {
  const { t } = useTranslation()
  return (
    <p className='text-muted-foreground text-xs whitespace-normal'>
      {props.listing.custom_markup ? t('Custom markup') : t('Channel markup')}{' '}
      {formatPricingNumber(props.listing.markup_percent)}%
    </p>
  )
}

export function PriceComparison(props: { listing: ModelListing }) {
  const { t } = useTranslation()
  const listing = props.listing
  return (
    <div className='grid gap-3 text-sm sm:grid-cols-2'>
      <div className='min-w-0 space-y-2'>
        <strong>{t('Upstream quote')}</strong>
        <ListingPrice listing={listing} expression={listing.cost_expr} detail />
      </div>
      <div className='min-w-0 space-y-2'>
        <strong>{t('Selling price')}</strong>
        <ListingPrice
          listing={listing}
          expression={listing.selling_expr}
          detail
        />
        <MarkupLabel listing={listing} />
      </div>
    </div>
  )
}

export function ListingPrice(props: {
  listing: ModelListing
  expression?: string
  detail?: boolean
}) {
  const { t } = useTranslation()
  const { listing, expression } = props
  if (!expression) {
    return (
      <span className='text-muted-foreground text-xs'>{t('Unset price')}</span>
    )
  }
  const model = modelPricingDisplay({
    model_name: listing.model_name,
    usage_schema: listing.usage_schema,
    effective: {
      'billing_setting.billing_mode': 'tiered_expr',
      'billing_setting.billing_expr': expression,
    },
  })
  if (
    props.detail &&
    (getDynamicPricingTiers(model).length > 1 || hasDynamicRequestRules(model))
  ) {
    return (
      <DynamicPricingBreakdown
        compact
        modelName={listing.model_name}
        billingExpr={expression}
        usageSchema={model.billing_usage_schema}
      />
    )
  }
  return (
    <ModelPriceCell
      model={model}
      options={{ tokenUnit: 'M' }}
      comparison='updated'
      showExpression={false}
    />
  )
}
