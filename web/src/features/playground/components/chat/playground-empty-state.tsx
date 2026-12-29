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
import {
  BarChartIcon,
  ArrowDownLeft,
  CodeSquareIcon,
  GraduationCapIcon,
  NotepadTextIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { MouliOrb } from '@/components/brand'
import { Button } from '@/components/ui/button'

type PlaygroundEmptyStateProps = {
  onSelectPrompt: (prompt: string) => void
}

export function PlaygroundEmptyState({
  onSelectPrompt,
}: PlaygroundEmptyStateProps) {
  const { t } = useTranslation()
  const starterPrompts = [
    {
      icon: BarChartIcon,
      text: t('Analyze data'),
      example: t(
        'Calculate the median and mean response times for 80, 95, 110, 130 and 950 ms. Why do they differ?'
      ),
    },
    {
      icon: NotepadTextIcon,
      text: t('Summarize text'),
      example: t(
        'Summarize this update in one sentence. The new model is live. The mobile app is still in testing. Feedback is due Friday.'
      ),
    },
    {
      icon: CodeSquareIcon,
      text: t('Code'),
      example: t(
        'Write a Python function that removes duplicates from a list while preserving order. Include two tests.'
      ),
    },
    {
      icon: GraduationCapIcon,
      text: t('Get advice'),
      example: t(
        'How would you compare two models for customer support? Suggest three test questions and a scoring rubric.'
      ),
    },
  ]

  return (
    <div className='flex min-h-[min(520px,calc(100svh-18rem))] items-center justify-center py-5 md:py-12'>
      <div className='grid w-full max-w-xl gap-5 text-center'>
        <div className='mx-auto flex items-center justify-center'>
          <MouliOrb size={68} state='idle' />
        </div>

        <div className='grid gap-2'>
          <h2 className='display-heading text-2xl font-semibold tracking-tight text-balance md:text-3xl'>
            {t('Start a playground chat')}
          </h2>
          <p className='text-muted-foreground mx-auto max-w-lg text-sm leading-6 text-balance'>
            {t('Choose an example to edit, or write your own prompt.')}
          </p>
        </div>

        <div className='grid grid-cols-2 gap-2 sm:gap-3'>
          {starterPrompts.map(({ icon: Icon, text, example: prompt }) => {
            return (
              <Button
                type='button'
                title={prompt}
                className='hover:border-brand-accent/50 hover:bg-brand-accent-wash/50 h-auto min-h-12 min-w-0 justify-start gap-2 rounded-xl px-3 py-2.5 text-start text-sm leading-snug whitespace-normal sm:min-h-14 sm:px-4'
                key={text}
                onClick={() => onSelectPrompt(prompt)}
                variant='outline'
              >
                <Icon
                  aria-hidden='true'
                  className='text-brand-accent-ink size-[17px]'
                />
                <span className='wrap-anywhere'>{text}</span>
                <ArrowDownLeft
                  aria-hidden='true'
                  className='text-muted-foreground ms-auto hidden size-4 sm:block'
                />
              </Button>
            )
          })}
        </div>
      </div>
    </div>
  )
}
