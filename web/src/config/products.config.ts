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
export type ProductIconKey = 'desktop' | 'aigc' | 'gateway'

export type ProductCatalogStatus = 'available' | 'beta' | 'coming-soon'

export interface ProductCatalogItem {
  readonly id: string
  readonly slug: string
  readonly titleKey: string
  readonly titleZh: string
  readonly descriptionKey: string
  readonly descriptionZh: string
  readonly badgeKey?: string
  readonly href: string
  readonly icon: ProductIconKey
  readonly status: ProductCatalogStatus
  readonly external?: boolean
}

/**
 * 可扩展的产品矩阵注册表。
 * 后续新增产品只需向此数组追加条目，首页顶部「产品」下拉菜单与移动端菜单会自动渲染。
 */
export const PRODUCT_CATALOG: readonly ProductCatalogItem[] = [
  {
    id: 'moulimouli-desktop',
    slug: 'desktop',
    titleKey: 'MouliMouli Desktop',
    titleZh: 'MouliMouli 桌面端',
    descriptionKey:
      'Local-first AI agent desktop workspace for macOS, Windows, and Linux',
    descriptionZh:
      '支持 macOS、Windows 与 Linux 的本地优先 AI Agent 桌面工作台',
    badgeKey: 'Desktop',
    href: '/products/desktop',
    icon: 'desktop',
    status: 'available',
  },
  {
    id: 'moulimouli-aigc',
    slug: 'aigc',
    titleKey: 'MouliMouli AIGC',
    titleZh: 'MouliMouli AIGC',
    descriptionKey:
      'AI storyboard, video, image, and infinite canvas creative studio',
    descriptionZh: 'AI 影视短剧、图片视频与无限画布创作工作台',
    badgeKey: 'AIGC',
    href: '/products/aigc',
    icon: 'aigc',
    status: 'coming-soon',
  },
]
