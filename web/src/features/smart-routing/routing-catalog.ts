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
import {
  groupSamples,
  modelHealth,
  summarizeRoutes,
  type RouteMetricsIndex,
} from '@/features/performance-metrics/lib/route-metrics'
import {
  groupRoutes,
  routeFamilies,
} from '@/features/pricing/lib/route-families'
import type { PricingModel } from '@/features/pricing/types'
import { classifyModel } from '@/lib/model-classification'

export type RoutingModel = ReturnType<typeof buildRoutingCatalog>[number]

export function buildRoutingCatalog(
  authorizedModels: PricingModel[],
  pool: string[],
  rules: ReadonlyMap<string, string[]>,
  metrics?: RouteMetricsIndex
) {
  return routeFamilies(authorizedModels).map((family) => {
    const name = family.model_name
    const routes = pool.filter((g) => family.enable_groups.includes(g))
    const override = rules.get(name)
    const active = override
      ? override.filter((g) => routes.includes(g))
      : routes
    const groups = groupRoutes(family, active, rules)
    const aliases = family.members.filter(
      (m) => m.model_name !== name && rules.has(m.model_name)
    )
    const routeCount = groups.reduce((sum, g) => sum + g.lines.length, 0)
    const restricted =
      !!override ||
      aliases.length > 0 ||
      active.length !== family.enable_groups.length
    const health = restricted
      ? summarizeRoutes(
          name,
          groups.flatMap((g) => groupSamples(metrics, g.group, g.lines))
        )
      : modelHealth(metrics, name, family.members)
    const classification = classifyModel(name, family.vendor_name, family)
    return {
      ...family,
      ...classification,
      groups,
      override,
      aliases,
      routeCount,
      health,
    }
  })
}
