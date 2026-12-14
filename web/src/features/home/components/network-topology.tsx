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
import { UserRound } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'

import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { getLobeIcon } from '@/lib/lobe-icon'

function createTopology(width: number, height: number) {
  const columns = width < 640 ? 1 : Math.round(width / 300)
  const rows = Math.max(1, Math.round(height / 290))
  return Array.from({ length: columns * rows }, (_, id) => {
    const x = (((id % columns) + 0.18 + Math.random() * 0.64) * width) / columns
    const y =
      ((Math.floor(id / columns) + 0.18 + Math.random() * 0.64) * height) / rows
    const column = id % columns
    const row = Math.floor(id / columns)
    const atEdge = column === 0 || column === columns - 1
    const left = columns === 1 ? row % 2 === 0 : column === 0
    const inward = left ? 1 : -1
    const edge = 56 + Math.random() * 36
    const endpointX = left ? edge : width - edge
    const count = 2 + Math.floor(Math.random() * 3)
    const rotation = Math.random() * Math.PI * 2
    const branches = Array.from({ length: count }, (_, index) => {
      const angle =
        rotation + ((index + Math.random() * 0.55) * Math.PI * 2) / count
      const distance = 50 + Math.random() * 86
      return {
        x: Math.round(Math.cos(angle) * distance),
        y: Math.round(Math.sin(angle) * distance),
        radius: 1.5 + Math.random() * 1.5,
      }
    })
    // Keep the labeled destination near the margin and route through the hub.
    const hubX = atEdge ? endpointX + inward * (38 + Math.random() * 42) : x
    if (atEdge) {
      branches[0] = {
        x: endpointX - hubX,
        y: -52 - Math.random() * 24,
        radius: 3,
      }
      branches[1] = {
        x: inward * (24 + Math.random() * 38),
        y: 64 + Math.random() * 32,
        radius: 2,
      }
    }
    const [destination, source] = branches
    const rowY = ((row + 0.5 + (Math.random() - 0.5) * 0.22) * height) / rows
    // Reserve space for the fixed header, the label and the upward drift.
    const labeledY = Math.max(rowY, 140 - destination.y)
    return {
      id,
      x: hubX,
      y: atEdge ? labeledY : y,
      route: `${source.x},${source.y} 0,0 ${destination.x},${destination.y}`,
      source,
      destination,
      left,
      labelIndex: atEdge
        ? row * Math.min(columns, 2) + Number(column > 0)
        : null,
      labelWidth: Math.min(174, (columns === 1 ? width : width / 2) - 140),
      branches,
      motion: {
        '--drift-x': `${Math.random() * 76 - 38}px`,
        '--drift-y': `${-18 - Math.random() * 32}px`,
        '--travel': `${5 + Math.random() * 5}s`,
        '--fade': `${7 + Math.random() * 8}s`,
        '--phase': `${-Math.random() * 24}s`,
      } as CSSProperties,
    }
  })
}

export function NetworkTopology() {
  const { models, vendors } = usePricingData()
  const endpoints = useMemo(() => {
    const byVendor = new Map<number, string[]>()
    for (const model of models) {
      if (!model.vendor_id) continue
      const names = byVendor.get(model.vendor_id) ?? []
      names.push(model.model_name)
      byVendor.set(model.vendor_id, names)
    }
    return vendors.map((vendor) => ({
      vendor,
      names: byVendor.get(vendor.id) ?? [],
    }))
  }, [models, vendors])
  const canvas = useRef<HTMLDivElement>(null)
  const cursor = useRef<SVGGElement>(null)
  const [clusters, setClusters] = useState<ReturnType<typeof createTopology>>(
    []
  )

  useEffect(() => {
    const element = canvas.current
    const main = element?.parentElement
    const highlight = cursor.current
    if (!element || !main || !highlight) return

    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect
      setClusters(createTopology(width, height))
    })
    observer.observe(element)
    const reach = 190
    const links = highlight.querySelectorAll('line')
    let pointer: MouseEvent | null = null
    let frame = 0

    // Read the animated positions while hovering so the links follow drifting nodes.
    const follow = () => {
      if (!pointer) return
      const { clientX, clientY } = pointer
      const bounds = element.getBoundingClientRect()
      const nearby: { x: number; y: number; distance: number }[] = []
      for (const group of element.querySelectorAll('.home-topology__cluster')) {
        const box = group.getBoundingClientRect()
        if (
          box.bottom < clientY - reach ||
          box.top > clientY + reach ||
          box.right < clientX - reach ||
          box.left > clientX + reach
        ) {
          continue
        }
        for (const node of group.querySelectorAll(':scope > circle')) {
          const rect = node.getBoundingClientRect()
          const x = rect.left + rect.width / 2 - clientX
          const y = rect.top + rect.height / 2 - clientY
          const distance = Math.hypot(x, y)
          if (distance < reach) nearby.push({ x, y, distance })
        }
      }
      nearby.sort((a, b) => a.distance - b.distance)
      highlight.setAttribute(
        'transform',
        `translate(${clientX - bounds.left} ${clientY - bounds.top})`
      )
      links.forEach((link, index) => {
        const point = nearby[index]
        if (!point) {
          link.setAttribute('opacity', '0')
          return
        }
        link.setAttribute('x2', String(point.x))
        link.setAttribute('y2', String(point.y))
        link.setAttribute('opacity', String(1 - point.distance / reach))
      })
      frame = requestAnimationFrame(follow)
    }
    const move = (event: MouseEvent) => {
      const entering = !pointer
      pointer = event
      if (entering) {
        highlight.classList.replace('opacity-0', 'opacity-100')
        follow()
      }
    }
    const leave = () => {
      pointer = null
      cancelAnimationFrame(frame)
      highlight.classList.replace('opacity-100', 'opacity-0')
    }
    main.addEventListener('mousemove', move)
    main.addEventListener('mouseleave', leave)
    window.addEventListener('blur', leave)
    return () => {
      observer.disconnect()
      cancelAnimationFrame(frame)
      main.removeEventListener('mousemove', move)
      main.removeEventListener('mouseleave', leave)
      window.removeEventListener('blur', leave)
    }
  }, [])

  return (
    <div
      ref={canvas}
      aria-hidden='true'
      className='home-topology__canvas pointer-events-none absolute inset-0 -z-10 overflow-hidden'
    >
      <svg className='absolute inset-0 size-full'>
        <defs>
          <radialGradient id='home-cursor-glow'>
            <stop stopColor='var(--signal)' stopOpacity='.13' />
            <stop offset='1' stopColor='var(--signal)' stopOpacity='0' />
          </radialGradient>
          <marker
            id='home-link-tip'
            markerWidth='8'
            markerHeight='8'
            refX='4'
            refY='4'
          >
            <circle cx='4' cy='4' r='2.5' fill='var(--signal)' />
          </marker>
        </defs>
        {clusters.map((cluster) => {
          const { labelIndex, source, destination, labelWidth } = cluster
          const endpoint =
            labelIndex !== null && endpoints.length
              ? endpoints[labelIndex % endpoints.length]
              : undefined
          const model =
            endpoint?.names.length && labelIndex !== null
              ? endpoint.names[
                  Math.floor(labelIndex / endpoints.length) %
                    endpoint.names.length
                ]
              : undefined
          return (
            <g
              key={cluster.id}
              transform={`translate(${cluster.x} ${cluster.y})`}
              style={cluster.motion}
            >
              <g className='home-topology__cluster'>
                {cluster.branches.map((point) => (
                  <line
                    key={`${point.x}-${point.y}`}
                    x2={point.x}
                    y2={point.y}
                    stroke='var(--node)'
                    strokeOpacity='.36'
                  />
                ))}
                <polyline
                  className='home-topology__packet'
                  points={cluster.route}
                  pathLength='1'
                  fill='none'
                />
                {cluster.branches.map((point) => (
                  <circle
                    key={`node-${point.x}-${point.y}`}
                    cx={point.x}
                    cy={point.y}
                    r={point.radius}
                    fill='var(--node)'
                  />
                ))}
                <circle r='3' fill='var(--signal)' />
                {endpoint && (
                  <>
                    <UserRound
                      x={source.x - 7}
                      y={source.y + 5}
                      size={14}
                      color='var(--node)'
                    />
                    <foreignObject
                      x={destination.x + (cluster.left ? 8 : -labelWidth - 8)}
                      y={destination.y - 30}
                      width={labelWidth}
                      height={34}
                    >
                      <div
                        className='home-topology__provider'
                        dir={cluster.left ? 'ltr' : 'rtl'}
                      >
                        <div className='flex items-center gap-1'>
                          {endpoint.vendor.icon &&
                            getLobeIcon(endpoint.vendor.icon, 13)}
                          <span dir='auto' className='truncate'>
                            {endpoint.vendor.name}
                          </span>
                        </div>
                        {model && (
                          <div
                            dir='ltr'
                            className='truncate font-mono text-[10px]'
                            style={{
                              textAlign: cluster.left ? 'left' : 'right',
                            }}
                          >
                            {model}
                          </div>
                        )}
                      </div>
                    </foreignObject>
                  </>
                )}
              </g>
            </g>
          )
        })}
        <g
          ref={cursor}
          className='home-topology__cursor opacity-0 transition-opacity duration-500 motion-reduce:transition-none'
        >
          <circle r='110' fill='url(#home-cursor-glow)' />
          {[0, 1, 2].map((index) => (
            <line
              key={index}
              stroke='var(--signal)'
              strokeWidth='1.4'
              markerEnd='url(#home-link-tip)'
            />
          ))}
        </g>
      </svg>
    </div>
  )
}
