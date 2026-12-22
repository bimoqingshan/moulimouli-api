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
import { createFileRoute } from '@tanstack/react-router'

import {
  OidcAuthorizePage,
  type OidcAuthorizeSearchParams,
} from '@/features/auth/oidc-authorize-page'

function strParam(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() !== '' ? value : undefined
}

export const Route = createFileRoute('/auth/oidc')({
  validateSearch: (search: Record<string, unknown>): OidcAuthorizeSearchParams => ({
    client_id: strParam(search.client_id),
    redirect_uri: strParam(search.redirect_uri),
    response_type: strParam(search.response_type),
    scope: strParam(search.scope),
    state: strParam(search.state),
    nonce: strParam(search.nonce),
    code_challenge: strParam(search.code_challenge),
    code_challenge_method: strParam(search.code_challenge_method),
  }),
  component: function OidcRouteComponent() {
    const search = Route.useSearch()
    return <OidcAuthorizePage search={search} />
  },
})
