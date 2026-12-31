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
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { getServerErrorMessage } from '@/lib/server-error-message'

import { useUpdateListing, type ListingChange } from './api'
import { PriceComparison } from './ListingPrice'

export function ListingConfirmation(props: {
  change: ListingChange
  onCancel: () => void
  onSuccess: () => void
}) {
  const { t } = useTranslation()
  const { listing, action } = props.change
  const changingMarkup = action === 'set_markup' || action === 'reset_markup'
  const preview = 'preview' in props.change ? props.change.preview : undefined
  const update = useUpdateListing()
  const titles = {
    list:
      listing.status === 'pending' ? t('Approve and list') : t('List model'),
    delist: t('Delist model'),
    reject: t('Reject'),
    set_markup: t('Save markup'),
    reset_markup: t('Use channel markup'),
  }
  const destructive = action === 'reject' || action === 'delist'
  return (
    <ConfirmDialog
      open
      title={titles[action]}
      desc={
        <span className='flex flex-col gap-2 wrap-anywhere'>
          <strong className='text-foreground'>
            {listing.model_name} · {listing.channel_name} #{listing.channel_id}
          </strong>
          {listing.shared_price
            ? t('Shared plugin price')
            : t(
                'Only this channel will change. Other channels serving this model are unaffected.'
              )}
          {action === 'delist' && (
            <span>
              {t('New requests will no longer use this model on this channel.')}
            </span>
          )}
          {action === 'reject' && (
            <span>
              {t('Rejected models stay delisted until you list them manually.')}
            </span>
          )}
          {changingMarkup && listing.custom_price && (
            <span>{t('This will replace the fixed selling price.')}</span>
          )}
        </span>
      }
      destructive={destructive}
      confirmText={titles[action]}
      isLoading={update.isPending}
      onOpenChange={(open) => {
        if (!open && !update.isPending) props.onCancel()
      }}
      handleConfirm={() =>
        update.mutate(props.change, {
          onSuccess: () => {
            toast.success(t('Model listing updated'))
            props.onSuccess()
          },
        })
      }
    >
      {!destructive && (
        <div className='bg-muted/40 max-h-[35dvh] space-y-2 overflow-auto rounded-lg border p-3 text-sm'>
          <PriceComparison listing={preview ?? listing} />
        </div>
      )}
      {update.isError && (
        <p className='text-destructive text-sm wrap-anywhere' role='alert'>
          {getServerErrorMessage(update.error)}
        </p>
      )}
    </ConfirmDialog>
  )
}
