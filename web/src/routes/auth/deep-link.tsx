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
import { createFileRoute, redirect } from '@tanstack/react-router'
import { z } from 'zod'

import { DeepLinkAuthorizePage } from '@/features/auth/deep-link-page'
import { resolveAuthentication } from '@/lib/auth-session'
import { useAuthStore } from '@/stores/auth-store'

const deepLinkSearchSchema = z.object({
  client_redirect: z.string().optional(),
  code_challenge: z.string().optional(),
  code_challenge_method: z.string().optional(),
  client: z.string().optional(),
  client_version: z.string().optional(),
  device_id: z.string().optional(),
  device_name: z.string().optional(),
  platform: z.string().optional(),
})

export const Route = createFileRoute('/auth/deep-link')({
  validateSearch: deepLinkSearchSchema,
  beforeLoad: async () => {
    await resolveAuthentication()
    if (!useAuthStore.getState().auth.user) {
      const current = `${window.location.pathname}${window.location.search}`
      throw redirect({
        to: '/sign-in',
        search: { redirect: current },
        replace: true,
      })
    }
  },
  component: RouteComponent,
})

function RouteComponent() {
  const search = Route.useSearch()
  return <DeepLinkAuthorizePage search={search} />
}
