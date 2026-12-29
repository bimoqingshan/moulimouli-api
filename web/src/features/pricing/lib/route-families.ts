import { FILTER_ALL } from '../constants'
import type { ChannelRoute, PricingModel } from '../types'
import { withOrdinaryPricing, withPluginPricing } from './plugin-pricing'

export type RouteLine = PricingModel & { channel_id?: number }

export function channelLines(model: PricingModel, group?: string) {
  const channels = (model.channel_routes ?? []).filter(
    (channel) =>
      channel.group !== 'auto' &&
      model.enable_groups.includes(channel.group) &&
      (!group || group === FILTER_ALL || group === channel.group)
  )
  if (!group || group === FILTER_ALL) {
    channels.sort(
      (a, b) =>
        (model.group_ratio?.[a.group] ?? Infinity) -
        (model.group_ratio?.[b.group] ?? Infinity)
    )
  }
  return channels.map((channel) => ({
    ...routePricing(model, channel.group, channel),
    group: channel.group,
    channel_id: channel.channel_id,
    enable_groups: [channel.group],
    channel_routes: undefined,
  }))
}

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
      .flatMap((member): RouteLine[] => {
        if (!member.channel_routes) return [routePricing(member, group)]
        return channelLines(member, group)
      })
    return lines.length ? [{ group, lines }] : []
  })
}

export type RouteGroup = ReturnType<typeof groupRoutes>[number]

export function routePricing(
  model: PricingModel,
  group: string,
  channel?: ChannelRoute
): PricingModel {
  // Group maps from older responses cannot disambiguate multiple channels.
  const plugin = channel ? channel.plugin_key : model.route_plugins?.[group]
  const expression = channel
    ? channel.billing_expr
    : model.route_billing_expr?.[group]
  const variant = model.billing_plugin_variants?.find(
    (v) => v.plugin_key === plugin
  )
  if (variant) {
    const price = withPluginPricing(model, variant)
    if (channel && expression) {
      return {
        ...price,
        billing_mode: 'tiered_expr',
        billing_expr: expression,
        price_unset: false,
      }
    }
    return {
      ...price,
      price_unset:
        variant.billing_mode === 'ratio'
          ? model.price_unset
          : !variant.billing_expr,
    }
  }
  if (channel && plugin && model.billing_plugin_variants?.length) {
    return {
      ...withOrdinaryPricing(model),
      billing_expr: undefined,
      price_unset: true,
    }
  }
  if (expression) {
    return {
      ...(plugin && channel ? model : withOrdinaryPricing(model)),
      billing_mode: 'tiered_expr' as const,
      billing_expr: expression,
      billing_plugin_variants: undefined,
      price_unset: false,
    }
  }
  if (channel && model.billing_plugin_variants?.length) {
    return withOrdinaryPricing(model)
  }
  return model
}
