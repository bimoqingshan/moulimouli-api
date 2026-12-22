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
import { api } from '@/lib/api'

import type {
  ClientV1AbilityItem,
  ClientV1AnnouncementItem,
  ClientV1Envelope,
  ClientV1ModelCatalogConfig,
  ClientV1ModelConfigEntry,
  ClientV1OIDCConfigInput,
  ClientV1OIDCConfigView,
  ClientV1ProductsConfig,
  ClientV1TransferConfigInput,
  ClientV1TransferConfigView,
  ClientV1UpsertAbilityPayload,
} from './types'

function unwrap<T>(res: ClientV1Envelope<T>, fallback: string): T {
  if (res.code !== 0 || res.data === undefined) {
    throw new Error(res.message || fallback)
  }
  return res.data
}

export async function fetchAdminModelConfig(): Promise<ClientV1ModelCatalogConfig> {
  const res = await api.get<ClientV1Envelope<ClientV1ModelCatalogConfig>>(
    '/api/v1/admin/client-config/models'
  )
  return unwrap(res.data, 'Failed to load model config')
}

export async function saveAdminModelConfig(
  payload: ClientV1ModelCatalogConfig
): Promise<ClientV1ModelCatalogConfig> {
  const res = await api.put<ClientV1Envelope<ClientV1ModelCatalogConfig>>(
    '/api/v1/admin/client-config/models',
    payload
  )
  return unwrap(res.data, 'Failed to save model config')
}

export async function fetchPricingCandidates(): Promise<
  ClientV1ModelConfigEntry[]
> {
  const res = await api.get<ClientV1Envelope<ClientV1ModelConfigEntry[]>>(
    '/api/v1/admin/client-config/pricing-candidates'
  )
  return unwrap(res.data, 'Failed to load pricing candidates')
}

export async function fetchModelsPreview(): Promise<Record<string, unknown>> {
  const res = await api.get<ClientV1Envelope<Record<string, unknown>>>(
    '/api/v1/admin/client-config/models/preview'
  )
  return unwrap(res.data, 'Failed to load models preview')
}

export async function fetchAdminProductsConfig(): Promise<ClientV1ProductsConfig> {
  const res = await api.get<ClientV1Envelope<ClientV1ProductsConfig>>(
    '/api/v1/admin/client-config/products'
  )
  return unwrap(res.data, 'Failed to load products config')
}

export async function saveAdminProductsConfig(
  payload: ClientV1ProductsConfig
): Promise<ClientV1ProductsConfig> {
  const res = await api.put<ClientV1Envelope<ClientV1ProductsConfig>>(
    '/api/v1/admin/client-config/products',
    payload
  )
  return unwrap(res.data, 'Failed to save products config')
}

export async function fetchAdminAbilities(): Promise<ClientV1AbilityItem[]> {
  const res = await api.get<ClientV1Envelope<ClientV1AbilityItem[]>>(
    '/api/v1/admin/abilities'
  )
  return unwrap(res.data, 'Failed to load abilities')
}

export async function upsertAdminAbility(
  payload: ClientV1UpsertAbilityPayload
): Promise<ClientV1AbilityItem> {
  const res = await api.post<ClientV1Envelope<ClientV1AbilityItem>>(
    '/api/v1/admin/abilities',
    payload
  )
  return unwrap(res.data, 'Failed to save ability')
}

export async function deleteAdminAbility(
  abilityType: string,
  slug: string
): Promise<void> {
  const res = await api.delete<ClientV1Envelope<{ deleted: boolean }>>(
    `/api/v1/admin/abilities/${encodeURIComponent(abilityType)}/${encodeURIComponent(slug)}`
  )
  unwrap(res.data, 'Failed to delete ability')
}

export async function fetchAdminAnnouncements(): Promise<
  ClientV1AnnouncementItem[]
> {
  const res = await api.get<ClientV1Envelope<ClientV1AnnouncementItem[]>>(
    '/api/v1/admin/announcements'
  )
  return unwrap(res.data, 'Failed to load announcements')
}

export async function createAdminAnnouncement(payload: {
  title: string
  content: string
  level: 'info' | 'warning' | 'critical'
}): Promise<ClientV1AnnouncementItem> {
  const res = await api.post<ClientV1Envelope<ClientV1AnnouncementItem>>(
    '/api/v1/admin/announcements',
    payload
  )
  return unwrap(res.data, 'Failed to create announcement')
}

export async function closeAdminAnnouncement(
  id: string
): Promise<ClientV1AnnouncementItem> {
  const res = await api.post<ClientV1Envelope<ClientV1AnnouncementItem>>(
    `/api/v1/admin/announcements/${encodeURIComponent(id)}/close`
  )
  return unwrap(res.data, 'Failed to close announcement')
}

export async function fetchAdminOIDCConfig(): Promise<ClientV1OIDCConfigView> {
  const res = await api.get<ClientV1Envelope<ClientV1OIDCConfigView>>(
    '/api/v1/admin/client-config/oidc'
  )
  return unwrap(res.data, 'Failed to load OIDC config')
}

export async function saveAdminOIDCConfig(
  payload: ClientV1OIDCConfigInput
): Promise<ClientV1OIDCConfigView> {
  const res = await api.put<ClientV1Envelope<ClientV1OIDCConfigView>>(
    '/api/v1/admin/client-config/oidc',
    payload
  )
  return unwrap(res.data, 'Failed to save OIDC config')
}

export async function fetchAdminTransferConfig(): Promise<ClientV1TransferConfigView> {
  const res = await api.get<ClientV1Envelope<ClientV1TransferConfigView>>(
    '/api/v1/admin/client-config/transfers'
  )
  return unwrap(res.data, 'Failed to load transfer config')
}

export async function saveAdminTransferConfig(
  payload: ClientV1TransferConfigInput
): Promise<ClientV1TransferConfigView> {
  const res = await api.put<ClientV1Envelope<ClientV1TransferConfigView>>(
    '/api/v1/admin/client-config/transfers',
    payload
  )
  return unwrap(res.data, 'Failed to save transfer config')
}
