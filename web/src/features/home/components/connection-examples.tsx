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

import { CopyButton } from '@/components/copy-button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useStatus } from '@/hooks/use-status'
import { getGatewayAddress } from '@/lib/gateway-address'
import { isSidebarModuleEnabled } from '@/lib/nav-modules'

import { PlaygroundDraft } from './sections/playground-draft'

export function ConnectionExamples() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const playground = isSidebarModuleEnabled('chat', 'playground', status)
  const address = `${getGatewayAddress(status)}/v1`
  const examples = [
    {
      label: 'cURL',
      code: `curl --fail-with-body '${address.replaceAll("'", '%27')}/models' \\
  -H "Authorization: Bearer $API_KEY"`,
    },
    {
      label: 'Python',
      code: `import os
from openai import OpenAI

client = OpenAI(
    base_url=${JSON.stringify(address)},
    api_key=os.environ["API_KEY"],
)
for model in client.models.list():
    print(model.id)`,
    },
    {
      label: 'Node.js',
      code: `import OpenAI from "openai"

const client = new OpenAI({
  baseURL: ${JSON.stringify(address)},
  apiKey: process.env.API_KEY,
})

for await (const model of client.models.list()) {
  console.log(model.id)
}`,
    },
  ]

  return (
    <Tabs
      defaultValue={playground ? 'playground' : 'cURL'}
      className='bg-card min-w-0 gap-0 overflow-hidden rounded-2xl border shadow-sm'
      key={String(playground)}
    >
      <TabsList
        variant='line'
        aria-label={t('Quick Integration')}
        className='w-full flex-wrap justify-start gap-0 border-b px-2 py-0 group-data-horizontal/tabs:h-auto sm:px-4'
      >
        {playground && (
          <TabsTrigger
            value='playground'
            className='after:bg-brand-accent min-h-12 flex-none px-2 text-xs group-data-horizontal/tabs:after:bottom-0 sm:px-4 sm:text-sm'
          >
            {t('Playground')}
          </TabsTrigger>
        )}
        {examples.map(({ label }) => (
          <TabsTrigger
            key={label}
            value={label}
            className='after:bg-brand-accent min-h-12 flex-none px-2 font-mono text-xs group-data-horizontal/tabs:after:bottom-0 sm:px-4 sm:text-sm'
          >
            {label}
          </TabsTrigger>
        ))}
      </TabsList>
      {playground && (
        <TabsContent
          value='playground'
          keepMounted
          className='flex items-center'
        >
          <PlaygroundDraft />
        </TabsContent>
      )}
      {examples.map(({ label, code }) => (
        <TabsContent
          key={label}
          value={label}
          className='flex min-h-80 min-w-0 flex-col'
        >
          <div className='text-muted-foreground flex items-center justify-between gap-4 px-5 pt-4 text-xs'>
            <span>{t('List models available to your key')}</span>
            <CopyButton value={code} aria-label={t('Copy')} size='sm'>
              <span>{t('Copy')}</span>
            </CopyButton>
          </div>
          <pre className='flex-1 overflow-x-auto px-5 py-3 font-mono text-[13px] leading-6 [overflow-wrap:anywhere] whitespace-pre-wrap'>
            <code>{code}</code>
          </pre>
          <p className='text-muted-foreground border-t px-5 py-4 text-xs leading-relaxed'>
            {t('Set {{variable}} to your gateway API key.', {
              variable: 'API_KEY',
            })}
          </p>
        </TabsContent>
      ))}
    </Tabs>
  )
}
