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

import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'

export function GatewayFAQ() {
  const { t } = useTranslation()
  const questions = [
    {
      question: t('Do I need a key from each provider?'),
      answer: t(
        'One gateway key covers the models available to your account. Use GET /v1/models to check which model IDs your key can access.'
      ),
    },
    {
      question: t('Can I keep my existing SDK?'),
      answer: t(
        'For OpenAI SDKs, use the base URL ending in /v1. For Anthropic Messages or Google Gemini, use the gateway root and the corresponding protocol in the API reference.'
      ),
    },
    {
      question: t('How do I check the cost before I start?'),
      answer: t(
        'Open the model details and check the rate for your group. Text models may have separate input and output rates. For media, check the billing unit and the settings for your task.'
      ),
    },
    {
      question: t('How do I retrieve generated media?'),
      answer: t(
        'Save the task ID when you submit a request. Poll the task until it completes, then download the result. Check the task status before retrying to avoid duplicate charges.'
      ),
    },
  ]
  return (
    <section className='mx-auto grid w-full max-w-[1280px] items-start gap-7 px-5 py-16 sm:px-8 lg:grid-cols-[.6fr_1fr] lg:py-20'>
      <h2 className='display-heading text-3xl sm:text-[2.5rem]'>
        {t('FAQ')}
        <span className='gateway-stop' aria-hidden='true' />
      </h2>
      <Accordion className='border-y motion-reduce:[&_[data-slot=accordion-content]]:animate-none'>
        {questions.map(({ question, answer }) => (
          <AccordionItem key={question} value={question}>
            <AccordionTrigger className='hover:text-brand-accent-ink aria-expanded:text-brand-accent-ink items-center gap-4 py-5 text-base hover:no-underline motion-safe:transition-colors sm:text-lg'>
              {question}
            </AccordionTrigger>
            <AccordionContent className='text-muted-foreground max-w-2xl pr-5 pb-6 text-[15px] leading-7'>
              {answer}
            </AccordionContent>
          </AccordionItem>
        ))}
      </Accordion>
    </section>
  )
}
