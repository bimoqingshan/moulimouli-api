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
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [props.enableShortcut])

  return (
    <div className={cn('group/search relative min-w-0', props.className)}>
      <Search
        aria-hidden='true'
        className='text-muted-foreground group-focus-within/search:text-brand-accent-ink pointer-events-none absolute start-4 top-1/2 size-5 -translate-y-1/2 motion-safe:transition-colors'
      />
      <Input
        ref={inputRef}
        type='search'
        placeholder={props.placeholder || t('Search models...')}
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        onKeyDown={(event) => {
          if (
            event.key !== 'Escape' ||
            event.nativeEvent.isComposing ||
            event.defaultPrevented
          ) {
            return
          }
          if (event.currentTarget.value) {
            if (props.enableShortcut === false) return
            event.preventDefault()
            props.onClear()
          } else {
            event.currentTarget.blur()
          }
        }}
        aria-keyshortcuts={
          props.enableShortcut === false ? undefined : 'Control+K Meta+K'
        }
        className='border-foreground/15 bg-card focus-visible:border-brand-accent focus-visible:ring-brand-accent/15 h-13 rounded-2xl ps-12 pe-12 shadow-[0_2px_4px_rgb(0_0_0/0.03),0_6px_18px_rgb(0_0_0/0.03)] focus-visible:ring-3 motion-reduce:transition-none sm:h-14 sm:pe-20 md:text-[15px] [&::-webkit-search-cancel-button]:hidden'
        aria-label={t('Search models')}
      />
      <div className='absolute end-3 top-1/2 flex -translate-y-1/2 items-center gap-1'>
        {props.value ? (
          <Button
            variant='ghost'
            size='icon'
            onClick={() => {
              props.onClear()
              inputRef.current?.focus()
            }}
            className='text-muted-foreground hover:text-foreground size-9 rounded-full'
            aria-label={t('Clear search')}
          >
            <X className='size-4' />
          </Button>
        ) : (
          props.enableShortcut !== false && (
            <kbd
              aria-hidden
              className='bg-muted/65 text-muted-foreground pointer-events-none hidden rounded-lg border px-2 py-1 font-mono text-[11px] shadow-2xs sm:inline-block'
            >
              {navigator.platform.startsWith('Mac') ? '⌘ K' : 'Ctrl K'}
            </kbd>
          )
        )}
      </div>
    </div>
  )
}
