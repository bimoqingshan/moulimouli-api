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
import { z } from 'zod'

const external = z.url({ protocol: /^https$/ }).refine((raw) => {
  if (!URL.canParse(raw)) return false
  const url = new URL(raw)
  return !url.username && !url.password
})
const campaign = z
  .object({
    title: z.string().trim().min(1),
    body: z.string().trim().min(1),
    cover: external.optional(),
    action: z.string().trim().min(1),
    target: z
      .string()
      .regex(
        /^\/(pricing|wallet|docs|playground|sign-up|dashboard|keys)(?:[?#].*)?$/
      ),
    start: z.iso.datetime({ offset: true }),
    end: z.iso.datetime({ offset: true }),
    audience: z.enum(['all', 'guest', 'member', 'new']),
    frequency: z.enum(['once', 'daily', 'manual']),
  })
  .refine((c) => Date.parse(c.end) > Date.parse(c.start))
export const promotionSchema = z
  .object({
    campaigns: z.array(campaign),
    references: z.array(
      z.object({
        model: z.string().trim().min(1),
        source: external,
        date: z.iso.date(),
        input: z.number().nonnegative(),
        output: z.number().nonnegative(),
        cache: z.number().nonnegative().optional(),
      })
    ),
  })
  .refine(
    (c) =>
      new Set(c.references.map((r) => r.model)).size === c.references.length
  )
export type Promotion = z.infer<typeof promotionSchema>
export type Campaign = Promotion['campaigns'][number]
export type Reference = Promotion['references'][number]
export function validPromotion(value?: string) {
  if (!value) return true
  try {
    return promotionSchema.safeParse(JSON.parse(value)).success
  } catch {
    return false
  }
}
export const emptyPromotion: Promotion = { campaigns: [], references: [] }
export function visibleCampaigns(
  campaigns: Campaign[],
  user: { request_count?: number } | null,
  now: number
) {
  return campaigns.filter(
    (c) =>
      Date.parse(c.start) <= now &&
      now < Date.parse(c.end) &&
      (c.audience === 'all' ||
        (!user && c.audience === 'guest') ||
        (user && c.audience === 'member') ||
        (user?.request_count === 0 && c.audience === 'new'))
  )
}
