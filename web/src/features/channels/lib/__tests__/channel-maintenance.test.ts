import { describe, expect, it } from 'vitest'

import {
  transformChannelToFormDefaults,
  transformFormDataToUpdatePayload,
} from '../channel-form'
import type { Channel } from '../../types'

describe('channel maintenance form settings round-trip', () => {
  it('preserves server-managed probe snapshots and locked models when saving channel form', () => {
    const channel: Channel = {
      id: 17,
      type: 1,
      key: 'sk-test',
      status: 1,
      name: 'xcmapi',
      created_time: 0,
      test_time: 0,
      response_time: 0,
      base_url: 'https://xcmapi.org',
      other: '',
      balance: 7.99,
      balance_updated_time: 1700000000,
      models: 'deepseek-v4.1-flash',
      group: 'default',
      used_quota: 0,
      other_info: '',
      remark: '',
      max_input_tokens: 0,
      channel_info: {
        is_multi_key: false,
        multi_key_size: 0,
        multi_key_polling_index: 0,
        multi_key_mode: 'random',
      },
      settings: JSON.stringify({
        price_auto_sync_enabled: true,
        price_markup_percent: 15,
        price_locked_models: ['deepseek-v4.1-flash'],
        price_last_sync_time: 1700000100,
        price_last_error: '',
        probed_cost_prices: {
          'deepseek-v4.1-flash': {
            input_per_m: 0.16,
            output_per_m: 0.64,
            cache_read_per_m: 0.0032,
          },
        },
        balance_alert_threshold: 2,
        balance_last_alert_time: 1700000200,
      }),
    }

    const defaults = transformChannelToFormDefaults(channel)
    expect(defaults.price_auto_sync_enabled).toBe(true)
    expect(defaults.price_markup_percent).toBe(15)
    expect(defaults.balance_alert_threshold).toBe(2)

    const updated = transformFormDataToUpdatePayload(
      {
        ...defaults,
        price_markup_percent: 25,
        balance_alert_threshold: 5,
      },
      channel.id
    )
    const saved = JSON.parse(String(updated.settings ?? '{}')) as Record<
      string,
      unknown
    >

    expect(saved.price_auto_sync_enabled).toBe(true)
    expect(saved.price_markup_percent).toBe(25)
    expect(saved.balance_alert_threshold).toBe(5)
    expect(saved.price_locked_models).toEqual(['deepseek-v4.1-flash'])
    expect(saved.price_last_sync_time).toBe(1700000100)
    expect(saved.balance_last_alert_time).toBe(1700000200)
    expect(saved.probed_cost_prices).toEqual({
      'deepseek-v4.1-flash': {
        input_per_m: 0.16,
        output_per_m: 0.64,
        cache_read_per_m: 0.0032,
      },
    })
  })
})
