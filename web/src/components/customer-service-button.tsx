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
import { Headset } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useStatus } from '@/hooks/use-status'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

export type CustomerServiceButtonProps = {
  className?: string
}

export function CustomerServiceButton(props: CustomerServiceButtonProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const storedImageUrl = useSystemConfigStore(
    (s) => s.config.customerServiceImageUrl
  )
  const [open, setOpen] = useState(false)
  const [failedUrl, setFailedUrl] = useState<string | null>(null)

  const statusImageUrl =
    status?.customer_service_image_url ??
    status?.data?.customer_service_image_url
  const imageUrl =
    typeof statusImageUrl === 'string' ? statusImageUrl : storedImageUrl || ''
  const imageError = Boolean(imageUrl) && failedUrl === imageUrl

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen)
    if (nextOpen) {
      setFailedUrl(null)
    }
  }

  return (
    <>
      <TooltipProvider delay={200}>
        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                type='button'
                variant='ghost'
                size='icon'
                className={cn('size-9', props.className)}
                aria-label={t('Contact support')}
                onClick={() => handleOpenChange(true)}
              />
            }
          >
            <Headset className='size-[1.2rem]' aria-hidden='true' />
          </TooltipTrigger>
          <TooltipContent side='bottom'>{t('Contact support')}</TooltipContent>
        </Tooltip>
      </TooltipProvider>

      <Dialog
        open={open}
        onOpenChange={handleOpenChange}
        title={t('Contact support')}
        description={
          imageUrl && !imageError
            ? t(
                'Scan the QR code or view the contact information below to reach our support team.'
              )
            : undefined
        }
        contentClassName='sm:max-w-sm'
        contentHeight='auto'
      >
        {imageUrl && !imageError ? (
          <div className='bg-muted/30 flex items-center justify-center rounded-xl border p-4'>
            <img
              src={imageUrl}
              alt={t('Customer service contact image')}
              className='max-h-[60vh] max-w-full rounded-lg object-contain'
              onError={() => setFailedUrl(imageUrl)}
            />
          </div>
        ) : (
          <EmptyState
            icon={Headset}
            title={
              imageError
                ? t('Failed to load contact image')
                : t('Contact information not configured')
            }
            description={
              imageError
                ? t('Please try again later or contact the site administrator.')
                : t(
                    'The administrator has not uploaded a support contact image yet.'
                  )
            }
            className='min-h-[200px]'
          />
        )}
      </Dialog>
    </>
  )
}
