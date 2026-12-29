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
import type { MouseEvent } from 'react'

import {
  useAuthModalStore,
  type AuthModalMode,
} from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

// Keep a real route for opening in a new tab and for already signed-in users.
export function authModalLink(mode: AuthModalMode, redirectTo?: string) {
  return {
    to: `/${mode}` as const,
    search: redirectTo ? { redirect: redirectTo } : undefined,
    preload: false as const,
    'aria-haspopup': 'dialog' as const,
    onClick(event: MouseEvent<HTMLAnchorElement>) {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        event.shiftKey ||
        useAuthStore.getState().auth.user
      ) {
        return
      }

      event.preventDefault()
      useAuthModalStore.getState().openAuthModal(mode, redirectTo)
    },
  }
}

// Route guards still handle direct visits, new tabs, and expired sessions.
export function promptForSignIn(event: MouseEvent<HTMLAnchorElement>) {
  const { pathname, search, hash } = event.currentTarget
  authModalLink('sign-in', pathname + search + hash).onClick(event)
}
