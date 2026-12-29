import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { useSystemConfigStore } from '@/stores/system-config-store'

import { ChannelMaintenanceDialog } from '../dialogs/channel-maintenance-dialog'
import type { Channel } from '../../types'

const mockGetMaintenance = vi.fn()

vi.mock('../../api', () => ({
  getChannelPriceMaintenance: (...args: unknown[]) =>
    mockGetMaintenance(...args),
  probeChannelPrices: vi.fn(),
  updateChannelBalance: vi.fn(),
  updateChannelPriceMaintenance: vi.fn(),
}))

const sampleChannel: Channel = {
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
  balance: 1.14,
  balance_updated_time: 1798301767,
  models: 'deepseek-v4.1-flash,qwen4-max',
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
  settings: '{}',
}

describe('ChannelMaintenanceDialog layout and currency', () => {
  beforeEach(() => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        displayInCurrency: true,
        quotaDisplayType: 'CNY',
        quotaPerUnit: 500000,
        usdExchangeRate: 7,
        customCurrencySymbol: '¤',
        customCurrencyExchangeRate: 1,
      },
    })
    mockGetMaintenance.mockReset()
    mockGetMaintenance.mockResolvedValue({
      channel_id: 17,
      channel_name: 'xcmapi',
      channel_priority: 0,
      balance: 1.14,
      balance_updated_time: 1798301767,
      balance_alert_threshold: 1.428571,
      upstream_currency: 'CNY',
      price_auto_sync_enabled: true,
      price_markup_percent: 0,
      price_locked_models: [],
      price_last_sync_time: 1798301767,
      price_last_error: '',
      models: [
        {
          model_name: 'deepseek-v4.1-flash',
          locked: false,
          cost: {
            input_per_m: 0.16 / 7,
            output_per_m: 0.64 / 7,
            cache_read_per_m: 0.0032 / 7,
            source: 'sub2api_probe',
          },
          selling_expr: 'tier("standard", p * 0.022857 + cr * 0.000457 + c * 0.091429)',
          is_priority_winner: true,
          winner_channel_id: 17,
          winner_name: 'xcmapi',
        },
        {
          model_name: 'qwen4-max',
          locked: false,
          cost: {
            input_per_m: 0.8 / 7,
            output_per_m: 2.4 / 7,
            source: 'sub2api_probe',
          },
          selling_expr: 'tier("standard", p * 0.114286 + c * 0.342857)',
          is_priority_winner: true,
          winner_channel_id: 17,
          winner_name: 'xcmapi',
        },
      ],
    })
  })

  it('explains that price sync changes the model list while cost probes leave it unchanged', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={queryClient}>
        <ChannelMaintenanceDialog channel={sampleChannel} onClose={() => {}} />
      </QueryClientProvider>
    )

    const autoSync = await screen.findByRole('switch', {
      name: 'Auto-sync prices',
    })
    expect(autoSync).toHaveAccessibleDescription(
      /adds new models once priced.*removes models.*upstream.*cost probes.*unchanged/i
    )
  })

  it('uses wide Dialog layout and displays balances and prices in CNY', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={queryClient}>
        <ChannelMaintenanceDialog channel={sampleChannel} onClose={() => {}} />
      </QueryClientProvider>
    )

    await waitFor(() => {
      expect(screen.getByText('deepseek-v4.1-flash')).toBeInTheDocument()
    })

    const dialog = document.querySelector('[data-slot="dialog-content"]')
    expect(dialog).not.toBeNull()
    expect(dialog?.className).toContain('sm:max-w-5xl')
    expect(
      document.querySelector('[data-slot="alert-dialog-content"]')
    ).toBeNull()

    const tableWrapper = screen.getByRole('table').parentElement?.parentElement
    expect(tableWrapper?.className).toContain('overflow-x-auto')

    expect(screen.getByText('¥7.98')).toBeInTheDocument()
    expect(screen.getAllByText(/In ¥0\.16 \/ Out ¥0\.64/).length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Model')).toBeInTheDocument()
    expect(screen.getByText('Probed Cost')).toBeInTheDocument()
    expect(screen.getByText('Computed Selling Price')).toBeInTheDocument()
    expect(screen.getByText('Priority Status')).toBeInTheDocument()
    expect(screen.getByText('Manual Lock')).toBeInTheDocument()
    expect(screen.getByText('qwen4-max')).toBeInTheDocument()
  })

  it('scales Type-61 video expressions in CNY and hides Sub2API active probe', async () => {
    const pluginChannel: Channel = {
      ...sampleChannel,
      id: 23,
      type: 61,
      name: 'YuxiBox · 视频',
      base_url: 'https://yuxibox.xyz',
      models: 'minimax-h3-fast,gpt-image-2',
    }
    mockGetMaintenance.mockResolvedValue({
      channel_id: 23,
      channel_name: 'YuxiBox · 视频',
      channel_priority: 0,
      balance: 0,
      balance_updated_time: 0,
      upstream_currency: 'CNY',
      price_auto_sync_enabled: true,
      price_markup_percent: 45,
      price_locked_models: [],
      price_last_sync_time: 1798301767,
      price_last_error: '',
      models: [
        {
          model_name: 'minimax-h3-fast',
          locked: false,
          cost: {
            input_per_m: 0,
            output_per_m: 0,
            billing_expr:
              'u("billing_period") == "peak" && u("resolution") == "480p" ? tier("peak·480p", u("seconds") * 0.008571) : tier("off_peak·480p", u("seconds") * 0.007143)',
            source: 'api_pricing',
          },
          selling_expr:
            'u("billing_period") == "peak" && u("resolution") == "480p" ? tier("peak·480p", u("seconds") * 0.012429) : tier("off_peak·480p", u("seconds") * 0.010357)',
          is_priority_winner: true,
          winner_channel_id: 23,
          winner_name: 'YuxiBox · 视频',
        },
        {
          model_name: 'gpt-image-2',
          locked: false,
          cost: {
            input_per_m: 0,
            output_per_m: 0,
            billing_expr: 'tier("image", fixed(0.001429)) * image_count',
            source: 'api_pricing',
          },
          selling_expr: 'tier("image", fixed(0.002072)) * image_count',
          is_priority_winner: true,
          winner_channel_id: 23,
          winner_name: 'YuxiBox · 视频',
        },
      ],
    })

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={queryClient}>
        <ChannelMaintenanceDialog channel={pluginChannel} onClose={() => {}} />
      </QueryClientProvider>
    )

    await waitFor(() => {
      expect(screen.getByText('minimax-h3-fast')).toBeInTheDocument()
    })

    expect(screen.queryByText('Active Sub2API probe')).not.toBeInTheDocument()
    expect(screen.getByText(/peak·480p: ¥0\.06\/s/)).toBeInTheDocument()
    expect(screen.getByText(/peak·480p: ¥0\.087\/s/)).toBeInTheDocument()
    expect(screen.getByText('¥0.01 / image')).toBeInTheDocument()
    expect(screen.getByText('¥0.0145 / image')).toBeInTheDocument()
  })
})
