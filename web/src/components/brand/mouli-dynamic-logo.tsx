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
import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
} from 'react'

import { cn } from '@/lib/utils'

import { MOULI_MASCOT_HEAD_PATH } from './mouli-mascot-logo'

type LogoPhase =
  | 'wordmark'
  | 'play'
  | 'idle'
  | 'lookUp'
  | 'working'
  | 'waiting'
  | 'done'

const CYCLE_DURATION_MS = 14800

function smoothstep(edge0: number, edge1: number, x: number): number {
  const t = Math.max(0, Math.min(1, (x - edge0) / (edge1 - edge0)))
  return t * t * (3 - 2 * t)
}

function phaseAt(cycleMs: number): { phase: LogoPhase; progress: number } {
  if (cycleMs < 2800) {
    return { phase: 'wordmark', progress: cycleMs / 2800 }
  }
  if (cycleMs < 5300) {
    return { phase: 'play', progress: (cycleMs - 2800) / 2500 }
  }
  if (cycleMs < 7500) {
    return { phase: 'idle', progress: (cycleMs - 5300) / 2200 }
  }
  if (cycleMs < 9100) {
    return { phase: 'lookUp', progress: (cycleMs - 7500) / 1600 }
  }
  if (cycleMs < 11700) {
    return { phase: 'working', progress: (cycleMs - 9100) / 2600 }
  }
  if (cycleMs < 13000) {
    return { phase: 'waiting', progress: (cycleMs - 11700) / 1300 }
  }
  return { phase: 'done', progress: (cycleMs - 13000) / 1800 }
}

function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState<boolean>(() => {
    if (
      typeof window === 'undefined' ||
      typeof window.matchMedia !== 'function'
    ) {
      return false
    }
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches
  })

  useEffect(() => {
    if (
      typeof window === 'undefined' ||
      typeof window.matchMedia !== 'function'
    ) {
      return
    }
    const query = window.matchMedia('(prefers-reduced-motion: reduce)')
    const onChange = (event: MediaQueryListEvent) => setReduced(event.matches)
    setReduced(query.matches)
    query.addEventListener?.('change', onChange)
    return () => query.removeEventListener?.('change', onChange)
  }, [])

  return reduced
}

export type MouliDynamicLogoProps = {
  brandName?: string
  variant?: 'lockup' | 'peeking'
  className?: string
  ariaLabel?: string
}

export function MouliDynamicLogo(props: MouliDynamicLogoProps) {
  const variant = props.variant ?? 'lockup'
  const brandName = props.brandName ?? 'MouliMouli'
  const uid = useId().replaceAll(':', '')
  const reducedMotion = usePrefersReducedMotion()
  const [pageHidden, setPageHidden] = useState(false)

  const triggerRef = useRef<HTMLButtonElement>(null)
  const motionRef = useRef<HTMLSpanElement>(null)
  const headGroupRef = useRef<SVGGElement>(null)
  const pillEyesGroupRef = useRef<SVGGElement>(null)
  const leftEyeRef = useRef<SVGRectElement>(null)
  const rightEyeRef = useRef<SVGRectElement>(null)
  const playGroupRef = useRef<SVGGElement>(null)
  const smileGroupRef = useRef<SVGGElement>(null)
  const backOrbit1Ref = useRef<SVGPathElement>(null)
  const frontOrbit1Ref = useRef<SVGPathElement>(null)
  const backOrbit2Ref = useRef<SVGPathElement>(null)
  const frontOrbit2Ref = useRef<SVGPathElement>(null)

  const stateRef = useRef({
    cycleOffsetMs: 0,
    startedAt: 0,
    pointerX: 0,
    pointerY: 0,
    smoothEyeX: 0,
    smoothEyeY: 0,
    hoverX: 0,
    hoverY: 0,
    smoothHoverX: 0,
    smoothHoverY: 0,
    clickPulse: 0,
  })

  const isAnimated = !reducedMotion && !pageHidden

  useEffect(() => {
    const updateVisibility = () => setPageHidden(document.hidden)
    updateVisibility()
    document.addEventListener('visibilitychange', updateVisibility)
    return () =>
      document.removeEventListener('visibilitychange', updateVisibility)
  }, [])

  useEffect(() => {
    if (!isAnimated) return
    const handlePointerMove = (event: PointerEvent) => {
      if (event.pointerType === 'touch') return
      const trigger = triggerRef.current
      if (!trigger) return
      const rect = trigger.getBoundingClientRect()
      const cx = rect.left + rect.width * 0.5
      const cy = rect.top + rect.height * 0.55
      const dx = (event.clientX - cx) / Math.max(260, window.innerWidth * 0.36)
      const dy = (event.clientY - cy) / Math.max(200, window.innerHeight * 0.32)
      const dist = Math.hypot(dx, dy)
      const clamped = dist > 1 ? 1 / dist : 1
      stateRef.current.pointerX = dx * clamped
      stateRef.current.pointerY = dy * clamped
    }
    const handlePointerLeave = () => {
      stateRef.current.pointerX = 0
      stateRef.current.pointerY = 0
    }
    window.addEventListener('pointermove', handlePointerMove, { passive: true })
    window.addEventListener('blur', handlePointerLeave)
    return () => {
      window.removeEventListener('pointermove', handlePointerMove)
      window.removeEventListener('blur', handlePointerLeave)
    }
  }, [isAnimated])

  const resetToStatic = useCallback(() => {
    if (motionRef.current) motionRef.current.style.transform = ''
    if (headGroupRef.current) headGroupRef.current.setAttribute('transform', '')
    if (pillEyesGroupRef.current) {
      pillEyesGroupRef.current.setAttribute('transform', '')
      pillEyesGroupRef.current.style.opacity = '1'
    }
    if (leftEyeRef.current) leftEyeRef.current.setAttribute('transform', '')
    if (rightEyeRef.current) rightEyeRef.current.setAttribute('transform', '')
    if (playGroupRef.current) {
      playGroupRef.current.setAttribute(
        'transform',
        'translate(50 79.9) scale(0.5) translate(-50 -79.9)'
      )
      playGroupRef.current.style.opacity = '0'
    }
    if (smileGroupRef.current) {
      smileGroupRef.current.setAttribute('transform', '')
      smileGroupRef.current.style.opacity = '0'
    }
    for (const el of [
      backOrbit1Ref.current,
      frontOrbit1Ref.current,
      backOrbit2Ref.current,
      frontOrbit2Ref.current,
    ]) {
      if (el) el.style.opacity = '0'
    }
    if (triggerRef.current) {
      triggerRef.current.dataset.logoPhase = 'wordmark'
    }
  }, [])

  useEffect(() => {
    if (!isAnimated) {
      resetToStatic()
      return
    }

    let rafId = 0
    stateRef.current.startedAt = performance.now()

    const tick = (now: number) => {
      const st = stateRef.current
      const elapsed = now - st.startedAt + st.cycleOffsetMs
      const cycleMs =
        ((elapsed % CYCLE_DURATION_MS) + CYCLE_DURATION_MS) % CYCLE_DURATION_MS
      const { phase, progress } = phaseAt(cycleMs)

      if (triggerRef.current && triggerRef.current.dataset.logoPhase !== phase) {
        triggerRef.current.dataset.logoPhase = phase
      }

      st.smoothEyeX += (st.pointerX - st.smoothEyeX) * 0.11
      st.smoothEyeY += (st.pointerY - st.smoothEyeY) * 0.11
      st.smoothHoverX += (st.hoverX - st.smoothHoverX) * 0.16
      st.smoothHoverY += (st.hoverY - st.smoothHoverY) * 0.16
      if (st.clickPulse > 0.001) st.clickPulse *= 0.88
      else st.clickPulse = 0

      if (motionRef.current) {
        const mx = st.smoothHoverX.toFixed(2)
        const my = st.smoothHoverY.toFixed(2)
        motionRef.current.style.transform =
          Math.abs(st.smoothHoverX) + Math.abs(st.smoothHoverY) > 0.03
            ? `translate3d(${mx}px, ${my}px, 0)`
            : ''
      }

      const breath = Math.sin(now * 0.0022)
      let headY = breath * 0.9
      let headRot = breath * 0.8
      let headScaleX = 1 - breath * 0.008
      let headScaleY = 1 + breath * 0.01

      if (st.clickPulse > 0.01) {
        headY -= st.clickPulse * 4.5
        headScaleX -= st.clickPulse * 0.04
        headScaleY += st.clickPulse * 0.055
      }

      let eyeTx = st.smoothEyeX * 4.2
      let eyeTy = st.smoothEyeY * 2.6
      let eyeScaleX = 1
      let eyeScaleY = 1
      let eyeRot = 0
      let pillOpacity = 1
      let playOpacity = 0
      let playScale = 0.55
      let smileOpacity = 0
      let smileScale = 0.82
      let orbitWorkingOpacity = 0
      let orbitDoneOpacity = 0

      const blinkWave = (cycleMs % 3400) / 3400
      let blinkScaleY = 1
      if (
        (phase === 'wordmark' || phase === 'idle') &&
        blinkWave > 0.86 &&
        blinkWave < 0.92
      ) {
        const bt = (blinkWave - 0.86) / 0.06
        blinkScaleY = 1 - Math.sin(bt * Math.PI) * 0.9
      }

      if (phase === 'play') {
        const enter = smoothstep(0.0, 0.22, progress)
        const exit = 1 - smoothstep(0.76, 1.0, progress)
        const envelope = enter * exit
        pillOpacity = 1 - envelope
        playOpacity = envelope
        playScale =
          0.58 + envelope * 0.44 + Math.sin(progress * Math.PI * 2) * 0.04 * envelope
        headY -= envelope * 2.2
        headRot += Math.sin(progress * Math.PI) * 3.8
        headScaleX += Math.sin(progress * Math.PI) * 0.02
        headScaleY -= Math.sin(progress * Math.PI) * 0.018
        eyeTx *= 1 - envelope * 0.65
        eyeTy *= 1 - envelope * 0.65
      } else if (phase === 'idle') {
        const settle = smoothstep(0, 0.24, progress)
        eyeScaleX = 0.9 + settle * 0.1
        eyeScaleY = (0.86 + settle * 0.14) * blinkScaleY
      } else if (phase === 'lookUp') {
        const env =
          smoothstep(0, 0.25, progress) * (1 - smoothstep(0.78, 1, progress))
        eyeTx = eyeTx * (1 - env) + 4.1 * env
        eyeTy = eyeTy * (1 - env) - 3.3 * env
        headY -= env * 3.1
        headRot -= env * 4.2
        headScaleX -= env * 0.015
        headScaleY += env * 0.024
      } else if (phase === 'working') {
        const env =
          smoothstep(0, 0.18, progress) * (1 - smoothstep(0.84, 1, progress))
        const bob = Math.sin(progress * Math.PI * 4)
        headY += bob * 2.1 * env - env * 1.4
        headRot += Math.sin(progress * Math.PI * 2) * 4.5 * env
        headScaleX += Math.cos(progress * Math.PI * 4) * 0.026 * env
        headScaleY -= Math.cos(progress * Math.PI * 4) * 0.028 * env
        eyeTx =
          Math.sin(progress * Math.PI * 3) * 3.4 * env + eyeTx * (1 - env)
        eyeTy = -1.2 * env + eyeTy * (1 - env)
        eyeScaleY = 1 - env * 0.3
        eyeRot = -6.5 * env
        orbitWorkingOpacity = env * 0.88
      } else if (phase === 'waiting') {
        const env =
          smoothstep(0, 0.25, progress) * (1 - smoothstep(0.78, 1, progress))
        eyeScaleX = 1 + env * 0.24
        eyeScaleY = 1 - env * 0.76
        headY += env * 1.3
        headScaleX += env * 0.018
        headScaleY -= env * 0.022
      } else if (phase === 'done') {
        const enter = smoothstep(0, 0.22, progress)
        const exit = 1 - smoothstep(0.76, 1, progress)
        const env = enter * exit
        pillOpacity = 1 - env
        smileOpacity = env
        smileScale = 0.76 + env * 0.26
        const hop = Math.sin(Math.min(1, progress * 1.5) * Math.PI)
        headY -= hop * 4.6 * env
        headScaleX -= hop * 0.032 * env
        headScaleY += hop * 0.048 * env
        orbitDoneOpacity = env * 0.82
      } else {
        eyeScaleY = blinkScaleY
      }

      if (headGroupRef.current) {
        headGroupRef.current.setAttribute(
          'transform',
          `translate(50 50) translate(0 ${headY.toFixed(2)}) rotate(${headRot.toFixed(2)}) scale(${headScaleX.toFixed(4)} ${headScaleY.toFixed(4)}) translate(-50 -50)`
        )
      }

      if (pillEyesGroupRef.current) {
        pillEyesGroupRef.current.style.opacity = pillOpacity.toFixed(3)
        pillEyesGroupRef.current.setAttribute(
          'transform',
          `translate(${eyeTx.toFixed(2)} ${(eyeTy + headY * 0.85).toFixed(2)}) rotate(${eyeRot.toFixed(2)} 50 79.9)`
        )
      }
      if (leftEyeRef.current) {
        leftEyeRef.current.setAttribute(
          'transform',
          `translate(42.24 79.94) scale(${eyeScaleX.toFixed(3)} ${eyeScaleY.toFixed(3)}) translate(-42.24 -79.94)`
        )
      }
      if (rightEyeRef.current) {
        rightEyeRef.current.setAttribute(
          'transform',
          `translate(57.76 79.94) scale(${eyeScaleX.toFixed(3)} ${eyeScaleY.toFixed(3)}) translate(-57.76 -79.94)`
        )
      }

      if (playGroupRef.current) {
        playGroupRef.current.style.opacity = playOpacity.toFixed(3)
        playGroupRef.current.setAttribute(
          'transform',
          `translate(50 ${(79.9 + headY * 0.85).toFixed(2)}) scale(${playScale.toFixed(3)}) translate(-50 -79.9)`
        )
      }

      if (smileGroupRef.current) {
        smileGroupRef.current.style.opacity = smileOpacity.toFixed(3)
        smileGroupRef.current.setAttribute(
          'transform',
          `translate(50 ${(79.9 + headY * 0.85).toFixed(2)}) scale(${smileScale.toFixed(3)}) translate(-50 -79.9)`
        )
      }

      const dashOffset1 = -((now * 0.065) % 240)
      const dashOffset2 = (now * 0.052) % 240
      if (backOrbit1Ref.current && frontOrbit1Ref.current) {
        backOrbit1Ref.current.style.opacity = (orbitWorkingOpacity * 0.72).toFixed(3)
        frontOrbit1Ref.current.style.opacity = orbitWorkingOpacity.toFixed(3)
        backOrbit1Ref.current.style.strokeDashoffset = dashOffset1.toFixed(1)
        frontOrbit1Ref.current.style.strokeDashoffset = (dashOffset1 - 70).toFixed(1)
      }
      if (backOrbit2Ref.current && frontOrbit2Ref.current) {
        const combined = Math.max(orbitWorkingOpacity * 0.68, orbitDoneOpacity)
        backOrbit2Ref.current.style.opacity = (combined * 0.65).toFixed(3)
        frontOrbit2Ref.current.style.opacity = combined.toFixed(3)
        backOrbit2Ref.current.style.strokeDashoffset = dashOffset2.toFixed(1)
        frontOrbit2Ref.current.style.strokeDashoffset = (dashOffset2 + 62).toFixed(1)
      }

      rafId = requestAnimationFrame(tick)
    }

    rafId = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(rafId)
  }, [isAnimated, resetToStatic])

  const handleTriggerPointerMove = (
    event: ReactPointerEvent<HTMLButtonElement>
  ) => {
    if (!isAnimated || event.pointerType === 'touch') return
    const rect = event.currentTarget.getBoundingClientRect()
    const nx = (event.clientX - (rect.left + rect.width / 2)) / (rect.width / 2)
    const ny =
      (event.clientY - (rect.top + rect.height / 2)) / (rect.height / 2)
    stateRef.current.hoverX = Math.max(-1, Math.min(1, nx)) * 4.2
    stateRef.current.hoverY = Math.max(-1, Math.min(1, ny)) * 2.1
  }

  const handleTriggerPointerLeave = () => {
    stateRef.current.hoverX = 0
    stateRef.current.hoverY = 0
  }

  const handleReplay = () => {
    if (reducedMotion) return
    stateRef.current.startedAt = performance.now()
    stateRef.current.cycleOffsetMs = 2850
    stateRef.current.clickPulse = 1
  }

  const orbitGrad1Id = `mascot-orbit-work-${uid}`
  const orbitGrad2Id = `mascot-orbit-done-${uid}`

  return (
    <span
      ref={motionRef}
      className={cn('inline-flex will-change-transform', props.className)}
    >
      <button
        ref={triggerRef}
        type='button'
        data-logo-phase='wordmark'
        data-logo-variant={variant}
        aria-label={props.ariaLabel || brandName}
        onClick={handleReplay}
        onPointerMove={handleTriggerPointerMove}
        onPointerLeave={handleTriggerPointerLeave}
        onPointerCancel={handleTriggerPointerLeave}
        className={cn(
          'text-foreground focus-visible:ring-ring inline-flex cursor-pointer items-center border-0 bg-transparent transition-opacity duration-150 select-none focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none',
          variant === 'lockup'
            ? 'gap-3 rounded-2xl px-2 py-1'
            : 'rounded-full p-0.5'
        )}
      >
        <svg
          className={cn(
            'text-foreground block shrink-0 overflow-visible',
            variant === 'lockup'
              ? 'h-12 w-14 sm:h-14 sm:w-[62px]'
              : 'h-14 w-16 sm:h-16 sm:w-[74px]'
          )}
          viewBox='-16 -10 132 118'
          fill='none'
          overflow='visible'
          aria-hidden='true'
        >
          <defs>
            <linearGradient
              id={orbitGrad1Id}
              x1='0%'
              y1='0%'
              x2='100%'
              y2='100%'
            >
              <stop offset='0%' stopColor='#e8a87c' />
              <stop offset='50%' stopColor='#d9854f' />
              <stop offset='100%' stopColor='#fbbf24' />
            </linearGradient>
            <linearGradient
              id={orbitGrad2Id}
              x1='100%'
              y1='0%'
              x2='0%'
              y2='100%'
            >
              <stop offset='0%' stopColor='#f3be99' />
              <stop offset='50%' stopColor='#e8a87c' />
              <stop offset='100%' stopColor='#6ee7b7' />
            </linearGradient>
          </defs>

          <g data-orbit-layer='back'>
            <g transform='translate(50 56) rotate(-17)'>
              <path
                ref={backOrbit1Ref}
                d='M -60 0 A 60 19 0 0 1 60 0'
                stroke={`url(#${orbitGrad1Id})`}
                strokeWidth='3.2'
                strokeLinecap='round'
                strokeDasharray='78 162'
                style={{ opacity: 0 }}
              />
            </g>
            <g transform='translate(50 52) rotate(14)'>
              <path
                ref={backOrbit2Ref}
                d='M -57 0 A 57 17 0 0 1 57 0'
                stroke={`url(#${orbitGrad2Id})`}
                strokeWidth='2.8'
                strokeLinecap='round'
                strokeDasharray='66 174'
                style={{ opacity: 0 }}
              />
            </g>
          </g>

          <g ref={headGroupRef}>
            <path d={MOULI_MASCOT_HEAD_PATH} fill='currentColor' />
          </g>

          <g ref={pillEyesGroupRef} fill='currentColor'>
            <rect
              ref={leftEyeRef}
              x='37.89'
              y='73.39'
              width='8.69'
              height='13.09'
              rx='4.35'
            />
            <rect
              ref={rightEyeRef}
              x='53.42'
              y='73.39'
              width='8.69'
              height='13.09'
              rx='4.35'
            />
          </g>

          <g ref={playGroupRef} style={{ opacity: 0 }}>
            <path
              d='M 44.8 73.1 L 57.9 79.9 L 44.8 86.7 Z'
              fill='currentColor'
              stroke='currentColor'
              strokeWidth='2.4'
              strokeLinejoin='round'
            />
          </g>

          <g ref={smileGroupRef} style={{ opacity: 0 }}>
            <path
              d='M 37.6 82.8 Q 42.2 74.6 46.8 82.8'
              stroke='currentColor'
              strokeWidth='3.5'
              strokeLinecap='round'
              fill='none'
            />
            <path
              d='M 53.2 82.8 Q 57.8 74.6 62.4 82.8'
              stroke='currentColor'
              strokeWidth='3.5'
              strokeLinecap='round'
              fill='none'
            />
          </g>

          <g data-orbit-layer='front'>
            <g transform='translate(50 56) rotate(-17)'>
              <path
                ref={frontOrbit1Ref}
                d='M 60 0 A 60 19 0 0 1 -60 0'
                stroke={`url(#${orbitGrad1Id})`}
                strokeWidth='3.4'
                strokeLinecap='round'
                strokeDasharray='78 162'
                style={{ opacity: 0 }}
              />
            </g>
            <g transform='translate(50 52) rotate(14)'>
              <path
                ref={frontOrbit2Ref}
                d='M 57 0 A 57 17 0 0 1 -57 0'
                stroke={`url(#${orbitGrad2Id})`}
                strokeWidth='3'
                strokeLinecap='round'
                strokeDasharray='66 174'
                style={{ opacity: 0 }}
              />
            </g>
          </g>
        </svg>

        {variant === 'lockup' && (
          <span className='text-foreground text-3xl font-bold tracking-[-0.03em] sm:text-4xl'>
            {brandName}
          </span>
        )}
      </button>
    </span>
  )
}
