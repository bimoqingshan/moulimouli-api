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
  type Ref,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
} from 'react'
import { useTranslation } from 'react-i18next'

import {
  PromptInput,
  PromptInputFooter,
  PromptInputTextarea,
  type PromptInputMessage,
} from '@/components/ai-elements/prompt-input'

import { getSubmittableInputText } from '../../lib'
import {
  getPendingHomePrompt,
  setPendingHomePrompt,
} from '../../lib/storage/prompt-handoff'
import type {
  ModelOption,
  GroupOption,
  ParameterEnabled,
  PlaygroundConfig,
} from '../../types'
import { PlaygroundInputControls } from './playground-input-controls'
import { PlaygroundInputTools } from './playground-input-tools'

export type PlaygroundInputHandle = {
  insertExample: (example: string) => void
}

interface PlaygroundInputProps {
  ref?: Ref<PlaygroundInputHandle>
  config: PlaygroundConfig
  onSubmit: (text: string) => void
  onStop?: () => void
  disabled?: boolean
  isGenerating?: boolean
  models: ModelOption[]
  modelValue: string
  onModelChange: (value: string) => void
  isModelLoading?: boolean
  groups: GroupOption[]
  groupValue: string
  onGroupChange: (value: string) => void
  routingStrategy?: string
  defaultRoutingStrategy?: string
  onRoutingStrategyChange?: (strategy: string) => void
  hasMessages?: boolean
  onConfigChange: <K extends keyof PlaygroundConfig>(
    key: K,
    value: PlaygroundConfig[K]
  ) => void
  onClearMessages?: () => void
  onParameterEnabledChange: (
    key: keyof ParameterEnabled,
    value: boolean
  ) => void
  parameterEnabled: ParameterEnabled
}

export function PlaygroundInput({
  ref,
  config,
  onSubmit,
  onStop,
  disabled,
  isGenerating,
  models,
  modelValue,
  onModelChange,
  isModelLoading = false,
  groups,
  groupValue,
  onGroupChange,
  routingStrategy,
  defaultRoutingStrategy,
  onRoutingStrategyChange,
  hasMessages = false,
  onConfigChange,
  onClearMessages,
  onParameterEnabledChange,
  parameterEnabled,
}: PlaygroundInputProps) {
  const { t } = useTranslation()
  const [text, setText] = useState(getPendingHomePrompt)
  const textarea = useRef<HTMLTextAreaElement>(null)
  const lastExample = useRef('')

  useImperativeHandle(
    ref,
    () => ({
      insertExample(example) {
        // Replace only the untouched suggestion, never a draft typed or handed off by the user.
        const previous = lastExample.current
        const draft =
          previous && text.endsWith(previous)
            ? text.slice(0, -previous.length)
            : text
        const separator = draft && !draft.endsWith('\n') ? '\n\n' : ''
        lastExample.current = example
        setText(draft + separator + example)
        textarea.current?.focus()
      },
    }),
    [text]
  )

  useEffect(() => {
    setPendingHomePrompt('')
  }, [])

  const handleSubmit = (message: PromptInputMessage) => {
    const submittableText = getSubmittableInputText(message, disabled)

    if (!submittableText) return
    lastExample.current = ''
    onSubmit(submittableText)
    setText('')
  }

  return (
    <div className='grid shrink-0 gap-4 px-2 md:pb-5'>
      <PromptInput
        className='relative'
        groupClassName='bg-card border-border/80 overflow-hidden rounded-2xl border shadow-[0_6px_28px_-14px_rgba(0,0,0,0.22)] transition-[box-shadow,border-color] duration-200 focus-within:border-[var(--brand-accent)]/55 focus-within:ring-2 focus-within:ring-[var(--brand-accent)]/18'
        onSubmit={handleSubmit}
      >
        <PromptInputTextarea
          ref={textarea}
          aria-label={t('Ask anything')}
          autoComplete='off'
          autoCorrect='off'
          autoCapitalize='off'
          spellCheck={false}
          className='min-h-20 px-4 pt-4 pb-3 text-base leading-7 break-normal wrap-anywhere md:min-h-24 md:px-5'
          disabled={disabled}
          onChange={(event) => {
            lastExample.current = ''
            setText(event.target.value)
          }}
          placeholder={t('Ask anything')}
          value={text}
        />

        <PromptInputFooter className='border-border/60 bg-muted/20 dark:bg-muted/10 border-t px-3 py-2.5 backdrop-blur'>
          <PlaygroundInputControls
            disabled={disabled}
            groups={groups}
            groupValue={groupValue}
            isGenerating={isGenerating}
            isModelLoading={isModelLoading}
            models={models}
            modelValue={modelValue}
            onGroupChange={onGroupChange}
            onModelChange={onModelChange}
            routingStrategy={routingStrategy}
            defaultRoutingStrategy={defaultRoutingStrategy}
            onRoutingStrategyChange={onRoutingStrategyChange}
            onStop={onStop}
            text={text}
            tools={
              <PlaygroundInputTools
                config={config}
                disabled={disabled}
                hasMessages={hasMessages}
                onConfigChange={onConfigChange}
                onClearMessages={onClearMessages}
                onParameterEnabledChange={onParameterEnabledChange}
                parameterEnabled={parameterEnabled}
              />
            }
          />
        </PromptInputFooter>
      </PromptInput>
    </div>
  )
}
