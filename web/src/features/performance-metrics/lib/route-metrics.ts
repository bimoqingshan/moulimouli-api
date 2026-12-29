import type {
  PerfModelSummary,
  RouteDay,
  RouteMetricsData,
  RouteSummary,
} from '../types'

export type RouteMetricsState = 'ready' | 'loading' | 'error' | 'disabled'

function volumeWeighted(samples: RouteDay[]): RouteDay | undefined {
  let count = 0
  let succeeded = 0
  for (const sample of samples) {
    count += sample.request_count
    succeeded += sample.request_count * sample.success_rate
  }
  return count
    ? { request_count: count, success_rate: succeeded / count }
    : undefined
}

// Each line is one model, group and channel. Rates must be combined
// before rounding. Throughput and TTFT use other denominators, so they
// are displayed for a single measured line only.
export function summarizeRoutes(
  name: string,
  routes: RouteSummary[]
): PerfModelSummary | undefined {
  const total = volumeWeighted(routes)
  if (!total) return undefined
  if (routes.length === 1) return { ...routes[0], model_name: name }
  const latency = routes.reduce(
    (sum, r) => sum + r.avg_latency_ms * r.request_count,
    0
  )
  return {
    ...total,
    model_name: name,
    avg_latency_ms: latency / total.request_count,
    avg_tps: Number.NaN,
    days: routes[0].days.map(
      (_, i) => volumeWeighted(routes.flatMap((r) => r.days[i] ?? [])) ?? null
    ),
  }
}

export function indexRouteMetrics(data: RouteMetricsData['data']) {
  const byModel = new Map<string, RouteSummary[]>()
  for (const route of data.routes) {
    const routes = byModel.get(route.model_name) ?? []
    routes.push(route)
    byModel.set(route.model_name, routes)
  }
  const today = volumeWeighted(data.routes.flatMap((r) => r.days.at(-1) ?? []))
  return {
    byModel,
    today,
    enabled: data.enabled,
    start: data.window_start,
    end: data.window_end,
  }
}

export type RouteMetricsIndex = ReturnType<typeof indexRouteMetrics>

type RouteIdentity = { model_name: string; channel_id?: number }

export function lineHealth(
  metrics: RouteMetricsIndex | undefined,
  group: string,
  line: RouteIdentity
) {
  const samples = metrics?.byModel.get(line.model_name)
  if (!samples) return
  if (line.channel_id !== undefined) {
    return samples.find(
      (sample) =>
        sample.group === group && sample.channel_id === line.channel_id
    )
  }
  return summarizeRoutes(
    line.model_name,
    samples.filter((sample) => sample.group === group)
  )
}

// Historical rows have no channel. Count them once in group totals, never
// as measurements of a specific channel.
export function groupSamples(
  metrics: RouteMetricsIndex | undefined,
  group: string,
  lines: RouteIdentity[]
): RouteSummary[] {
  if (!metrics) return []
  const channels = new Map<string, Set<number | undefined>>()
  for (const line of lines) {
    const ids = channels.get(line.model_name) ?? new Set<number | undefined>()
    ids.add(line.channel_id)
    channels.set(line.model_name, ids)
  }
  const samples: RouteSummary[] = []
  for (const [name, ids] of channels) {
    for (const sample of metrics.byModel.get(name) ?? []) {
      if (sample.group !== group) continue
      if (
        !sample.channel_id ||
        ids.has(undefined) ||
        ids.has(sample.channel_id)
      ) {
        samples.push(sample)
      }
    }
  }
  return samples
}

export function modelHealth(
  metrics: RouteMetricsIndex | undefined,
  name: string,
  members: { model_name: string; enable_groups: string[] }[],
  group?: string
) {
  if (!metrics) return
  const routes: RouteSummary[] = []
  let unassigned = 0
  for (const member of members) {
    const samples = metrics.byModel.get(member.model_name)
    if (!samples) continue
    for (const route of samples) {
      if (group && group !== route.group) continue
      if (
        route.group === 'auto' ||
        !member.enable_groups.includes(route.group)
      ) {
        unassigned += route.request_count
      }
      routes.push(route)
    }
  }
  const result = summarizeRoutes(name, routes)
  if (result && unassigned) result.unassigned_count = unassigned
  return result
}
