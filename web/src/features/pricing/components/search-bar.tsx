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
import { Search, X } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

export interface SearchBarProps {
  value: string
  onChange: (value: string) => void
  onClear: () => void
  placeholder?: string
  enableShortcut?: boolean
  className?: string
}

export function SearchBar(props: SearchBarProps) {
  const { t } = useTranslation()
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      if (
        e.defaultPrevented ||
        e.isComposing ||
        inputRef.current?.closest('[inert],[aria-hidden="true"]')
      ) {
        return
      }
      if (
        props.enableShortcut !== false &&
        (e.metaKey || e.ctrlKey) &&
        e.key.toLowerCase() === 'k'
      ) {
        e.preventDefault()
        inputRef.current?.focus()
        inputRef.current?.select()
      }
      if (
        e.key === 'Escape' &&
        document.activeElement === inputRef.current &&
        !inputRef.current?.value
      ) {
        inputRef.current?.blur()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [props.enableShortcut])

  return (
    <div className={cn('relative', props.className)}>
      <Search
        aria-hidden='true'
        className='text-brand-accent pointer-events-none absolute top-1/2 left-4 size-[18px] -translate-y-1/2'
      />
      <Input
        ref={inputRef}
        type='search'
        placeholder={props.placeholder || t('Search models...')}
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        className='border-input bg-card focus:border-brand-accent/80 h-12 rounded-xl pr-12 pl-11 shadow-xs sm:pr-16 [&::-webkit-search-cancel-button]:hidden'
        aria-label={t('Search models')}
      />
      <div className='absolute top-1/2 right-3 flex -translate-y-1/2 items-center gap-1'>
        {props.value ? (
          <Button
            variant='ghost'
            size='icon'
            onClick={() => {
              props.onClear()
              inputRef.current?.focus()
            }}
            className='text-muted-foreground hover:text-foreground size-8 rounded-full'
            aria-label={t('Clear search')}
          >
            <X className='size-4' />
          </Button>
        ) : (
          props.enableShortcut !== false && (
            <kbd className='bg-muted/80 text-muted-foreground border-border/70 pointer-events-none hidden rounded-md border px-1.5 py-0.5 font-mono text-[10px] sm:inline-block'>
              {navigator.platform.startsWith('Mac') ? '⌘ K' : 'Ctrl K'}
            </kbd>
          )
        )}
      </div>
    </div>
  )
}
