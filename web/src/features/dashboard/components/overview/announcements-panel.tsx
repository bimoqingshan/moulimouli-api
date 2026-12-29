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
import { ChevronRight, Megaphone } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useAnnouncements } from '@/features/dashboard/hooks/use-status-data'
import { getPreviewText } from '@/features/dashboard/lib'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { getAnnouncementColorClass } from '@/lib/colors'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

import { PanelWrapper } from '../ui/panel-wrapper'
import { AnnouncementDetailModal } from './announcement-detail-dialog'

export function AnnouncementsPanel() {
  const { t } = useTranslation()
  const { items: list, loading } = useAnnouncements()
  const [selectedAnnouncement, setSelectedAnnouncement] =
    useState<AnnouncementItem | null>(null)
  const [isDialogOpen, setIsDialogOpen] = useState(false)

  const handleAnnouncementClick = (item: AnnouncementItem) => {
    setSelectedAnnouncement(item)
    setIsDialogOpen(true)
  }

  return (
    <PanelWrapper
      title={
        <span className='flex items-center gap-2'>
          <IconBadge tone='warning' size='sm'>
            <Megaphone />
          </IconBadge>
          {t('Announcements')}
        </span>
      }
      description={t('Latest platform updates and notices')}
      loading={loading}
      empty={!list.length}
      emptyMessage={t('No announcements at this time')}
    >
      <ScrollArea className='[&_[data-slot=scroll-area-viewport]]:max-h-80'>
        <ul className='divide-y'>
          {list.map((item, index) => {
            const date = item.publishDate ? new Date(item.publishDate) : null
            return (
              <li key={item.id ?? index}>
                <Button
                  variant='ghost'
                  aria-haspopup='dialog'
                  onClick={() => handleAnnouncementClick(item)}
                  className='group h-auto w-full justify-start gap-3 rounded-none px-4 py-3.5 text-start whitespace-normal focus-visible:ring-inset sm:px-5'
                >
                  <span
                    className={cn(
                      'mt-1.5 size-2 shrink-0 self-start rounded-full',
                      getAnnouncementColorClass(item.type)
                    )}
                    aria-hidden='true'
                  />
                  <span className='flex min-w-0 flex-1 flex-col gap-1'>
                    <span className='line-clamp-2 text-sm leading-relaxed font-medium wrap-anywhere'>
                      {getPreviewText(item.content, 120) ||
                        t('Announcement Details')}
                    </span>
                    {date && Number.isFinite(date.getTime()) && (
                      <time
                        dateTime={date.toISOString()}
                        className='text-muted-foreground text-xs font-normal tabular-nums'
                      >
                        {formatDateTimeObject(date)}
                      </time>
                    )}
                  </span>
                  <ChevronRight
                    aria-hidden='true'
                    className='text-muted-foreground group-hover:text-[var(--brand-accent-ink)] motion-safe:transition-transform motion-safe:group-hover:translate-x-0.5'
                  />
                </Button>
              </li>
            )
          })}
        </ul>
      </ScrollArea>
      <AnnouncementDetailModal
        open={isDialogOpen}
        onOpenChange={setIsDialogOpen}
        announcement={selectedAnnouncement}
      />
    </PanelWrapper>
  )
}
