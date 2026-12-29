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
import { Link } from '@tanstack/react-router'
import { useContext } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { PricingLinksEnabled } from '../lib/pricing-links'

type EntityLinkBaseProps = {
  className?: string
  children?: React.ReactNode
}

type ModelLinkProps = EntityLinkBaseProps & { modelName: string }

export function ModelLink(props: ModelLinkProps) {
  const enabled = useContext(PricingLinksEnabled)
  const label = props.children ?? props.modelName
  const className = cn('wrap-anywhere', props.className)
  if (!enabled) return <span className={className}>{label}</span>
  return (
    <Link
      to='/pricing'
      search={{ model: props.modelName }}
      className={cn(
        'hover:text-brand-accent-ink focus-visible:ring-ring/50 rounded-sm underline-offset-4 transition-colors hover:underline focus-visible:ring-2',
        className
      )}
    >
      {label}
    </Link>
  )
}

type VendorLinkProps = EntityLinkBaseProps & { vendor: string }

export function VendorLink(props: VendorLinkProps) {
  const enabled = useContext(PricingLinksEnabled)
  const { t } = useTranslation()
  const unknown = !props.vendor || props.vendor === 'Unknown'
  const label = unknown ? t('Unknown') : (props.children ?? props.vendor)
  const className = cn('wrap-anywhere', props.className)
  if (!enabled || unknown) return <span className={className}>{label}</span>
  return (
    <Link
      to='/pricing'
      search={{ vendor: props.vendor }}
      className={cn(
        'hover:text-brand-accent-ink focus-visible:ring-ring/50 rounded-sm underline-offset-4 transition-colors hover:underline focus-visible:ring-2',
        className
      )}
    >
      {label}
    </Link>
  )
}
