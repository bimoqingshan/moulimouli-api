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
import { Menu, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { MouliBrandLogo } from '@/components/brand'
import { CustomerServiceButton } from '@/components/customer-service-button'
import { Dialog } from '@/components/dialog'
import { LanguageSwitcher } from '@/components/language-switcher'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { CatalogNotifications } from '@/features/pricing/components/CatalogNotifications'
import {
  getLocalizedProductName,
  useProductsConfig,
} from '@/features/products/api'
import { useNotifications } from '@/hooks/use-notifications'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { useTopNavLinks } from '@/hooks/use-top-nav-links'
import { cn } from '@/lib/utils'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { defaultTopNavLinks } from '../config/top-nav.config'
import type { TopNavLink } from '../types'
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
  const closeButton = useRef<HTMLButtonElement>(null)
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
  const links = status || dynamicLinks.length > 0 ? dynamicLinks : navLinks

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
        className='text-muted-foreground hover:text-foreground h-10 rounded-lg px-3 text-sm font-medium'
        onClick={() => openAuthModal('sign-in')}
      >
        {t('Sign in')}
      </Button>
      <Button
        type='button'
        size='sm'
        className='bg-primary text-primary-foreground hover:bg-primary/90 h-10 rounded-xl px-4 text-sm font-semibold'
        onClick={() => openAuthModal('sign-up')}
      >
        {t('Get Started')}
      </Button>
    </div>
  ) : (
    <Button
      type='button'
      size='sm'
      className='bg-primary text-primary-foreground hover:bg-primary/90 h-10 rounded-xl px-4 text-sm font-semibold'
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
            ? 'orbis-glass border-border border-b'
            : 'border-b border-border/70 bg-background'
        )}
      >
        <div className='mx-auto max-w-[1280px] px-5 sm:px-8'>
          <nav className='flex h-16 items-center justify-between gap-2 lg:h-18 xl:gap-4'>
            {/* Logo */}
            <div className='@container/system-brand flex max-w-[55%] min-w-0 items-center gap-1 xl:max-w-[15%] xl:shrink-0'>
              <Link
                to={homeUrl}
                className='group flex min-w-0 items-center gap-2'
              >
                <div className='flex size-8 shrink-0 items-center justify-center transition-transform duration-200 group-hover:scale-105 sm:size-9'>
                  {logoContent}
                </div>
                <span
                  className='text-foreground truncate text-[17px] font-bold tracking-[-0.035em] sm:text-xl'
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
            <div className='hover-scrollbar hidden min-w-0 flex-1 items-center justify-center-safe gap-0 overflow-x-auto py-1 xl:flex'>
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
                      'text-muted-foreground hover:text-foreground relative shrink-0 whitespace-nowrap rounded-lg px-2.5 py-2 text-sm font-medium transition-colors duration-200',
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
                      'relative shrink-0 whitespace-nowrap rounded-lg px-2.5 py-2 text-sm font-medium transition-colors duration-200',
                      isActive
                        ? 'text-foreground font-semibold'
                        : 'text-muted-foreground hover:text-foreground',
                      link.disabled && 'pointer-events-none opacity-50'
                    )}
                  >
                    {t(link.title)}
                    {isActive && (
                      <span
                        aria-hidden='true'
                        className='bg-brand-accent absolute inset-x-2.5 bottom-0 h-0.5 rounded-full'
                      />
                    )}
                  </Link>
                )
                if (index === 0) {
                  return (
                    <div
                      key={`${link.title}:${link.href}`}
                      className='flex items-center gap-1'
                    >
                      {item}
                      <ProductsNavDropdown pathname={pathname} />
                    </div>
                  )
                }
                return item
              })}
              {links.length === 0 && (
                <ProductsNavDropdown pathname={pathname} />
              )}
            </div>

            <div className='flex shrink-0 items-center gap-0.5 sm:gap-1'>
              {showCustomerService && (
                <CustomerServiceButton className='hidden sm:inline-flex' />
              )}
              {showLanguageSwitcher && (
                <div className='hidden xl:block'>
                  <LanguageSwitcher />
                </div>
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
                  <div className='bg-border/70 mx-2 hidden h-5 w-px xl:block' />
                  <div className='hidden shrink-0 items-center xl:flex'>
                    {authContent}
                  </div>
                </>
              )}
              {showAuthButtons && !loading && isAuthenticated && (
                <div className='xl:hidden'>
                  <ProfileDropdown />
                </div>
              )}
              <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
                <SheetTrigger
                  render={
                    <Button
                      variant='ghost'
                      size='icon'
                      className='size-10 xl:hidden'
                      aria-label={t('Toggle navigation menu')}
                    />
                  }
                >
                  <Menu className='size-5' aria-hidden='true' />
                </SheetTrigger>
                <SheetContent
                  initialFocus={closeButton}
                  showCloseButton={false}
                  className='gateway-public w-[min(92vw,24rem)] gap-0'
                >
                  <SheetHeader className='flex-row items-center gap-2 border-b px-5 py-3'>
                    <SheetTitle className='mr-auto min-w-0 truncate text-lg font-bold'>
                      {displaySiteName}
                    </SheetTitle>
                    {showCustomerService && (
                      <CustomerServiceButton className='sm:hidden' />
                    )}
                    {showLanguageSwitcher && <LanguageSwitcher />}
                    <SheetClose
                      render={
                        <Button
                          ref={closeButton}
                          variant='ghost'
                          size='icon'
                          aria-label={t('Close menu')}
                        />
                      }
                    >
                      <X className='size-5' aria-hidden='true' />
                    </SheetClose>
                  </SheetHeader>
                  <nav className='min-h-0 flex-1 overflow-y-auto overscroll-contain p-3'>
                    {(props.mobileLinks ?? links).map((link) => {
                      const isActive = pathname === link.href
                      const linkClassName = cn(
                        'flex min-h-11 items-center rounded-xl px-3 py-2 text-base font-medium transition-colors',
                        isActive
                          ? 'bg-muted text-foreground'
                          : 'text-muted-foreground hover:bg-muted hover:text-foreground',
                        link.disabled && 'pointer-events-none opacity-50'
                      )
                      if (link.external) {
                        return (
                          <a
                            key={`${link.title}:${link.href}`}
                            href={link.href}
                            target='_blank'
                            rel='noopener noreferrer'
                            aria-disabled={link.disabled}
                            tabIndex={link.disabled ? -1 : undefined}
                            onClick={(event) =>
                              handleNavLinkClick(event, link, true)
                            }
                            className={linkClassName}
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
                          onClick={(event) =>
                            handleNavLinkClick(event, link, true)
                          }
                          className={linkClassName}
                        >
                          {t(link.title)}
                        </Link>
                      )
                    })}
                    <div className='mt-3 border-t px-3 pt-5'>
                      <p className='text-muted-foreground mb-2 text-xs font-medium tracking-wider uppercase'>
                        {t('Products')}
                      </p>
                      <div className='flex flex-col gap-1'>
                        {mobileProducts.map((product) => {
                          const route = product.route?.trim()
                          if (route) {
                            return (
                              <Link
                                key={product.id}
                                to={route as '/'}
                                onClick={() => setMobileOpen(false)}
                                className='text-foreground hover:text-brand-accent-ink flex min-h-11 items-center text-base font-medium'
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
                              className='text-foreground hover:text-brand-accent-ink flex min-h-11 items-center text-base font-medium'
                            >
                              {getLocalizedProductName(product, navLang)}
                            </a>
                          )
                        })}
                        <Link
                          to={'/products' as '/'}
                          onClick={() => setMobileOpen(false)}
                          className='text-muted-foreground hover:text-foreground flex min-h-11 items-center text-sm font-medium'
                        >
                          {t('View all products')}
                        </Link>
                      </div>
                    </div>
                  </nav>
                  {showAuthButtons && (
                    <SheetFooter className='gap-2 border-t p-5'>
                      {isAuthenticated ? (
                        <Button
                          render={<Link to='/dashboard' />}
                          onClick={() => setMobileOpen(false)}
                          className='h-11'
                        >
                          {t('Go to Dashboard')}
                        </Button>
                      ) : (
                        <>
                          <Button
                            className='h-11'
                            onClick={() => {
                              setMobileOpen(false)
                              openAuthModal(allowSignUp ? 'sign-up' : 'sign-in')
                            }}
                          >
                            {allowSignUp ? t('Get Started') : t('Sign in')}
                          </Button>
                          {allowSignUp && (
                            <Button
                              className='h-11'
                              variant='outline'
                              onClick={() => {
                                setMobileOpen(false)
                                openAuthModal('sign-in')
                              }}
                            >
                              {t('Sign in')}
                            </Button>
                          )}
                        </>
                      )}
                    </SheetFooter>
                  )}
                </SheetContent>
              </Sheet>
            </div>
          </nav>
        </div>
      </header>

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
