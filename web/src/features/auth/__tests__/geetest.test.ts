import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import {
  login,
  register,
  sendEmailVerification,
  sendPasswordResetEmail,
} from '../api'
import { requestGeetest } from '../geetest'

const proof = {
  lot_number: 'lot',
  captcha_output: 'output',
  pass_token: 'test',
  gen_time: '1700000000',
}
afterEach(() => {
  delete window.initGeetest4
  vi.restoreAllMocks()
})

it('sends GeeTest verification in a header on each account request', async () => {
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValue({ data: { success: true } })
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true } })
  const params = { username: 'example', password: 'fixture', geetest: proof }
  await login(params)
  await register(params)
  await sendEmailVerification('member@example.com', params)
  await sendPasswordResetEmail('member@example.com', params)
  const headers = { 'X-Geetest-Proof': JSON.stringify(proof) }
  for (const url of ['/api/user/login', '/api/user/register']) {
    expect(post).toHaveBeenCalledWith(
      url,
      { username: 'example', password: 'fixture' },
      expect.objectContaining({ headers, skipAuthRefresh: true })
    )
  }
  for (const url of ['/api/verification', '/api/reset_password']) {
    expect(get).toHaveBeenCalledWith(
      url,
      expect.objectContaining({
        headers,
        params: { email: 'member@example.com' },
      })
    )
  }
})

it.each(['success', 'close', 'error'])(
  'handles GeeTest %s and releases the widget',
  async (event) => {
    const destroy = vi.fn()
    window.initGeetest4 = (_config, init) => {
      const handlers: Record<string, () => void> = {}
      init({
        onReady: (fn) => fn(),
        onSuccess: (fn) => {
          handlers.success = fn
        },
        onClose: (fn) => {
          handlers.close = fn
        },
        onError: (fn) => {
          handlers.error = fn
        },
        onFail: (fn) => {
          handlers.fail = fn
        },
        showCaptcha: () => handlers[event](),
        getValidate: () => proof,
        destroy,
      })
    }
    const result = requestGeetest('app', 'zh', new AbortController().signal)
    if (event === 'error') {
      await expect(result).rejects.toThrow()
    } else {
      await expect(result).resolves.toEqual(event === 'success' ? proof : null)
    }
    expect(destroy).toHaveBeenCalledOnce()
  }
)
