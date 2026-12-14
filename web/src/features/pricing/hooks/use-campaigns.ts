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
import { useEffect, useState } from 'react'

import { useAuthStore } from '@/stores/auth-store'

import { visibleCampaigns, type Campaign } from '../lib/promotion'
import { usePromotion } from './use-promotion'

function campaignKey(c: Campaign) {
  return JSON.stringify([c.start, c.title, c.target])
}
export function useCampaigns() {
  const user = useAuthStore((s) => s.auth.user)
  const { campaigns } = usePromotion()
  const [now, setNow] = useState(Date.now)
  const [dismissed, setDismissed] = useState('')
  useEffect(() => {
    if (!campaigns.length) return
    const timer = window.setInterval(() => setNow(Date.now()), 30000)
    return () => window.clearInterval(timer)
  }, [campaigns])
  const active = visibleCampaigns(campaigns, user, now)
  const key = `campaigns:${user?.id ?? 'guest'}`
  const day = new Date(now).toDateString()
  const once = active.filter((c) => c.frequency === 'once')
  const auto = active.filter(
    (c) =>
      c.frequency === 'daily' ||
      (c.frequency === 'once' &&
        !localStorage.getItem(`${key}:${campaignKey(c)}`))
  )
  const open =
    dismissed !== key + day &&
    auto.length > 0 &&
    localStorage.getItem(key) !== day
  function close() {
    setDismissed(key + day)
    localStorage.setItem(key, day)
    for (const c of once) {
      localStorage.setItem(`${key}:${campaignKey(c)}`, 'read')
    }
  }
  return { active, auto, open, close }
}
