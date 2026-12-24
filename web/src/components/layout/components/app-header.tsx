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
import { Link, useLocation } from '@tanstack/react-router'
import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ConfigDrawer } from '@/components/config-drawer'
import { CustomerServiceButton } from '@/components/customer-service-button'
import { LanguageSwitcher } from '@/components/language-switcher'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { CatalogNotifications } from '@/features/pricing/components/CatalogNotifications'
import { SystemUpdateAction } from '@/features/system-update/system-update-action'
import { useNotifications } from '@/hooks/use-notifications'
import { useSidebarView } from '@/hooks/use-sidebar-view'
import { useStatus } from '@/hooks/use-status'
import { useTopNavLinks } from '@/hooks/use-top-nav-links'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'

import { defaultTopNavLinks } from '../config/top-nav.config'
import { checkIsActive } from '../lib/url-utils'
import type { NavGroup, TopNavLink } from '../types'
import { Header } from './header'
import { SystemBrand } from './system-brand'
import { TopNav } from './top-nav'

/**
 * General application Header component
 * Integrates navigation bar, search, configuration and profile functions
 *
 * @example
 * // Basic usage
 * <AppHeader />
 *
 * @example
 * // Custom navigation links
 * <AppHeader navLinks={customLinks} />
 *
 * @example
 * // Hide navigation bar and search box
 * <AppHeader showTopNav={false} showSearch={false} />
 *
 * @example
 * // Fully customize left and right content
 * <AppHeader
 *   leftContent={<CustomLeft />}
 *   rightContent={<CustomRight />}
 * />
 */
type AppHeaderProps = {
  /**
   * Custom navigation links, uses default global navigation or dynamically generated from backend if not provided
   */
  navLinks?: TopNavLink[]
  /**
   * Whether to show top navigation bar
   * @default true
   */
  showTopNav?: boolean
  /**
   * Left content, overrides TopNav if provided
   */
  leftContent?: React.ReactNode
  /**
   * Whether to show search box
   * @default true
   */
  showSearch?: boolean
  /**
   * Custom right content, overrides default right content if provided
   */
  rightContent?: React.ReactNode
  /**
   * Whether to show notification button
   * @default true
   */
  showNotifications?: boolean
  /**
   * Whether to show contact support button
   * @default true
   */
  showCustomerService?: boolean
  /**
   * Whether to show config drawer
   * @default true
   */
  showConfigDrawer?: boolean
  /**
   * Whether to show profile dropdown
   * @default true
   */
  showProfileDropdown?: boolean
}

function findActiveBreadcrumb(
  groups: NavGroup[],
  href: string
): { group: string; page: string } | null {
  for (const group of groups) {
    for (const item of group.items) {
      if (item.items) {
        for (const sub of item.items) {
          if (checkIsActive(href, sub)) {
            return { group: group.title, page: sub.title }
          }
        }
      } else if (checkIsActive(href, item)) {
        return { group: group.title, page: item.title }
      }
    }
  }
  return null
}

export function AppHeader({
  navLinks = defaultTopNavLinks,
  showTopNav = true,
  leftContent,
  showSearch = true,
  rightContent,
  showNotifications = true,
  showCustomerService = true,
  showConfigDrawer = true,
  showProfileDropdown = true,
}: AppHeaderProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const canViewPricing = getModuleAccessFromStatus(status, 'pricing').enabled
  const { navGroups } = useSidebarView()
  const href = useLocation({ select: (location) => location.href })
  const breadcrumb = findActiveBreadcrumb(navGroups, href)

  // Prioritize dynamically generated links from backend
  const dynamicLinks = useTopNavLinks()
  const links = dynamicLinks.length > 0 ? dynamicLinks : navLinks

  // Notifications hook
  const notifications = useNotifications()

  return (
    <Header>
      <div className='@container/system-brand flex min-w-0 flex-1 items-center gap-2'>
        <div className='md:hidden'>
          <SystemBrand variant='inline' />
        </div>
        {breadcrumb ? (
          <nav
            aria-label={t('Breadcrumb')}
            className='hidden min-w-0 items-center gap-1.5 text-sm md:flex'
          >
            <span className='text-muted-foreground truncate'>
              {breadcrumb.group}
            </span>
            <ChevronRight
              className='text-muted-foreground/50 size-3.5 shrink-0'
              aria-hidden='true'
            />
            <span className='text-foreground truncate font-medium'>
              {breadcrumb.page}
            </span>
          </nav>
        ) : (
          <div className='hidden md:block'>
            <SystemBrand variant='inline' />
          </div>
        )}
        <SystemUpdateAction presentation='version' />
      </div>

      {leftContent ? (
        <div className='ms-2 flex items-center'>{leftContent}</div>
      ) : null}

      {rightContent ?? (
        <div className='ms-auto flex shrink-0 items-center gap-1 sm:gap-2'>
          {showTopNav && (
            <div className='me-1 hidden lg:block'>
              <TopNav links={links} />
            </div>
          )}
          {showSearch && (
            <Search className='w-8 flex-none [&>span]:hidden sm:[&>span]:inline' />
          )}
          {showNotifications && (
            <CatalogNotifications
              open={notifications.popoverOpen}
              onOpenChange={notifications.setPopoverOpen}
              unreadCount={notifications.unreadCount}
              activeTab={notifications.activeTab}
              onTabChange={notifications.setActiveTab}
              notice={notifications.notice}
              announcements={notifications.announcements}
              loading={notifications.loading}
            />
          )}
          {showCustomerService && <CustomerServiceButton />}
          <LanguageSwitcher />
          {showConfigDrawer && <ConfigDrawer />}
          {canViewPricing && showProfileDropdown ? (
            <div className='border-border/80 bg-secondary/75 hidden items-center gap-2 rounded-full border py-1 pr-1.5 pl-3 sm:flex'>
              <Link
                to='/pricing'
                className='text-foreground hover:text-foreground/80 text-xs font-medium transition-colors'
              >
                {t('Model Square')}
              </Link>
              <ProfileDropdown />
            </div>
          ) : null}
          {showProfileDropdown && (
            <div className={canViewPricing ? 'sm:hidden' : undefined}>
              <ProfileDropdown />
            </div>
          )}
        </div>
      )}
    </Header>
  )
}
