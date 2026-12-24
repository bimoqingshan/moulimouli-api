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
import { Link } from '@tanstack/react-router'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarRail,
  useSidebar,
} from '@/components/ui/sidebar'
import { useLayout } from '@/context/layout-provider'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { useSidebarView } from '@/hooks/use-sidebar-view'
import { formatQuota } from '@/lib/format'
import { MOTION_TRANSITION, MOTION_VARIANTS } from '@/lib/motion'
import { useAuthStore } from '@/stores/auth-store'

import { NavGroup } from './nav-group'
import { SidebarViewHeader } from './sidebar-view-header'
import { SystemBrand } from './system-brand'

/**
 * Application sidebar.
 *
 * Adopts the Vercel / Cloudflare "drill-in" pattern: the URL drives
 * which sidebar *view* is rendered. Clicking a top-level entry like
 * `System Settings` swaps the sidebar to a contextual workspace —
 * with a `← Back to Dashboard` affordance — instead of stacking the
 * sub-navigation inside the root tree.
 *
 * Architecture:
 *   - View resolution + filtering: {@link useSidebarView}
 *   - View registry: `layout/lib/sidebar-view-registry.ts`
 *   - Per-view header: {@link SidebarViewHeader}
 *
 * Adding a new nested view only requires registering a {@link SidebarView}
 * in the registry; this component requires no changes.
 */
export function AppSidebar() {
  const { t } = useTranslation()
  const { collapsible, variant } = useLayout()
  const { state } = useSidebar()
  const { key, view, navGroups } = useSidebarView()
  const shouldReduce = useReducedMotion()
  const isWalletVisible = useIsSidebarModuleVisible('/wallet')
  const quota = useAuthStore((s) => s.auth.user?.quota)
  const hasUser = useAuthStore((s) => !!s.auth.user)

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      {view ? (
        <SidebarViewHeader view={view} />
      ) : (
        <SidebarHeader className='flex h-16 shrink-0 flex-row items-center px-3'>
          <SystemBrand variant='sidebar' />
        </SidebarHeader>
      )}

      <SidebarContent className='py-2'>
        <AnimatePresence mode='wait' initial={false}>
          <motion.div
            key={key}
            initial={
              shouldReduce ? false : MOTION_VARIANTS.sidebarSlide.initial
            }
            animate={MOTION_VARIANTS.sidebarSlide.animate}
            exit={shouldReduce ? undefined : MOTION_VARIANTS.sidebarSlide.exit}
            transition={MOTION_TRANSITION.fast}
            className='flex flex-col'
          >
            {navGroups.map((props) => (
              <NavGroup key={props.id || props.title} {...props} />
            ))}
          </motion.div>
        </AnimatePresence>
      </SidebarContent>

      {hasUser && isWalletVisible && state !== 'collapsed' && (
        <SidebarFooter className='p-3'>
          <div className='border-border/80 bg-card/90 relative overflow-hidden rounded-2xl border p-3.5'>
            <div
              aria-hidden='true'
              className='pointer-events-none absolute inset-x-0 top-0 h-20 bg-[radial-gradient(ellipse_at_top,var(--brand-accent-wash),transparent_72%)]'
            />
            <div className='relative flex flex-col gap-3'>
              <div className='space-y-0.5'>
                <p className='text-muted-foreground text-[11px] font-medium'>
                  {t('Account Balance')}
                </p>
                <p className='text-foreground font-mono text-xl font-semibold tracking-tight tabular-nums'>
                  {formatQuota(quota ?? 0)}
                </p>
              </div>
              <Button
                size='sm'
                className='bg-primary text-primary-foreground hover:bg-primary/90 h-9 w-full rounded-full text-xs font-medium'
                render={<Link to='/wallet' />}
              >
                {t('Top Up')}
              </Button>
            </div>
          </div>
        </SidebarFooter>
      )}

      <SidebarRail />
    </Sidebar>
  )
}
