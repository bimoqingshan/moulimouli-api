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
import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'

import { useStatus } from '@/hooks/use-status'
import { getNotice } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'
import { useNotificationStore } from '@/stores/notification-store'

// Cached status snapshots can outlive the announcement editor that wrote them.
// Keep usable messages even when an optional field has an unexpected type.
const optionalText = z.string().optional().catch(undefined)
const announcementSchema = z.object({
  id: z.union([z.number(), z.string()]).optional().catch(undefined),
  type: z
    .enum(['default', 'ongoing', 'success', 'warning', 'error'])
    .optional()
    .catch(undefined),
  content: z.string().refine((content) => content.trim().length > 0),
  extra: optionalText,
  publishDate: z.union([z.string(), z.date()]).optional().catch(undefined),
  title: optionalText,
  link: optionalText,
})
export type AnnouncementItem = z.infer<typeof announcementSchema>

function noticeSignature(input: string): string {
  let hash = 0
  if (!input) return '0'

  for (let i = 0; i < input.length; i += 1) {
    const chr = input.charCodeAt(i)
    hash = (hash << 5) - hash + chr
    hash |= 0
  }

  return hash.toString(36)
}

export function getNoticeKey(notice: string): string {
  return `notice:${noticeSignature(notice)}`
}

/** An edit to a published announcement is a new revision, even if it keeps its ID. */
export function getAnnouncementKey(item: AnnouncementItem): string {
  const revision = noticeSignature(
    JSON.stringify({
      publishDate: item.publishDate || '',
      content: item.content.trim(),
      extra: item.extra?.trim() || '',
      type: item.type || '',
      title: item.title?.trim() || '',
      link: item.link?.trim() || '',
    })
  )
  return item.id == null ? `hash:${revision}` : `id:${item.id}:${revision}`
}

/**
 * Hook to manage notifications (Notice + Announcements)
 * Provides unread counts and read status management
 */
export function useNotifications() {
  const [popoverOpen, setPopoverOpen] = useState(false)
  const [activeTab, setActiveTab] = useState<'notice' | 'announcements'>(
    'notice'
  )

  // Fetch Notice from API
  const {
    data: noticeResponse,
    isLoading: noticeLoading,
    refetch: refetchNotice,
  } = useQuery({
    queryKey: ['notice'],
    queryFn: async () => requireServerSuccess(await getNotice()),
    staleTime: 1000 * 60 * 5, // 5 minutes
  })

  // Fetch Announcements from status
  const { status, loading: statusLoading } = useStatus()
  const announcementsEnabled = status?.announcements_enabled ?? false
  const announcements = useMemo<AnnouncementItem[]>(() => {
    if (!announcementsEnabled || !Array.isArray(status?.announcements)) {
      return []
    }
    return status.announcements
      .map((item) => announcementSchema.safeParse(item).data)
      .filter((item) => item !== undefined)
      .slice(0, 20)
  }, [announcementsEnabled, status?.announcements])

  const userId = useAuthStore((state) => state.auth.user?.id)
  const guest = userId === undefined
  const account = useNotificationStore(
    (state) => state.reminders[String(userId)]
  )
  const lastNotice = useNotificationStore((state) => state.lastReadNotice)
  const guestKeys = useNotificationStore((state) => state.readAnnouncementKeys)
  const markNoticeRead = useNotificationStore((state) => state.markNoticeRead)
  const markAnnouncementsRead = useNotificationStore(
    (state) => state.markAnnouncementsRead
  )
  const noticeContent = noticeResponse?.success
    ? (noticeResponse.data?.trim() ?? '')
    : ''
  const loading = noticeLoading || statusLoading
  const noticeRead = guest
    ? noticeContent === lastNotice
    : account?.readKeys?.includes(getNoticeKey(noticeContent))
  const noticeUnread = Number(Boolean(noticeContent) && !noticeRead)
  const readKeys = guest ? guestKeys : account?.readKeys
  const unreadKeys = useMemo(
    () =>
      announcements
        .map(getAnnouncementKey)
        .filter((key) => !readKeys?.includes(key)),
    [announcements, readKeys]
  )

  // The account dialog has a separate overview. Guests only see one tab at a time.
  useEffect(() => {
    if (!guest || !popoverOpen || loading) return
    if (activeTab === 'notice' && noticeUnread) markNoticeRead(noticeContent)
    if (activeTab === 'announcements' && unreadKeys.length) {
      markAnnouncementsRead(unreadKeys)
    }
  }, [
    activeTab,
    guest,
    loading,
    markAnnouncementsRead,
    markNoticeRead,
    noticeContent,
    noticeUnread,
    popoverOpen,
    unreadKeys,
  ])

  const handleOpenPopover = (tab?: 'notice' | 'announcements') => {
    const showTimeline =
      !noticeUnread &&
      (unreadKeys.length > 0 || (!noticeContent && announcements.length > 0))
    setActiveTab(tab ?? (showTimeline ? 'announcements' : 'notice'))
    setPopoverOpen(true)
  }

  return {
    // Data
    notice: noticeContent,
    announcements,
    loading,

    // Unread counts
    unreadCount: noticeUnread + unreadKeys.length,
    unreadNoticeCount: noticeUnread,
    unreadAnnouncementsCount: unreadKeys.length,

    // Popover state
    popoverOpen,
    setPopoverOpen: (open: boolean) =>
      open ? handleOpenPopover() : setPopoverOpen(false),
    activeTab,
    setActiveTab,

    // Actions
    openPopover: handleOpenPopover,
    closePopover: () => setPopoverOpen(false),
    refetchNotice,
  }
}
