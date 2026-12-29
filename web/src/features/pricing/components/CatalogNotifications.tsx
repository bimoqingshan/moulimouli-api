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
import { lazy, Suspense, useState } from 'react'

import {
  NotificationBell,
  NotificationPopover,
  type NotificationPopoverProps,
} from '@/components/notification-popover'
import { getAnnouncementKey, getNoticeKey } from '@/hooks/use-notifications'
import { useStatus } from '@/hooks/use-status'
import { parseHeaderNavModulesFromStatus } from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'
import { useNotificationStore } from '@/stores/notification-store'

import { getCatalogUpdates } from '../api'
import { useCampaigns } from '../hooks/use-campaigns'
import type { Campaign } from '../lib/promotion'
import { CampaignDialog } from './Campaigns'

const CatalogDialog = lazy(() => import('./CatalogDialog'))

export function CatalogNotifications(props: NotificationPopoverProps) {
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const loginStartedAt = useAuthStore((s) => s.auth.session?.created_at)
  const campaigns = useCampaigns()
  const access = parseHeaderNavModulesFromStatus(
    status as Record<string, unknown> | null
  ).pricing
  if (!user) {
    if (campaigns.open && !props.open) {
      return <CampaignDialog items={campaigns.auto} onClose={campaigns.close} />
    }
    return <NotificationPopover {...props} campaigns={campaigns.active} />
  }
  const account = `${user.id}:${user.group ?? ''}`
  return (
    <AccountNotifications
      key={account}
      account={account}
      reminderAccount={String(user.id)}
      loginStartedAt={loginStartedAt}
      catalogEnabled={Boolean(status && access.enabled)}
      {...props}
      campaigns={campaigns.active}
      automatic={campaigns.auto}
      campaignOpen={campaigns.open}
      closeCampaigns={campaigns.close}
    />
  )
}

export function AccountNotifications(
  props: NotificationPopoverProps & {
    account: string
    reminderAccount?: string
    loginStartedAt?: number
    catalogEnabled?: boolean
    campaigns?: Campaign[]
    automatic?: Campaign[]
    campaignOpen?: boolean
    closeCampaigns?: () => void
  }
) {
  const [manual, setManual] = useState(false)
  const reminderAccount = props.reminderAccount ?? props.account
  const reminder = useNotificationStore((s) => s.reminders[reminderAccount])
  const dismissReminder = useNotificationStore((s) => s.dismissReminder)
  const lastRead = useNotificationStore(
    (s) => s.lastCatalogUpdate[props.account]
  )
  const read = useNotificationStore((s) => s.readCatalogUpdate)
  const updates = useQuery({
    queryKey: ['catalog-updates', props.account],
    queryFn: async () => requireServerSuccess(await getCatalogUpdates()).data,
    enabled: props.catalogEnabled ?? true,
    refetchInterval: 60000,
    staleTime: 30000,
    retry: false,
  })
  const scheduled = props.campaignOpen ? props.automatic : []
  const changes =
    props.catalogEnabled === false ? [] : (updates.data?.changes ?? [])
  const latest = changes[0]?.id
  const previous = changes.findIndex((change) => change.id === lastRead)
  const unreadUpdates = previous < 0 ? changes.length : previous
  const keys = props.announcements.map(getAnnouncementKey)
  if (props.notice) keys.push(getNoticeKey(props.notice))
  const newMessage =
    props.unreadCount > 0 &&
    keys.some((key) => !reminder?.promptedKeys?.includes(key))
  const today = new Date().toDateString()
  const loginReminder =
    props.loginStartedAt !== undefined &&
    props.loginStartedAt !== reminder?.loginStartedAt &&
    Boolean(latest || props.notice || props.announcements.length)
  const autoOpen =
    reminder?.mutedOn !== today &&
    !props.loading &&
    Boolean(props.campaignOpen || unreadUpdates || newMessage || loginReminder)
  const open = manual || props.open || autoOpen

  function close(muteToday: boolean, viewedKeys: ReadonlySet<string>) {
    if (props.campaignOpen) props.closeCampaigns?.()
    if (latest) read(props.account, latest)
    // The overview shows one announcement alongside model changes. Dismissing the
    // prompt must not silently clear items that were only available on another tab.
    const readKeys = keys.filter(
      (key) => viewedKeys.has(key) || reminder?.readKeys?.includes(key)
    )
    dismissReminder(reminderAccount, {
      ...(muteToday && { mutedOn: today }),
      ...(!props.loading && {
        loginStartedAt: props.loginStartedAt,
        promptedKeys: keys,
        readKeys,
      }),
    })
    if (props.open) props.onOpenChange(false)
    setManual(false)
  }

  return (
    <>
      <NotificationBell
        unreadCount={props.unreadCount + unreadUpdates}
        className={props.className}
        aria-haspopup='dialog'
        aria-expanded={open}
        onClick={() => {
          setManual(true)
          if (props.catalogEnabled !== false && updates.isStale) {
            void updates.refetch()
          }
        }}
      />
      {open && (
        <Suspense fallback={null}>
          <CatalogDialog
            account={props.account}
            updates={updates.data}
            loadingUpdates={updates.isLoading}
            onRetry={updates.isError ? () => void updates.refetch() : undefined}
            catalogEnabled={props.catalogEnabled ?? true}
            notifications={{
              ...props,
              campaigns: manual || props.open ? props.campaigns : scheduled,
            }}
            onClose={close}
          />
        </Suspense>
      )}
    </>
  )
}
