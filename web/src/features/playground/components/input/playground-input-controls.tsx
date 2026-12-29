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
import { SendIcon, SquareIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { PromptInputButton } from '@/components/ai-elements/prompt-input'
import { ModelGroupSelector } from '@/components/model-group-selector'
import { useStatus } from '@/hooks/use-status'

import { getInputControlState } from '../../lib'
import type { ModelOption, PlaygroundRoutingStrategy } from '../../types'

type PlaygroundInputControlsProps = {
  disabled?: boolean
  isGenerating?: boolean
  isModelLoading?: boolean
  models: ModelOption[]
  modelValue: string
  onModelChange: (value: string) => void
  routingStrategy?: PlaygroundRoutingStrategy
  onRoutingStrategyChange: (strategy: PlaygroundRoutingStrategy) => void
  onStop?: () => void
  text: string
  tools: ReactNode
}

export function PlaygroundInputControls({
  disabled,
  isGenerating,
  isModelLoading = false,
  models,
  modelValue,
  onModelChange,
  routingStrategy,
  onRoutingStrategyChange,
  onStop,
  text,
  tools,
}: PlaygroundInputControlsProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { canSubmit, isSelectorDisabled, shouldShowStop } =
    getInputControlState({
      disabled,
      hasStopHandler: Boolean(onStop),
      isGenerating,
      isModelLoading,
      models,
      text,
    })

  const renderSelector = () => (
    <ModelGroupSelector
      selectedModel={modelValue}
      models={models}
      onModelChange={onModelChange}
      routingStrategy={routingStrategy}
      defaultRoutingStrategy={
        status?.default_routing_strategy ||
        status?.data?.default_routing_strategy
      }
      onRoutingStrategyChange={onRoutingStrategyChange}
      disabled={isSelectorDisabled}
    />
  )

  const renderSubmitButton = () =>
    shouldShowStop ? (
      <PromptInputButton
        type='button'
        className='border-destructive/25 bg-destructive/10 text-destructive hover:bg-destructive/15 h-10 font-medium md:h-9'
        onClick={onStop}
        variant='secondary'
      >
        <SquareIcon aria-hidden='true' className='fill-current' size={16} />
        <span className='hidden sm:inline'>{t('Stop')}</span>
        <span className='sr-only sm:hidden'>{t('Stop')}</span>
      </PromptInputButton>
    ) : (
      <PromptInputButton
        className='bg-primary text-primary-foreground hover:bg-primary/90 disabled:bg-muted disabled:text-muted-foreground h-10 rounded-xl px-3.5 font-medium shadow-sm md:h-9'
        disabled={!canSubmit}
        type='submit'
        variant='default'
      >
        <SendIcon
          aria-hidden='true'
          className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5 motion-safe:group-hover/button:-translate-y-0.5'
          size={16}
        />
        <span className='hidden sm:inline'>{t('Send')}</span>
        <span className='sr-only sm:hidden'>{t('Send')}</span>
      </PromptInputButton>
    )

  return (
    <div className='flex w-full flex-col gap-2.5 md:flex-row md:items-center md:justify-between'>
      <div className='flex min-w-0 items-center justify-end md:hidden'>
        {renderSelector()}
      </div>

      <div className='flex items-center justify-between gap-2 md:justify-start'>
        {tools}
        <div className='flex items-center gap-1.5 md:hidden'>
          {renderSubmitButton()}
        </div>
      </div>

      <div className='hidden min-w-0 items-center gap-2 md:flex @max-[64rem]/content:pr-14'>
        {renderSelector()}
        {renderSubmitButton()}
      </div>
    </div>
  )
}
