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
import { ArrowUpRight, Globe2 } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

import type { TopNavLink } from '../types'

type TopNavProps = React.HTMLAttributes<HTMLElement> & {
  links: TopNavLink[]
  activeHref?: string
}

/**
 * 顶部导航栏组件
 * 在大屏幕显示水平导航，在小屏幕显示下拉菜单
 */
export function TopNav({
  className,
  links,
  activeHref,
  ...props
}: TopNavProps) {
  const { t } = useTranslation()
  // 规范化链接，确保所有可选属性都有默认值
  const normalizedLinks = useMemo(
    () =>
      links.map((link) => ({
        isActive: link.href === activeHref,
        disabled: false,
        external: false,
        ...link,
      })),
    [links, activeHref]
  )

  return (
    <>
      {/* 移动端下拉菜单 */}
      <div className='ms-auto shrink-0 @min-[70rem]/content:hidden'>
        <DropdownMenu modal={false}>
          <DropdownMenuTrigger
            render={
              <Button
                size='icon'
                variant='ghost'
                className='size-9 rounded-full'
                aria-label={t('Header navigation')}
              />
            }
          >
            <Globe2 aria-hidden='true' className='size-[18px]' />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side='bottom'
            sideOffset={10}
            align='center'
            className='min-w-48 p-1.5'
          >
            {normalizedLinks.map(
              ({ title, href, isActive, disabled, external }) => (
                <DropdownMenuItem
                  key={`${title}-${href}`}
                  disabled={disabled}
                  className='aria-[current=location]:bg-brand-accent-wash aria-[current=location]:text-brand-accent-ink min-h-10 gap-3 rounded-lg px-3'
                  render={
                    external ? (
                      <a
                        href={href}
                        target='_blank'
                        rel='noopener noreferrer'
                        className={!isActive ? 'text-muted-foreground' : ''}
                      />
                    ) : (
                      <Link
                        to={href}
                        activeOptions={{ exact: true }}
                        aria-current={isActive ? 'location' : undefined}
                        className={!isActive ? 'text-muted-foreground' : ''}
                        disabled={disabled}
                      />
                    )
                  }
                >
                  {title}
                  {external && (
                    <ArrowUpRight aria-hidden className='ms-auto size-4' />
                  )}
                </DropdownMenuItem>
              )
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      {/* 桌面端水平导航 */}
      <nav
        aria-label={t('Header navigation')}
        className={cn(
          'site-nav mx-auto hidden min-w-0 shrink items-center gap-0.5 @min-[70rem]/content:flex',
          className
        )}
        {...props}
      >
        {normalizedLinks.map(({ title, href, isActive, disabled, external }) =>
          external ? (
            <a
              key={`${title}-${href}`}
              aria-current={isActive ? 'location' : undefined}
              href={href}
              aria-disabled={disabled}
              tabIndex={disabled ? -1 : undefined}
              onClick={disabled ? (event) => event.preventDefault() : undefined}
              target='_blank'
              rel='noopener noreferrer'
              title={title}
              className='site-nav-item'
            >
              <span className='truncate'>{title}</span>
              <ArrowUpRight aria-hidden className='size-3.5 shrink-0' />
            </a>
          ) : (
            <Link
              key={`${title}-${href}`}
              to={href}
              activeOptions={{ exact: true }}
              aria-current={isActive ? 'location' : undefined}
              disabled={disabled}
              title={title}
              className='site-nav-item'
            >
              <span className='truncate'>{title}</span>
            </Link>
          )
        )}
      </nav>
    </>
  )
}
