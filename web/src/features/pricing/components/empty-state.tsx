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
import { RotateCcw, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState as EmptyResults } from '@/components/empty-state'
import { Button } from '@/components/ui/button'

export interface EmptyStateProps {
  searchQuery?: string
  hasActiveFilters: boolean
  onClearFilters: () => void
}

export function EmptyState(props: EmptyStateProps) {
  const { t } = useTranslation()
  const hasSearch = Boolean(props.searchQuery?.trim())

  return (
    <EmptyResults
      icon={hasSearch ? Search : undefined}
      title={t('No models found')}
      description={
        hasSearch
          ? t(
              'No results for "{{query}}". Try adjusting your search or filters.',
              {
                query: props.searchQuery,
              }
            )
          : t('No models match your current filters.')
      }
      bordered
      className='min-h-60 rounded-2xl px-5 py-8 text-pretty wrap-anywhere sm:min-h-72 sm:rounded-3xl'
      action={
        (props.hasActiveFilters || hasSearch) && (
          <Button
            variant='outline'
            className='h-auto min-h-10 max-w-full rounded-xl px-4 py-2 whitespace-normal'
            onClick={props.onClearFilters}
          >
            <RotateCcw aria-hidden className='size-4' />
            {t('Clear all filters')}
          </Button>
        )
      }
    />
  )
}
