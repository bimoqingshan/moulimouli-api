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
import { Link, useRouterState } from '@tanstack/react-router'
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { MouliBrandLogo } from '@/components/brand'
import { CustomerServiceButton } from '@/components/customer-service-button'
import { Dialog } from '@/components/dialog'
import { LanguageSwitcher } from '@/components/language-switcher'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { CatalogNotifications } from '@/features/pricing/components/CatalogNotifications'
import { useNotifications } from '@/hooks/use-notifications'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { useTopNavLinks } from '@/hooks/use-top-nav-links'
import { cn } from '@/lib/utils'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { defaultTopNavLinks } from '../config/top-nav.config'
import type { TopNavLink } from '../types'
import {
  getLocalizedProductName,
  useProductsConfig,
} from '@/features/products/api'
import { ProductsNavDropdown } from './products-nav-dropdown'

const AUTH_PROMPT_SECONDS = 5

type AuthPromptTarget = {
  title: string
  href: string
}

export interface PublicHeaderProps {
  navLinks?: TopNavLink[]
  mobileLinks?: TopNavLink[]
  navContent?: React.ReactNode
  showThemeSwitch?: boolean
  showLanguageSwitcher?: boolean
  logo?: React.ReactNode
  siteName?: string
  homeUrl?: string
  leftContent?: React.ReactNode
  rightContent?: React.ReactNode
  showNavigation?: boolean
  showAuthButtons?: boolean
  showNotifications?: boolean
  showCustomerService?: boolean
  className?: string
}

export function PublicHeader(props: PublicHeaderProps) {
  const {
    navLinks = defaultTopNavLinks,
    showThemeSwitch = true,
    showLanguageSwitcher = true,
    logo: customLogo,
    siteName: customSiteName,
    homeUrl = '/',
    showAuthButtons = true,
    showNotifications = true,
    showCustomerService = true,
  } = props

  const { t, i18n } = useTranslation()
  const productsQuery = useProductsConfig()
  const navLang = i18n.resolvedLanguage || i18n.language
  const mobileProducts = (productsQuery.data?.products ?? [])
    .filter((item) => item.enabled)
    .sort((a, b) => a.sortOrder - b.sortOrder)
  const openAuthModal = useAuthModalStore((state) => state.openAuthModal)
  const { status } = useStatus()
  const allowSignUp =
    !status?.self_use_mode_enabled && status?.register_enabled !== false
  const [scrolled, setScrolled] = useState(false)
  const [mobileOpen, setMobileOpen] = useState(false)
  const [authPromptTarget, setAuthPromptTarget] =
    useState<AuthPromptTarget | null>(null)
  const [authPromptSecondsLeft, setAuthPromptSecondsLeft] =
    useState(AUTH_PROMPT_SECONDS)
  const { auth } = useAuthStore()
  const {
    systemName,
    logo: systemLogo,
    loading,
    logoLoaded,
  } = useSystemConfig()
  const dynamicLinks = useTopNavLinks()
  const notifications = useNotifications()
  const routerState = useRouterState()
  const pathname = routerState.location.pathname

  const user = auth.user
  const isAuthenticated = !!user
  const displaySiteName = customSiteName || systemName
  const links = dynamicLinks.length > 0 ? dynamicLinks : navLinks

  let logoContent: ReactNode = (
    <MouliBrandLogo
      src={systemLogo}
      alt={displaySiteName}
      loading={loading}
      logoLoaded={logoLoaded}
      className='size-full rounded-lg object-contain'
    />
  )
  if (customLogo) logoContent = customLogo
  if (loading) logoContent = <Skeleton className='size-full rounded-lg' />

  let authContent = allowSignUp ? (
    <div className='flex items-center gap-1.5'>
      <Button
        type='button'
        variant='ghost'
        size='sm'
        className='text-muted-foreground hover:text-foreground h-9 rounded-full px-4 text-sm font-medium'
        onClick={() => openAuthModal('sign-in')}
      >
        {t('Sign in')}
      </Button>
      <Button
        type='button'
        size='sm'
        className='bg-primary text-primary-foreground hover:bg-primary/90 h-9 rounded-full px-5 text-sm font-medium'
        onClick={() => openAuthModal('sign-up')}
      >
        {t('Get Started')}
      </Button>
    </div>
  ) : (
    <Button
      type='button'
      size='sm'
      className='bg-primary text-primary-foreground hover:bg-primary/90 h-9 rounded-full px-5 text-sm font-medium'
      onClick={() => openAuthModal('sign-in')}
    >
      {t('Sign in')}
    </Button>
  )
  if (isAuthenticated) {
    authContent = (
      <div className='border-border/80 bg-secondary/75 flex items-center gap-2 rounded-full border py-1 pr-1.5 pl-3.5'>
        <Link
          to='/dashboard'
          className='text-foreground hover:text-foreground/80 text-xs font-medium transition-colors'
        >
          {t('Console')}
        </Link>
        <ProfileDropdown />
      </div>
    )
  }
  if (loading) authContent = <Skeleton className='h-8 w-20 rounded-full' />

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY >= 24)
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  useEffect(() => {
    document.body.style.overflow = mobileOpen ? 'hidden' : ''
    return () => {
      document.body.style.overflow = ''
    }
  }, [mobileOpen])

  useEffect(() => {
    if (!authPromptTarget) return

    const intervalId = window.setInterval(() => {
      setAuthPromptSecondsLeft((seconds) => Math.max(seconds - 1, 0))
    }, 1000)

    const timeoutId = window.setTimeout(() => {
      const redirect = authPromptTarget.href
      setAuthPromptTarget(null)
      openAuthModal('sign-in', redirect)
    }, AUTH_PROMPT_SECONDS * 1000)

    return () => {
      window.clearInterval(intervalId)
      window.clearTimeout(timeoutId)
    }
  }, [authPromptTarget, openAuthModal])

  const closeAuthPrompt = useCallback(() => {
    setAuthPromptTarget(null)
    setAuthPromptSecondsLeft(AUTH_PROMPT_SECONDS)
  }, [])

  const navigateToSignIn = useCallback(() => {
    const redirect = authPromptTarget?.href || '/'
    setAuthPromptTarget(null)
    openAuthModal('sign-in', redirect)
  }, [authPromptTarget?.href, openAuthModal])

  const handleNavLinkClick = useCallback(
    (
      event: React.MouseEvent<HTMLAnchorElement>,
      link: TopNavLink,
      closeMobile = false
    ) => {
      if (link.disabled) {
        event.preventDefault()
        return
      }

      if (link.requiresAuth) {
        event.preventDefault()
        if (closeMobile) {
          setMobileOpen(false)
        }
        setAuthPromptSecondsLeft(AUTH_PROMPT_SECONDS)
        setAuthPromptTarget({
          title: t(link.title),
          href: link.href,
        })
        return
      }

      if (closeMobile) {
        setMobileOpen(false)
      }
    },
    [t]
  )

  return (
    <>
      <header
        className={cn(
          'fixed inset-x-0 top-0 z-50 transition-colors duration-300 motion-reduce:transition-none',
          scrolled
            ? 'orbis-glass border-border/70 border-b'
            : 'border-b border-transparent bg-transparent'
        )}
      >
        <div className='mx-auto max-w-[1320px] px-4 sm:px-6 lg:px-8'>
          <nav className='flex h-16 items-center justify-between gap-3'>
            {/* Logo */}
            <div className='@container/system-brand flex min-w-0 flex-1 items-center gap-1 lg:min-w-48'>
              <Link
                to={homeUrl}
                className='group flex min-w-0 items-center gap-2.5'
              >
                <div className='flex size-7 shrink-0 items-center justify-center transition-transform duration-200 group-hover:scale-105'>
                  {logoContent}
                </div>
                <span
                  className='text-foreground max-w-48 truncate text-sm font-semibold tracking-tight'
                  title={displaySiteName}
                >
                  {loading ? (
                    <Skeleton className='h-4 w-16' />
                  ) : (
                    displaySiteName
                  )}
                </span>
              </Link>
            </div>

            {/* Desktop nav */}
            <div className='hidden min-w-0 shrink-0 items-center gap-1 lg:flex'>
              {links.map((link, index) => {
                const isActive = pathname === link.href
                const item = link.external ? (
                  <a
                    key={`${link.title}:${link.href}`}
                    href={link.href}
                    title={t(link.title)}
                    target='_blank'
                    rel='noopener noreferrer'
                    aria-disabled={link.disabled}
                    tabIndex={link.disabled ? -1 : undefined}
                    onClick={(event) => handleNavLinkClick(event, link)}
                    className={cn(
                      'text-muted-foreground hover:text-foreground relative shrink-0 whitespace-nowrap rounded-full px-3.5 py-1.5 text-sm font-normal transition-colors duration-200',
                      link.disabled && 'pointer-events-none opacity-50'
                    )}
                  >
                    {t(link.title)}
                  </a>
                ) : (
                  <Link
                    key={`${link.title}:${link.href}`}
                    to={link.href}
                    title={t(link.title)}
                    disabled={link.disabled}
                    onClick={(event) => handleNavLinkClick(event, link)}
                    className={cn(
                      'relative shrink-0 whitespace-nowrap rounded-full px-3.5 py-1.5 text-sm font-normal transition-colors duration-200',
                      isActive
                        ? 'bg-secondary text-foreground font-medium'
                        : 'text-muted-foreground hover:text-foreground',
                      link.disabled && 'pointer-events-none opacity-50'
                    )}
                  >
                    {t(link.title)}
                    {isActive && (
                      <span
                        aria-hidden='true'
                        className='orbis-active-dot absolute -bottom-1.5 left-1/2 size-1 -translate-x-1/2 rounded-full'
                      />
                    )}
                  </Link>
                )
                if (index === 0) {
                  return (
                    <div key={`${link.title}:${link.href}`} className='flex items-center gap-1'>
                      {item}
                      <ProductsNavDropdown pathname={pathname} />
                    </div>
                  )
                }
                return item
              })}
              {links.length === 0 && <ProductsNavDropdown pathname={pathname} />}

            </div>

            <div className='flex shrink-0 items-center gap-1 sm:gap-2'>
              {(showCustomerService ||
                showLanguageSwitcher ||
                showThemeSwitch ||
                showNotifications) && (
                <div className='bg-border/40 mx-2 hidden h-4 w-px lg:block' />
              )}

              {showCustomerService && <CustomerServiceButton />}
              {showLanguageSwitcher && (
                <div className='hidden lg:block'><LanguageSwitcher /></div>
              )}
              {showThemeSwitch && <ThemeSwitch />}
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

              {showAuthButtons && (
                <>
                  <div className='bg-border/70 mx-2 hidden h-5 w-px lg:block' />
                  <div className='hidden shrink-0 items-center lg:flex'>
                    {authContent}
                  </div>
                </>
              )}
              {showAuthButtons && !loading && isAuthenticated && (
                <div className='lg:hidden'><ProfileDropdown /></div>
              )}
              <Button
                type='button'
                variant='ghost'
                size='icon'
                className='size-9 lg:hidden'
                onClick={() => setMobileOpen((v) => !v)}
                aria-label={t('Toggle navigation menu')}
                aria-expanded={mobileOpen}
                aria-controls='public-navigation-overlay'
              >
                <div className='relative size-4'>
                  <span
                    className={cn(
                      'absolute inset-x-0 block h-[1.5px] origin-center rounded-full bg-current transition-all duration-300',
                      mobileOpen ? 'top-[7px] rotate-45' : 'top-[3px]'
                    )}
                  />
                  <span
                    className={cn(
                      'absolute inset-x-0 top-[7px] block h-[1.5px] rounded-full bg-current transition-all duration-300',
                      mobileOpen ? 'scale-x-0 opacity-0' : 'opacity-100'
                    )}
                  />
                  <span
                    className={cn(
                      'absolute inset-x-0 block h-[1.5px] origin-center rounded-full bg-current transition-all duration-300',
                      mobileOpen ? 'top-[7px] -rotate-45' : 'top-[11px]'
                    )}
                  />
                </div>
              </Button>
            </div>
          </nav>
        </div>
      </header>

      {/* Mobile full-screen overlay */}
      <div
        id='public-navigation-overlay'
        className={cn(
          'public-navigation-overlay fixed inset-0 z-40 backdrop-blur-2xl transition-all duration-500 ease-[cubic-bezier(0.16,1,0.3,1)] lg:pointer-events-none lg:hidden',
          mobileOpen
            ? 'pointer-events-auto opacity-100'
            : 'pointer-events-none opacity-0'
        )}
      >
        <div className='flex h-full flex-col justify-between px-8 pt-20 pb-10'>
          <nav className='flex flex-col gap-1 pt-12'>
            {links.map((link, i) => {
              const isActive = pathname === link.href
              const linkClassName = cn(
                'relative w-fit py-3 text-[clamp(2rem,9vw,3.4rem)] font-medium tracking-tight transition-all duration-500 ease-[cubic-bezier(0.16,1,0.3,1)] after:absolute after:right-0 after:bottom-2 after:left-0 after:h-px after:origin-left after:scale-x-0 after:bg-gradient-to-r after:from-primary after:to-secondary after:transition-transform hover:after:scale-x-100',
                mobileOpen
                  ? 'translate-y-0 opacity-100'
                  : 'translate-y-4 opacity-0',
                isActive
                  ? 'text-foreground after:scale-x-100'
                  : 'text-muted-foreground hover:text-foreground',
                link.disabled && 'pointer-events-none opacity-50'
              )
              const transitionStyle = {
                transitionDelay: mobileOpen ? `${100 + i * 50}ms` : '0ms',
              }
              if (link.external) {
                return (
                  <a
                    key={`${link.title}:${link.href}`}
                    href={link.href}
                    target='_blank'
                    rel='noopener noreferrer'
                    aria-disabled={link.disabled}
                    tabIndex={link.disabled ? -1 : undefined}
                    onClick={(event) => handleNavLinkClick(event, link, true)}
                    className={linkClassName}
                    style={transitionStyle}
                  >
                    {t(link.title)}
                  </a>
                )
              }
              return (
                <Link
                  key={`${link.title}:${link.href}`}
                  to={link.href}
                  disabled={link.disabled}
                  onClick={(event) => handleNavLinkClick(event, link, true)}
                  className={linkClassName}
                  style={transitionStyle}
                >
                  {t(link.title)}
                </Link>
              )
            })}
            <div className='mt-6 border-t border-border/50 pt-4'>
              <p className='text-muted-foreground mb-2 text-xs font-medium tracking-wider uppercase'>
                {t('Products')}
              </p>
              <div className='flex flex-col gap-2'>
                {mobileProducts.map((product) => {
                  const route = product.route?.trim()
                  if (route) {
                    return (
                      <Link
                        key={product.id}
                        to={route as '/'}
                        onClick={() => setMobileOpen(false)}
                        className='text-foreground/90 hover:text-foreground text-lg font-medium'
                      >
                        {getLocalizedProductName(product, navLang)}
                      </Link>
                    )
                  }
                  if (!product.externalUrl) return null
                  return (
                    <a
                      key={product.id}
                      href={product.externalUrl}
                      target='_blank'
                      rel='noopener noreferrer'
                      onClick={() => setMobileOpen(false)}
                      className='text-foreground/90 hover:text-foreground text-lg font-medium'
                    >
                      {getLocalizedProductName(product, navLang)}
                    </a>
                  )
                })}
                <Link
                  to={'/products' as '/'}
                  onClick={() => setMobileOpen(false)}
                  className='text-muted-foreground hover:text-foreground text-sm font-medium'
                >
                  {t('View all products')}
                </Link>
              </div>
            </div>
          </nav>

          <div
            className={cn(
              'flex flex-col gap-3 transition-all duration-500',
              mobileOpen
                ? 'translate-y-0 opacity-100'
                : 'translate-y-4 opacity-0'
            )}
            style={{ transitionDelay: mobileOpen ? '250ms' : '0ms' }}
          >
            {showAuthButtons &&
              (isAuthenticated ? (
                <Link
                  to='/dashboard'
                  onClick={() => setMobileOpen(false)}
                  className='bg-foreground text-background inline-flex h-12 items-center justify-center rounded-full text-base font-medium transition-opacity hover:opacity-90 active:opacity-80'
                >
                  {t('Go to Dashboard')}
                </Link>
              ) : (
                <div className='flex flex-col gap-2.5'>
                  <button
                    type='button'
                    onClick={() => {
                      setMobileOpen(false)
                      openAuthModal(allowSignUp ? 'sign-up' : 'sign-in')
                    }}
                    className='bg-foreground text-background inline-flex h-12 items-center justify-center rounded-full text-base font-medium transition-opacity hover:opacity-90 active:opacity-80'
                  >
                    {allowSignUp ? t('Get Started') : t('Sign in')}
                  </button>
                  {allowSignUp && (
                    <button
                      type='button'
                      onClick={() => {
                        setMobileOpen(false)
                        openAuthModal('sign-in')
                      }}
                      className='border-border/80 bg-secondary/40 text-foreground inline-flex h-12 items-center justify-center rounded-full border text-base font-medium transition-opacity hover:opacity-90 active:opacity-80'
                    >
                      {t('Sign in')}
                    </button>
                  )}
                </div>
              ))}
          </div>
        </div>
      </div>

      <Dialog
        open={!!authPromptTarget}
        onOpenChange={(open) => {
          if (!open) {
            closeAuthPrompt()
          }
        }}
        title={t('Sign in required')}
        description={t('Please sign in to view {{module}}.', {
          module: authPromptTarget?.title || '',
        })}
        contentClassName='sm:max-w-md'
        contentHeight='auto'
        footer={
          <>
            <Button variant='outline' onClick={closeAuthPrompt}>
              {t('Cancel')}
            </Button>
            <Button onClick={navigateToSignIn}>{t('Sign in now')}</Button>
          </>
        }
      >
        <div className='bg-muted/40 text-muted-foreground rounded-lg px-3 py-2 text-sm'>
          {t('Redirecting to sign in in {{seconds}} seconds.', {
            seconds: authPromptSecondsLeft,
          })}
        </div>
      </Dialog>
    </>
  )
}
