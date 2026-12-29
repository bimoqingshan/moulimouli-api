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
import type { Column } from '@tanstack/react-table'
import { Check as CheckIcon, PlusCircle as PlusCircledIcon } from 'lucide-react'
import type * as React from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Separator } from '@/components/ui/separator'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

type DataTableFacetedFilterProps<TData, TValue> = {
  column?: Column<TData, TValue>
  title?: string
  options: {
    label: string
    value: string
    icon?: React.ComponentType<{ className?: string }>
    iconNode?: React.ReactNode
    count?: number
  }[]
  /** Enable single select mode (only one option can be selected at a time) */
  singleSelect?: boolean
}

export function DataTableFacetedFilter<TData, TValue>({
  column,
  title,
  options,
  singleSelect = false,
}: DataTableFacetedFilterProps<TData, TValue>) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.language)
  const facets = column?.getFacetedUniqueValues()
  const filterValue = column?.getFilterValue() as string[] | undefined
  const selectedValues = new Set(filterValue)

  const handleOptionSelect = (optionValue: string) => {
    const nextSelectedValues = getNextSelectedValues(
      selectedValues,
      optionValue,
      singleSelect
    )

    column?.setFilterValue(
      nextSelectedValues.length ? nextSelectedValues : undefined
    )
  }

  return (
    <Popover>
      <PopoverTrigger
        render={
          <Button
            variant='outline'
            className={cn(
              'h-10 max-w-full rounded-xl sm:h-9',
              selectedValues.size > 0 &&
                'border-brand-accent/35 bg-brand-accent-wash text-brand-accent-ink hover:border-brand-accent/60 hover:bg-brand-accent-wash hover:text-brand-accent-ink aria-expanded:bg-brand-accent-wash aria-expanded:text-brand-accent-ink dark:hover:bg-brand-accent-wash'
            )}
          />
        }
      >
        {selectedValues.size > 0 ? (
          <CheckIcon aria-hidden='true' className='size-4' />
        ) : (
          <PlusCircledIcon
            aria-hidden='true'
            className='text-muted-foreground size-4'
          />
        )}
        <span className='truncate'>{title}</span>
        {selectedValues.size > 0 && (
          <>
            <Separator
              orientation='vertical'
              className='bg-brand-accent/30 mx-0.5 h-4'
            />
            <Badge
              variant='secondary'
              className='bg-card text-brand-accent-ink rounded-md px-1.5 font-medium lg:hidden'
            >
              {formatNumber(selectedValues.size, locale)}
            </Badge>
            <div className='hidden min-w-0 gap-1 lg:flex'>
              {selectedValues.size > 2 ? (
                <Badge
                  variant='secondary'
                  className='bg-card text-brand-accent-ink rounded-md px-1.5 font-medium'
                >
                  {formatNumber(selectedValues.size, locale)} {t('selected')}
                </Badge>
              ) : (
                options
                  .filter((option) => selectedValues.has(option.value))
                  .map((option) => (
                    <Badge
                      variant='secondary'
                      key={option.value}
                      className='bg-card text-brand-accent-ink max-w-36 min-w-0 shrink rounded-md px-1.5 font-medium'
                    >
                      <span className='truncate' title={t(option.label)}>
                        {t(option.label)}
                      </span>
                    </Badge>
                  ))
              )}
            </div>
          </>
        )}
      </PopoverTrigger>
      <PopoverContent
        className='w-72 max-w-[calc(100vw-2rem)] rounded-2xl p-0'
        align='start'
      >
        <Command>
          <CommandInput placeholder={title} aria-label={title} />
          <CommandList>
            <CommandEmpty>{t('No results found.')}</CommandEmpty>
            <CommandGroup>
              {options.map((option) => {
                const isSelected = selectedValues.has(option.value)
                const count =
                  option.count ?? (facets?.get(option.value) || undefined)
                const icon =
                  option.iconNode ??
                  (option.icon && <option.icon className='size-4' />)
                return (
                  <CommandItem
                    key={option.value}
                    className='min-h-10 rounded-lg sm:min-h-9'
                    onSelect={() => handleOptionSelect(option.value)}
                  >
                    <div
                      className={cn(
                        'flex size-4 shrink-0 items-center justify-center rounded-[5px] border motion-safe:transition-colors',
                        isSelected
                          ? 'border-brand-accent-ink bg-brand-accent-ink text-card'
                          : 'border-foreground/30 [&_svg]:invisible'
                      )}
                    >
                      <CheckIcon
                        aria-hidden='true'
                        className='size-3.5 text-current'
                      />
                    </div>
                    {icon && (
                      <span className='text-muted-foreground flex size-4 items-center justify-center'>
                        {icon}
                      </span>
                    )}
                    <span
                      className='min-w-0 flex-1 truncate'
                      title={t(option.label)}
                    >
                      {t(option.label)}
                    </span>
                    {count !== undefined && (
                      <span className='text-muted-foreground ms-auto flex h-4 min-w-4 items-center justify-center text-xs tabular-nums'>
                        {formatNumber(count, locale)}
                      </span>
                    )}
                  </CommandItem>
                )
              })}
            </CommandGroup>
            {selectedValues.size > 0 && (
              <>
                <CommandSeparator />
                <CommandGroup>
                  <CommandItem
                    onSelect={() => column?.setFilterValue(undefined)}
                    className='text-brand-accent-ink min-h-10 justify-center rounded-lg text-center sm:min-h-9'
                  >
                    {t('Clear filters')}
                  </CommandItem>
                </CommandGroup>
              </>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}

function getNextSelectedValues(
  selectedValues: Set<string>,
  optionValue: string,
  singleSelect: boolean
): string[] {
  if (singleSelect) {
    return selectedValues.has(optionValue) ? [] : [optionValue]
  }

  const nextSelectedValues = new Set(selectedValues)
  if (nextSelectedValues.has(optionValue)) {
    nextSelectedValues.delete(optionValue)
  } else {
    nextSelectedValues.add(optionValue)
  }

  return [...nextSelectedValues]
}
