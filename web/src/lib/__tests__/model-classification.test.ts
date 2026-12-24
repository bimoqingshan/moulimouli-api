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
import { describe, expect, it } from 'vitest'

import {
  classifyModel,
  groupModelsByProvider,
  inferModelModality,
} from '../model-classification'

describe('model classification helpers', () => {
  it('infers modalities from model names consistently', () => {
    expect(inferModelModality('claude-sonnet-4-5')).toBe('Text')
    expect(inferModelModality('gpt-image-1')).toBe('Image')
    expect(inferModelModality('seedance-2.0-fast')).toBe('Video')
    expect(inferModelModality('whisper-1')).toBe('Audio')
    expect(inferModelModality('suno-v4-music')).toBe('Music')
    expect(inferModelModality('text-embedding-3-large')).toBe('Embeddings')
  })

  it('prefers explicit vendor names and falls back to resolved providers', () => {
    expect(classifyModel('gpt-4o-mini')).toMatchObject({
      modality: 'Text',
      providerName: 'OpenAI',
      providerIcon: 'OpenAI.Color',
    })
    expect(classifyModel('custom-model', 'My Vendor')).toMatchObject({
      modality: 'Text',
      providerName: 'My Vendor',
    })
    expect(classifyModel('totally-unknown-x')).toMatchObject({
      modality: 'Text',
      providerName: 'Other',
    })
  })

  it('groups models by provider with Other sorted last', () => {
    const grouped = groupModelsByProvider(
      [
        { name: 'totally-unknown-x' },
        { name: 'gpt-4o' },
        { name: 'claude-opus-4' },
        { name: 'gpt-4o-mini' },
      ],
      (item) => ({ name: item.name })
    )

    expect(grouped.map((g) => [g.providerName, g.items.length])).toEqual([
      ['Anthropic', 1],
      ['OpenAI', 2],
      ['Other', 1],
    ])
  })
})
