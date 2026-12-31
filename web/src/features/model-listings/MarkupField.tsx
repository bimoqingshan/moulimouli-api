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
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { isValidMarkup } from './api'

export function MarkupField({
  value,
  onChange,
  channelMarkup,
  disabled,
}: {
  value: string
  onChange: (value: string) => void
  channelMarkup?: number
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const invalid =
    !isValidMarkup(value) && (value !== '' || channelMarkup !== undefined)
  return (
    <div className='space-y-2'>
      <Label htmlFor='listing-markup'>
        {t('Selling price adjustment (%)')}
      </Label>
      <div className='flex flex-wrap gap-2'>
        <Input
          id='listing-markup'
          className='min-w-32 flex-1'
          type='number'
          step='any'
          max={10000}
          aria-invalid={invalid}
          aria-describedby={invalid ? 'listing-markup-error' : undefined}
          value={value}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
        />
        {channelMarkup !== undefined && (
          <Button
            variant='outline'
            disabled={!invalid && Number(value) === channelMarkup}
            onClick={() => onChange(String(channelMarkup))}
          >
            {t('Use channel markup')}
          </Button>
        )}
      </div>
      {invalid && (
        <p
          role='alert'
          id='listing-markup-error'
          className='text-destructive text-sm'
        >
          {t('Markup must be greater than -100% and at most 10000%.')}
        </p>
      )}
    </div>
  )
}
