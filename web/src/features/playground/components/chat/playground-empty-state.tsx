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

import chatScene from '@/assets/scenes/chat.webp'
import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'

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
      tone: 'info',
      text: t('Analyze data'),
      example: t(
        'Calculate the median and mean response times for 80, 95, 110, 130 and 950 ms. Why do they differ?'
      ),
    },
    {
      icon: NotepadTextIcon,
      tone: 'success',
      text: t('Summarize text'),
      example: t(
        'Summarize this update in one sentence. The new model is live. The mobile app is still in testing. Feedback is due Friday.'
      ),
    },
    {
      icon: CodeSquareIcon,
      tone: 'chart-4',
      text: t('Code'),
      example: t(
        'Write a Python function that removes duplicates from a list while preserving order. Include two tests.'
      ),
    },
    {
      icon: GraduationCapIcon,
      tone: 'warning',
      text: t('Get advice'),
      example: t(
        'How would you compare two models for customer support? Suggest three test questions and a scoring rubric.'
      ),
    },
  ] as const

  return (
    <div className='@container flex min-h-[min(560px,calc(100svh-18rem))] items-center justify-center py-3'>
      <div className='grid w-full max-w-2xl gap-5 text-center @xl:gap-6'>
        <img
          src={chatScene}
          alt=''
          width={1774}
          height={887}
          className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 mx-auto aspect-2/1 w-[min(72%,34svh)] rounded-2xl object-cover motion-safe:duration-300 @xl:rounded-3xl dark:brightness-90 [@media(max-height:560px)]:hidden'
        />

        <div className='grid gap-2'>
          <h2 className='console-page-title text-2xl text-balance @xl:text-3xl'>
            {t('Start a playground chat')}
            <span aria-hidden='true' className='gateway-stop' />
          </h2>
          <p className='text-muted-foreground mx-auto max-w-lg text-sm leading-6 text-balance'>
            {t('Choose an example to edit, or write your own prompt.')}
          </p>
        </div>

        <div className='grid grid-cols-2 gap-2 @xl:gap-3'>
          {starterPrompts.map(({ icon: Icon, tone, text, example: prompt }) => {
            return (
              <Button
                type='button'
                title={prompt}
                aria-label={text}
                className='hover:border-brand-accent/50 hover:bg-brand-accent-wash/25 h-auto min-h-14 min-w-0 flex-wrap content-start justify-start gap-2 rounded-2xl px-3 py-3 text-start text-sm leading-snug whitespace-normal hover:shadow-sm motion-safe:hover:-translate-y-0.5 @xl:gap-2.5 @xl:px-4 @xl:py-3.5'
                key={text}
                onClick={() => onSelectPrompt(prompt)}
                variant='outline'
              >
                <IconBadge tone={tone} size='sm'>
                  <Icon />
                </IconBadge>
                <span className='min-w-0 flex-1 font-semibold wrap-anywhere'>
                  {text}
                </span>
                <ArrowDownLeft
                  aria-hidden='true'
                  className='text-muted-foreground group-hover/button:text-brand-accent-ink ms-auto hidden size-4 motion-safe:transition-transform motion-safe:group-hover/button:-translate-x-0.5 motion-safe:group-hover/button:translate-y-0.5 @md:block'
                />
                <span className='text-muted-foreground hidden w-full text-[13px] leading-5 font-normal wrap-anywhere @xl:line-clamp-2 [@media(max-height:740px)]:hidden'>
                  {prompt}
                </span>
              </Button>
            )
          })}
        </div>
      </div>
    </div>
  )
}
