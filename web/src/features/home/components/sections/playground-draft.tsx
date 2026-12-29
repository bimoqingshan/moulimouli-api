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
import { useNavigate } from '@tanstack/react-router'
import { ArrowUp, CodeXml, Languages, ListChecks } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  PromptInput,
  PromptInputFooter,
  PromptInputSubmit,
  PromptInputTextarea,
  type PromptInputMessage,
} from '@/components/ai-elements/prompt-input'
import { Suggestion } from '@/components/ai-elements/suggestion'
import { MouliDynamicLogo } from '@/components/brand'
import { ModelSelector } from '@/components/model-group-selector'
import { setPendingHomePrompt } from '@/features/playground/lib/storage/prompt-handoff'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { getModelCategory } from '@/features/pricing/lib/model-category'
import { useStatus } from '@/hooks/use-status'
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

export function PlaygroundDraft() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { status } = useStatus()
  const authenticated = useAuthStore((s) => !!s.auth.user)
  const access = getModuleAccessFromStatus(status, 'pricing')
  const canBrowse =
    !!status && access.enabled && (!access.requireAuth || authenticated)
  const pricing = usePricingData(canBrowse)
  const enabled = isSidebarModuleEnabled('chat', 'playground', status)
  const promptRef = useRef<HTMLTextAreaElement>(null)
  const modelOptions = useMemo(
    () =>
      canBrowse
        ? pricing.models.map((item) => ({
            label: item.model_name,
            value: item.model_name,
            vendorName: item.vendor_name,
            modality: getModelCategory(item),
          }))
        : [],
    [canBrowse, pricing.models]
  )
  const [selectedModel, setSelectedModel] = useState('')
  const activeModel =
    selectedModel && modelOptions.some((m) => m.value === selectedModel)
      ? selectedModel
      : (modelOptions.find((m) => m.modality === 'Text')?.value ??
        modelOptions[0]?.value ??
        '')
  const examples = [
    {
      icon: CodeXml,
      label: t('Write code'),
      prompt: t(
        'Write a Python function that removes duplicates from a list while preserving order. Include a test.'
      ),
    },
    {
      icon: Languages,
      label: t('Translate'),
      prompt: t(
        'Translate this into French for a work email: Can we move our meeting to Friday?'
      ),
    },
    {
      icon: ListChecks,
      label: t('Make a plan'),
      prompt: t(
        'Plan a week of learning SQL in 30 minutes a day, with one exercise per day.'
      ),
    },
  ]
  const [text, setText] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  async function handleSubmit(message: PromptInputMessage) {
    const prompt = message.text?.trim()
    if (!enabled || submitting || !prompt) return

    setSubmitting(true)
    setError('')
    try {
      setPendingHomePrompt(prompt)
      await navigate({
        to: '/playground',
        search: activeModel ? { model: activeModel } : undefined,
      })
    } catch {
      setPendingHomePrompt('')
      setError(t('Unable to open chat'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className='flex w-full flex-col items-center px-4 pt-5 pb-6 sm:px-7'>
      <div className='relative z-20 -mb-2.5'>
        <div
          aria-hidden='true'
          className='pointer-events-none absolute inset-x-1 bottom-0 h-5 rounded-full bg-[var(--brand-accent)]/20 blur-lg'
        />
        <MouliDynamicLogo variant='peeking' ariaLabel={t('MouliMouli')} />
      </div>
      <PromptInput
        className='relative w-full'
        groupClassName='home-prompt rounded-[18px] transition-colors has-disabled:opacity-100 motion-reduce:transition-none'
        maxFiles={0}
        onError={() => setError(t('Enter text only.'))}
        onSubmit={handleSubmit}
      >
        <PromptInputTextarea
          ref={promptRef}
          aria-label={t('Ask anything')}
          aria-describedby='home-agent-status'
          className='min-h-20 px-4 pt-3 pb-1.5 text-sm break-words sm:px-5 sm:text-[15px]'
          disabled={!enabled}
          placeholder={t('Ask anything')}
          value={text}
          onChange={(event) => {
            setText(event.currentTarget.value)
            setError('')
          }}
        />
        <PromptInputFooter className='px-3 pt-0 pb-2.5 sm:px-3.5'>
          <div className='flex min-w-0 items-center gap-2'>
            {enabled && modelOptions.length > 0 && (
              <ModelSelector
                selectedModel={activeModel}
                models={modelOptions}
                onModelChange={setSelectedModel}
                className='h-9 max-w-[min(13rem,44vw)] px-2.5 text-xs'
              />
            )}
            <span
              id='home-agent-status'
              className={cn(
                enabled ? 'sr-only' : 'text-muted-foreground font-mono text-xs'
              )}
            >
              {enabled
                ? t('Continue in Playground')
                : t('Playground is disabled')}
            </span>
          </div>
          <PromptInputSubmit
            aria-label={t('Continue in Playground')}
            className='bg-primary text-primary-foreground hover:bg-primary/90 size-9 rounded-full'
            disabled={!enabled || submitting || !text.trim()}
          >
            <ArrowUp className='size-4' aria-hidden='true' />
          </PromptInputSubmit>
        </PromptInputFooter>
      </PromptInput>
      {enabled && !text && (
        <div className='relative z-10 mt-4 flex flex-wrap justify-center gap-2'>
          {examples.map((example) => (
            <Suggestion
              key={example.label}
              suggestion={example.prompt}
              variant='ghost'
              className='bg-card/75 text-muted-foreground border-border/80 hover:text-foreground rounded-full border px-3.5 text-xs hover:border-[var(--brand-accent)]/50 has-data-[icon=inline-start]:pl-3.5'
              onClick={(prompt) => {
                setText(prompt)
                setError('')
                promptRef.current?.focus()
              }}
            >
              <example.icon aria-hidden='true' data-icon='inline-start' />
              {example.label}
            </Suggestion>
          ))}
        </div>
      )}
      {error && (
        <p role='alert' className='text-destructive mt-3 text-left text-sm'>
          {error}
        </p>
      )}
      {enabled && (
        <p className='text-muted-foreground mt-5 text-center text-xs leading-relaxed'>
          {t('Your draft opens in Playground. You decide when to send it.')}
        </p>
      )}
    </div>
  )
}
