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
import { useNavigate } from '@tanstack/react-router'
import {
  ArrowRight,
  ArrowUpDown,
  ChevronRight,
  CornerDownLeft,
  Laptop,
  Moon,
  SearchX,
  Sun,
} from 'lucide-react'
import React from 'react'
import { useTranslation } from 'react-i18next'

import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import { useSearch } from '@/context/search-provider'
import { useTheme } from '@/context/theme-provider'
import { useSidebarView } from '@/hooks/use-sidebar-view'

export function CommandMenu() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { theme, setTheme } = useTheme()
  const { open, setOpen } = useSearch()
  // Offer the same pages as the sidebar, so search never lists pages the
  // user's role or the sidebar settings hide.
  const { navGroups } = useSidebarView()

  const runCommand = React.useCallback(
    (command: () => unknown) => {
      setOpen(false)
      command()
    },
    [setOpen]
  )

  return (
    <CommandDialog
      modal
      open={open}
      onOpenChange={setOpen}
      title={t('Search')}
      description={t('Type a command or search...')}
      showCloseButton
    >
      <Command
        label={t('Search')}
        loop
        className='console-command h-auto min-h-0 p-0'
      >
        <CommandInput
          prominent
          aria-label={t('Search')}
          placeholder={t('Type a command or search...')}
          className='text-base sm:text-sm'
        />
        <CommandList className='hover-scrollbar max-h-[min(26rem,55dvh)] scroll-py-3 overscroll-contain p-2'>
          <CommandEmpty className='text-muted-foreground flex flex-col items-center gap-3 py-10'>
            <SearchX aria-hidden className='size-6' />
            {t('No results found.')}
          </CommandEmpty>
          {navGroups.map((group) => (
            <CommandGroup key={group.id || group.title} heading={group.title}>
              {group.items.map((navItem) => {
                const Icon = navItem.icon ?? ArrowRight
                if (navItem.url) {
                  return (
                    <CommandItem
                      key={`${navItem.title}-${navItem.url}`}
                      value={navItem.url}
                      keywords={[navItem.title, group.title]}
                      onSelect={() => {
                        runCommand(() => navigate({ to: navItem.url }))
                      }}
                    >
                      <Icon
                        aria-hidden='true'
                        className='text-muted-foreground size-4.5'
                      />
                      {navItem.title}
                    </CommandItem>
                  )
                }

                return navItem.items?.map((subItem) => (
                  <CommandItem
                    key={`${navItem.title}-${subItem.url}`}
                    value={subItem.url}
                    keywords={[navItem.title, subItem.title, group.title]}
                    onSelect={() => {
                      runCommand(() => navigate({ to: subItem.url }))
                    }}
                  >
                    <Icon
                      aria-hidden='true'
                      className='text-muted-foreground size-4.5'
                    />
                    {navItem.title} <ChevronRight /> {subItem.title}
                  </CommandItem>
                ))
              })}
            </CommandGroup>
          ))}
          <CommandSeparator />
          <CommandGroup heading={t('Theme')}>
            <CommandItem
              data-checked={theme === 'light'}
              onSelect={() => runCommand(() => setTheme('light'))}
            >
              <Sun /> <span>{t('Light')}</span>
            </CommandItem>
            <CommandItem
              data-checked={theme === 'dark'}
              onSelect={() => runCommand(() => setTheme('dark'))}
            >
              <Moon className='scale-90' />
              <span>{t('Dark')}</span>
            </CommandItem>
            <CommandItem
              data-checked={theme === 'system'}
              onSelect={() => runCommand(() => setTheme('system'))}
            >
              <Laptop />
              <span>{t('System')}</span>
            </CommandItem>
          </CommandGroup>
        </CommandList>
        <div
          aria-hidden='true'
          className='bg-muted/40 text-muted-foreground hidden flex-wrap items-center justify-end gap-x-5 gap-y-1 border-t px-5 py-3 text-xs sm:flex'
        >
          <span className='flex items-center gap-1.5'>
            <ArrowUpDown className='size-3.5' />
            {t('Move')}
          </span>
          <span className='flex items-center gap-1.5'>
            <CornerDownLeft className='size-3.5' />
            {t('Select')}
          </span>
          <span className='flex items-center gap-1.5'>
            <kbd>Esc</kbd>
            {t('Close')}
          </span>
        </div>
      </Command>
    </CommandDialog>
  )
}
