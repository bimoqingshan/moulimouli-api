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

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { formatPricingNumber } from '@/features/system-settings/models/pricing-format'
import { useDebounce } from '@/hooks'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  previewListingMarkup,
  isValidMarkup,
  type ModelListing,
  type ListingChange,
} from './api'
import { PriceComparison } from './ListingPrice'
import { MarkupField } from './MarkupField'

export function MarkupEditor(props: {
  listing: ModelListing
  onClose: () => void
  onConfirm: (change: ListingChange) => void
}) {
  const { t } = useTranslation()
  const listing = props.listing
  const [draft, setDraft] = useState(String(listing.markup_percent))
  const percent = Number(draft)
  const valid = isValidMarkup(draft)
  const follow = percent === listing.channel_markup_percent
  const changed = percent !== listing.markup_percent
  const needsPreview = changed || !listing.suggested_expr
  const canSave =
    changed || listing.custom_price || (follow && listing.custom_markup)
  const debounced = useDebounce(percent, 250)
  const query = useQuery({
    queryKey: [
      'model-listing-preview',
      listing.channel_id,
      listing.model_name,
      listing.version,
      debounced,
    ],
    queryFn: () => previewListingMarkup(listing, debounced),
    enabled: valid && needsPreview && debounced === percent,
    retry: false,
    refetchOnWindowFocus: false,
    meta: { errorToast: false },
  })
  const current =
    valid && needsPreview && debounced === percent && !query.isFetching
  const error = current && query.isError
  let preview: ModelListing | undefined
  if (valid && !changed && listing.suggested_expr) {
    preview = { ...listing, selling_expr: listing.suggested_expr }
  } else if (current && !error) {
    preview = query.data
  }
  const ready = preview?.selling_expr && preview.priced
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={`${t('Adjust markup')} · ${listing.model_name}`}
      titleClassName='wrap-anywhere'
      description={`${listing.channel_name} #${listing.channel_id} · ${t('Channel markup')} ${formatPricingNumber(listing.channel_markup_percent)}%`}
      descriptionClassName='wrap-anywhere'
      contentClassName='max-h-[92dvh] sm:max-w-2xl'
      footerClassName='flex-wrap'
      footer={
        <>
          <Button
            variant={listing.status === 'listed' ? 'brand' : 'outline'}
            disabled={!ready || !canSave}
            onClick={() => {
              if (preview) {
                props.onConfirm({
                  listing,
                  action: follow ? 'reset_markup' : 'set_markup',
                  preview,
                })
              }
            }}
          >
            {t('Save markup')}
          </Button>
          {listing.status !== 'listed' && (
            <Button
              variant='brand'
              disabled={!ready}
              onClick={() =>
                props.onConfirm({
                  listing,
                  action: 'list',
                  preview: changed ? preview : undefined,
                })
              }
            >
              {listing.status === 'pending'
                ? t('Approve and list')
                : t('List model')}
            </Button>
          )}
        </>
      }
    >
      <div className='space-y-4'>
        <div className='space-y-2'>
          <MarkupField
            value={draft}
            onChange={setDraft}
            channelMarkup={listing.channel_markup_percent}
          />
          {listing.custom_price && (
            <p className='text-warning text-sm'>
              {t('This will replace the fixed selling price.')}
            </p>
          )}
        </div>
        <div
          className='bg-muted/40 min-h-32 rounded-lg border p-3'
          aria-live='polite'
        >
          {preview && <PriceComparison listing={preview} />}
          {valid && !preview && !error && (
            <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
          )}
          {error && (
            <p role='alert' className='text-destructive text-sm'>
              {getServerErrorMessage(query.error)}
            </p>
          )}
        </div>
      </div>
    </Dialog>
  )
}
