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
import { describe, expect, it, vi } from 'vitest'

import { getGatewayAddress } from '../gateway-address'

describe('public gateway address', () => {
  it('uses the configured gateway in browsers without URL.canParse', () => {
    class BrowserURL extends URL {}
    Object.defineProperty(BrowserURL, 'canParse', { value: undefined })
    vi.stubGlobal('URL', BrowserURL)
    try {
      expect(URL.canParse).toBeUndefined()
      expect(
        getGatewayAddress({ server_address: 'https://gateway.example.net/v1' })
      ).toBe('https://gateway.example.net')
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('preserves a proxy prefix and appends the API version only once', () => {
    const root = getGatewayAddress({
      server_address: ' https://gateway.example.net/api/v1/// ',
      data: { server_address: 'https://legacy.example.net' },
    })
    expect(root).toBe('https://gateway.example.net/api')
  })

  it('uses a legacy address if the direct address is empty', () => {
    expect(
      getGatewayAddress({
        server_address: ' ',
        data: { serverAddress: 'http://localhost:4000/' },
      })
    ).toBe('http://localhost:4000')
  })

  it.each(['', 'broken', 'file:///not-an-address', 'https://user@example.org'])(
    'uses the current origin when a gateway address cannot be used (%s)',
    (server_address) => {
      expect(getGatewayAddress({ server_address })).toBe(window.location.origin)
    }
  )
})
