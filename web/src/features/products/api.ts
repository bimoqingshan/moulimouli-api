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

import { PRODUCT_CATALOG } from '@/config/products.config'
import { api } from '@/lib/api'

export type ProductStatus = 'available' | 'beta' | 'coming-soon'

export interface PublicProductItem {
  id: string
  slug: string
  name: string
  nameZh: string
  description: string
  descriptionZh: string
  route: string
  externalUrl?: string
  icon: string
  badge?: string
  status: ProductStatus
  enabled: boolean
  sortOrder: number
}

export interface PublicDesktopDownloads {
  macArm64: string
  macX64: string
  winX64: string
  linuxAppImage: string
  androidApk?: string
  iosIpa?: string
}

export interface PublicDesktopProductConfig {
  latestVersion: string
  releaseNotesUrl: string
  tagline: string
  taglineZh: string
  downloads: PublicDesktopDownloads
  highlights: string[]
  highlightsZh: string[]
}

export interface PublicProductsConfig {
  products: PublicProductItem[]
  desktop: PublicDesktopProductConfig
}

export const DEFAULT_PUBLIC_PRODUCTS_CONFIG: PublicProductsConfig = {
  products: PRODUCT_CATALOG.map((item, idx) => ({
    id: item.id,
    slug: item.slug,
    name: item.titleKey,
    nameZh: item.titleZh,
    description: item.descriptionKey,
    descriptionZh: item.descriptionZh,
    route: item.external ? '' : item.href,
    externalUrl: item.external ? item.href : undefined,
    icon: item.icon,
    badge: item.badgeKey,
    status: item.status,
    enabled: true,
    sortOrder: (idx + 1) * 10,
  })),
  desktop: {
    latestVersion: '0.6.53',
    releaseNotesUrl: '',
    tagline:
      'One account, unified subscriptions, instant models inside your desktop AI workspace.',
    taglineZh:
      '一个账号、统一订阅、模型即时下发到桌面端 AI 工作台。',
    downloads: {
      macArm64: '',
      macX64: '',
      winX64: '',
      linuxAppImage: '',
      androidApk: '',
      iosIpa: '',
    },
    highlights: [
      'One-click browser OAuth PKCE sign-in with zero plaintext token leaks',
      'Live subscription & quota sync via SSE with automatic model catalog delivery',
      'Built-in multi-protocol relay supporting OpenAI, Responses, and Anthropic Claude',
      'Hosted Skills, MCP tools, Plugins, and Bundles marketplace',
    ],
    highlightsZh: [
      '浏览器 OAuth PKCE 一键授权登录，零明文 Token 泄露',
      'SSE 实时同步订阅与配额状态，模型清单自动下发到客户端',
      '内置多协议中继，无缝兼容 OpenAI、Responses 与 Anthropic Claude',
      '托管 Skills、MCP 工具、插件与扩展包市场',
    ],
  },
}

interface ClientV1Envelope<T> {
  code: number
  message?: string
  data?: T
}

export const PUBLIC_PRODUCTS_QUERY_KEY = ['public', 'products'] as const

export function useProductsConfig() {
  return useQuery({
    queryKey: PUBLIC_PRODUCTS_QUERY_KEY,
    queryFn: async () => {
      try {
        const res = await api.get<ClientV1Envelope<PublicProductsConfig>>(
          '/api/v1/products',
          { skipErrorHandler: true }
        )
        if (res.data.code !== 0 || !res.data.data) {
          return DEFAULT_PUBLIC_PRODUCTS_CONFIG
        }
        return res.data.data
      } catch {
        return DEFAULT_PUBLIC_PRODUCTS_CONFIG
      }
    },
    placeholderData: DEFAULT_PUBLIC_PRODUCTS_CONFIG,
    staleTime: 60_000,
  })
}

export function isChineseLanguage(lang?: string): boolean {
  if (!lang) return false
  return lang.toLowerCase().startsWith('zh')
}

export function getLocalizedProductName(
  item: PublicProductItem,
  lang?: string
): string {
  if (isChineseLanguage(lang) && item.nameZh) return item.nameZh
  return item.name
}

export function getLocalizedProductDescription(
  item: PublicProductItem,
  lang?: string
): string {
  if (isChineseLanguage(lang) && item.descriptionZh) return item.descriptionZh
  return item.description
}

export function buildProductSsoLaunchUrl(externalUrl: string): string {
  const trimmed = externalUrl.trim()
  if (!trimmed) return ''
  try {
    const url = new URL(trimmed)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      return trimmed
    }
    if (url.pathname === '/' || url.pathname === '') {
      url.pathname = '/login'
      url.searchParams.set('sso', 'oidc')
      url.searchParams.set('next', '/')
    } else if (url.pathname === '/login' && !url.searchParams.has('sso')) {
      url.searchParams.set('sso', 'oidc')
      if (!url.searchParams.has('next')) {
        url.searchParams.set('next', '/')
      }
    }
    return url.toString()
  } catch {
    return trimmed
  }
}
