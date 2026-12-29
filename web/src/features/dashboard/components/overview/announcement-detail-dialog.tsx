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

import broadcastArtwork from '@/assets/scenes/megaphone.webp'
import { Dialog } from '@/components/dialog'
import { RichContent } from '@/components/rich-content'
import { ScrollArea } from '@/components/ui/scroll-area'
import { formatDateTimeObject } from '@/lib/time'

interface AnnouncementDetailModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  announcement: {
    title?: string
    content?: string
    tag?: string
    publishDate?: string
    extra?: string
  } | null
}

export function AnnouncementDetailModal({
  open,
  onOpenChange,
  announcement,
}: AnnouncementDetailModalProps) {
  const { t } = useTranslation()
  const date = announcement?.publishDate
    ? new Date(announcement.publishDate)
    : null
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={
        <>
          <img
            src={broadcastArtwork}
            alt=''
            width={48}
            height={48}
            className='absolute start-0 top-1/2 size-12 -translate-y-1/2'
          />
          {t('Announcement Details')}
          <span aria-hidden className='gateway-stop' />
        </>
      }
      titleClassName='text-xl'
      headerClassName='relative min-h-12 justify-center gap-1 ps-15 pe-7'
      descriptionClassName='text-xs tabular-nums'
      description={
        date && Number.isFinite(date.getTime())
          ? `${t('Published:')} ${formatDateTimeObject(date)}`
          : undefined
      }
      contentClassName='gateway-public rounded-3xl sm:max-w-xl'
      contentHeight='auto'
      bodyClassName='space-y-4'
    >
      <ScrollArea className='[&_[data-slot=scroll-area-viewport]]:max-h-[min(58dvh,520px)]'>
        <div className='space-y-4 border-t pe-3 pt-4 wrap-anywhere'>
          {announcement?.content && (
            <div className='min-w-0'>
              <h3 className='mb-2 text-sm font-semibold'>{t('Content')}</h3>
              <RichContent breaks content={announcement.content} />
            </div>
          )}
          {announcement?.extra && (
            <div className='bg-muted/60 min-w-0 rounded-2xl p-4'>
              <h3 className='mb-2 text-sm font-semibold'>
                {t('Additional Information')}
              </h3>
              <RichContent
                breaks
                content={announcement.extra}
                className='text-muted-foreground'
              />
            </div>
          )}
        </div>
      </ScrollArea>
    </Dialog>
  )
}
