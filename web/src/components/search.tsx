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
import { SearchIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useSearch } from '@/context/search-provider'
import { cn } from '@/lib/utils'

import { Button } from './ui/button'

type SearchProps = {
  className?: string
  type?: React.HTMLInputTypeAttribute
  placeholder?: string
}

export function Search({ className = '', placeholder }: SearchProps) {
  const { t } = useTranslation()
  const { setOpen } = useSearch()
  const apple =
    typeof navigator !== 'undefined' &&
    /Mac|iPhone|iPad|iPod/.test(navigator.platform)
  const resolvedPlaceholder = placeholder ?? t('Search')
  return (
    <Button
      variant='outline'
      className={cn(
        'group text-muted-foreground hover:text-foreground relative size-9 flex-none justify-center rounded-lg border-transparent bg-transparent p-0 text-sm font-normal shadow-none dark:border-transparent dark:bg-transparent @3xl/content:w-40 @3xl/content:justify-start @3xl/content:border-border @3xl/content:bg-card @3xl/content:ps-8 @3xl/content:pe-14 @3xl/content:dark:border-input @3xl/content:dark:bg-card @5xl/content:w-48',
        className
      )}
      onClick={() => setOpen(true)}
      aria-label={resolvedPlaceholder}
      aria-keyshortcuts='Control+K Meta+K'
      aria-haspopup='dialog'
    >
      <SearchIcon
        aria-hidden='true'
        className='absolute start-2.5 top-1/2 -translate-y-1/2'
        size={15}
      />
      <span className='hidden truncate @3xl/content:block'>
        {resolvedPlaceholder}
      </span>
      <kbd
        aria-hidden='true'
        className='bg-background/70 group-hover:bg-background border-border/70 pointer-events-none absolute end-1.5 top-1/2 hidden h-5 -translate-y-1/2 items-center gap-0.5 rounded-md border px-1.5 font-mono text-[10px] font-medium opacity-100 select-none @3xl/content:flex'
      >
        <span className='text-[11px]'>{apple ? '⌘' : 'Ctrl'}</span>
        {t('K')}
      </kbd>
    </Button>
  )
}
