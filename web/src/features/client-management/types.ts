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
import type { PublicProductsConfig } from '@/features/products/api'

export interface ClientV1ModelCost {
  input: number
  output: number
  cacheRead: number
  cacheWrite: number
}

export interface ClientV1ModelConfigEntry {
  id: string
  modelId: string
  name: string
  api: string
  enabled: boolean
  reasoning: boolean
  reasoningLevels?: string[]
  defaultReasoningLevel?: string
  input: string[]
  contextWindow: number
  maxTokens?: number
  cost: ClientV1ModelCost
  allowedGroups?: string[]
  requireSubscription?: boolean
  sortOrder: number
}

export interface ClientV1ModelCatalogConfig {
  providerKey: string
  displayName: string
  icon?: string
  publicBaseUrlOverride?: string
  syncPricingEnabled: boolean
  fallbackModel: string
  models: ClientV1ModelConfigEntry[]
}

export type ClientV1ProductsConfig = PublicProductsConfig

export interface ClientV1AbilityItem {
  slug: string
  type: 'skill' | 'mcp' | 'plugin' | 'bundle'
  name: string
  description: string
  license: string
  version: string
  author: string
  icon: string
  category: string
  tags: string[]
  sha256?: string
  download_count?: number
  published?: boolean
  updated_at?: string
}

export interface ClientV1UpsertAbilityPayload {
  slug: string
  type: 'skill' | 'mcp' | 'plugin' | 'bundle'
  name: string
  description: string
  license?: string
  version: string
  author?: string
  category?: string
  tags?: string[]
  published?: number
  archive_base64?: string
}

export interface ClientV1AnnouncementItem {
  id: string
  title: string
  content: string
  level: 'info' | 'warning' | 'critical'
  active: boolean
  created_at: string
  closed_at?: string
}

export interface ClientV1OIDCClientView {
  clientId: string
  name: string
  hasSecret: boolean
  redirectUris: string[]
  allowedScopes: string[]
  enabled: boolean
}

export interface ClientV1OIDCConfigView {
  issuer: string
  clients: ClientV1OIDCClientView[]
}

export interface ClientV1OIDCClientInput {
  clientId: string
  name: string
  clientSecret?: string
  redirectUris: string[]
  allowedScopes: string[]
  enabled: boolean
}

export interface ClientV1OIDCConfigInput {
  issuer: string
  clients: ClientV1OIDCClientInput[]
}

export interface ClientV1TransferTargetView {
  id: string
  name: string
  nameZh: string
  endpointUrl: string
  hasSecret: boolean
  creditsPerUsd: number
  unitLabel: string
  unitLabelZh: string
  minUsd: number
  maxUsd: number
  enabled: boolean
}

export interface ClientV1TransferConfigView {
  targets: ClientV1TransferTargetView[]
}

export interface ClientV1TransferTargetInput {
  id: string
  name: string
  nameZh: string
  endpointUrl: string
  hmacSecret?: string
  creditsPerUsd: number
  unitLabel: string
  unitLabelZh: string
  minUsd: number
  maxUsd: number
  enabled: boolean
}

export interface ClientV1TransferConfigInput {
  targets: ClientV1TransferTargetInput[]
}

export interface ClientV1Envelope<T> {
  code: number
  message?: string
  data?: T
}
