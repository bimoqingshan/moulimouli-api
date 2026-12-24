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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Headset, Trash2, Upload } from 'lucide-react'
import { useEffect, useRef, useState, type ChangeEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { deleteCustomerServiceImage, uploadCustomerServiceImage } from '../api'

const MAX_CUSTOMER_SERVICE_IMAGE_BYTES = 2 * 1024 * 1024
const ALLOWED_IMAGE_TYPES = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
  'image/gif',
])

type CustomerServiceImageFieldProps = {
  initialUrl: string
}

function invalidateCustomerServiceCaches(
  queryClient: ReturnType<typeof useQueryClient>
) {
  queryClient.invalidateQueries({ queryKey: ['system-options'] })
  queryClient.invalidateQueries({ queryKey: ['status'] })
  try {
    window.localStorage.removeItem('status')
  } catch {
    /* Storage may be unavailable. */
  }
}

export function CustomerServiceImageField(
  props: CustomerServiceImageFieldProps
) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [imageUrl, setImageUrl] = useState(props.initialUrl)
  const [fileError, setFileError] = useState('')
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)

  useEffect(() => {
    setImageUrl(props.initialUrl)
  }, [props.initialUrl])

  const uploadMutation = useMutation({
    mutationFn: async (file: File) =>
      requireServerSuccess(await uploadCustomerServiceImage(file)),
    onSuccess: (res) => {
      setImageUrl(res.data?.url ?? '')
      setFileError('')
      invalidateCustomerServiceCaches(queryClient)
      toast.success(t('Customer service image uploaded'))
    },
    onError: (error: Error) => {
      handleServerError(error, t('Failed to upload customer service image'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: async () =>
      requireServerSuccess(await deleteCustomerServiceImage()),
    onSuccess: () => {
      setImageUrl('')
      setFileError('')
      setConfirmDeleteOpen(false)
      invalidateCustomerServiceCaches(queryClient)
      toast.success(t('Customer service image removed'))
    },
    onError: (error: Error) => {
      handleServerError(error, t('Failed to remove customer service image'))
    },
  })

  const handleFileChange = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return

    if (!ALLOWED_IMAGE_TYPES.has(file.type)) {
      setFileError(t('Only PNG, JPEG, WebP, and GIF images are supported'))
      return
    }
    if (file.size > MAX_CUSTOMER_SERVICE_IMAGE_BYTES) {
      setFileError(t('Image file exceeds the 2 MiB limit'))
      return
    }

    setFileError('')
    uploadMutation.mutate(file)
  }

  const isBusy = uploadMutation.isPending || deleteMutation.isPending

  return (
    <div className='space-y-2'>
      <Label>{t('Customer Service Contact Image')}</Label>
      <div className='flex flex-col gap-4 rounded-lg border p-4 sm:flex-row sm:items-center'>
        <div className='bg-muted/30 flex size-32 shrink-0 items-center justify-center overflow-hidden rounded-lg border p-2'>
          {imageUrl ? (
            <img
              src={imageUrl}
              alt={t('Customer service contact image')}
              className='max-h-full max-w-full rounded object-contain'
            />
          ) : (
            <div className='text-muted-foreground flex flex-col items-center gap-1.5 text-center'>
              <Headset className='size-6' aria-hidden='true' />
              <span className='text-xs'>{t('No image uploaded yet')}</span>
            </div>
          )}
        </div>

        <div className='flex min-w-0 flex-1 flex-col gap-2'>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Displayed in the header contact support dialog. Supports PNG, JPG, WebP, or GIF up to 2 MB.'
            )}
          </p>
          <div className='flex flex-wrap items-center gap-2'>
            <input
              ref={fileInputRef}
              type='file'
              accept='image/png,image/jpeg,image/webp,image/gif'
              className='sr-only'
              aria-label={t('Upload customer service contact image')}
              onChange={handleFileChange}
            />
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={isBusy}
              onClick={() => fileInputRef.current?.click()}
            >
              {uploadMutation.isPending ? (
                <Spinner className='size-4' />
              ) : (
                <Upload className='size-4' aria-hidden='true' />
              )}
              {imageUrl ? t('Replace image') : t('Upload image')}
            </Button>
            {imageUrl ? (
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={isBusy}
                onClick={() => setConfirmDeleteOpen(true)}
              >
                <Trash2 className='size-4' aria-hidden='true' />
                {t('Remove image')}
              </Button>
            ) : null}
          </div>
          {fileError ? (
            <p className='text-destructive text-sm' role='alert'>
              {fileError}
            </p>
          ) : null}
        </div>
      </div>

      <ConfirmDialog
        open={confirmDeleteOpen}
        onOpenChange={setConfirmDeleteOpen}
        title={t('Remove customer service image?')}
        desc={t(
          'This will clear the contact image shown in the support dialog until a new image is uploaded.'
        )}
        confirmText={t('Remove image')}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => deleteMutation.mutate()}
      />
    </div>
  )
}
