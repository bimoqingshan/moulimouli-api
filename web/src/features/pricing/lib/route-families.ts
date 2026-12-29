import type { PricingModel } from '../types'
import { withPluginPricing } from './plugin-pricing'

export function routeFamilies<T extends PricingModel>(models: T[]) {
  const visible = new Set(models.map((m) => m.model_name))
  const families = new Map<string, T[]>()
  for (const model of models) {
    const root =
      model.route_root && visible.has(model.route_root)
        ? model.route_root
        : model.model_name
    const members = families.get(root) ?? []
    if (model.model_name === root) members.unshift(model)
    else members.push(model)
    families.set(root, members)
  }
  return Array.from(families.values(), (members) => {
    members.sort((a, b) => (a.route_order ?? 0) - (b.route_order ?? 0))
    return {
      ...members[0],
      members,
      enable_groups: [...new Set(members.flatMap((m) => m.enable_groups))],
    }
  })
}

export type RouteFamily = ReturnType<typeof routeFamilies>[number]

// Preserve the search order and restore siblings only from the authorized catalog.
export function matchingFamilies(
  models: PricingModel[],
  catalog: RouteFamily[]
) {
  const byMember = new Map<string, RouteFamily>()
  for (const family of catalog) {
    for (const member of family.members) byMember.set(member.model_name, family)
  }
  const matched = new Map<RouteFamily, PricingModel>()
  for (const model of models) {
    const family = byMember.get(model.model_name)
    if (!family) continue
    if (!matched.has(family) || model.model_name === family.model_name) {
      matched.set(family, model)
    }
  }
  return matched
}

export function groupRoutes(
  family: RouteFamily,
  groups: string[],
  rules?: ReadonlyMap<string, string[]>
) {
  return groups.flatMap((group) => {
    const lines = family.members
      .filter(
        (member) =>
          member.enable_groups.includes(group) &&
          (rules?.get(member.model_name)?.includes(group) ?? true)
      )
      .map((member) => routePricing(member, group))
    return lines.length ? [{ group, lines }] : []
  })
}

export type RouteGroup = ReturnType<typeof groupRoutes>[number]

export function routePricing(model: PricingModel, group: string) {
  const plugin = model.route_plugins?.[group]
  const variant = model.billing_plugin_variants?.find(
    (v) => v.plugin_key === plugin
  )
  if (!variant) return model
  return {
    ...withPluginPricing(model, variant),
    price_unset: !variant.billing_expr,
  }
}
