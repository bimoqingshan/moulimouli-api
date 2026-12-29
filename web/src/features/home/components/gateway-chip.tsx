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
import { MOULI_MASCOT_HEAD_PATH } from '@/components/brand'

// Isometric circuit cross-section. Each layer shares an exact footprint,
// so the light guide and the vents stay aligned at every viewport size.
export function GatewayChip() {
  return (
    <g transform='translate(360 224)'>
      <defs>
        <linearGradient id='chip-cap' x2='.8' y2='1'>
          <stop stopColor='#525457' />
          <stop offset='.44' stopColor='#303236' />
          <stop offset='1' stopColor='#18191c' />
        </linearGradient>
        <linearGradient id='chip-wall'>
          <stop stopColor='#111114' />
          <stop offset='.048' stopColor='#444448' />
          <stop offset='.39' stopColor='#202124' />
          <stop offset='.47' stopColor='#303035' />
          <stop offset='.5' stopColor='#404045' />
          <stop offset='.54' stopColor='#151619' />
          <stop offset='.92' stopColor='#111215' />
          <stop offset='1' stopColor='#343438' />
        </linearGradient>
        <linearGradient id='chip-rim'>
          <stop stopColor='#58595c' />
          <stop offset='.26' stopColor='#aaa9a8' />
          <stop offset='.5' stopColor='#e6e5e2' />
          <stop offset='.81' stopColor='#4d4e51' />
          <stop offset='1' stopColor='#9a9b9e' />
        </linearGradient>
        <linearGradient id='chip-core'>
          <stop stopColor='#d9440a' />
          <stop offset='.04' stopColor='#ff971c' />
          <stop offset='.12' stopColor='#ff5b0a' />
          <stop offset='.41' stopColor='#ff4500' />
          <stop offset='.5' stopColor='#ffac33' />
          <stop offset='.57' stopColor='#ff6000' />
          <stop offset='.89' stopColor='#f43b02' />
          <stop offset='1' stopColor='#ff9e44' />
        </linearGradient>
        <linearGradient id='chip-ceramic' x2='.2' y2='1'>
          <stop stopColor='#fff' />
          <stop offset='1' stopColor='#ffe9d8' />
        </linearGradient>
        <filter id='chip-glow' x='-70%' y='-100%' width='240%' height='300%'>
          <feGaussianBlur stdDeviation='15' />
        </filter>
        <pattern
          id='chip-dots'
          width='6'
          height='6'
          patternUnits='userSpaceOnUse'
        >
          <circle cx='2' cy='2' r='.85' fill='#000' opacity='.6' />
        </pattern>
        <path
          id='chip-plane'
          d='M-144 -12 -23 -82Q0 -95 23 -82L144 -12Q165 0 144 12L23 82Q0 95 -23 82L-144 12Q-165 0 -144 -12Z'
        />
        <path
          id='chip-edge'
          d='M-154.5 0Q-154.5 6 -144 12L-23 82Q0 95 23 82L144 12Q154.5 6 154.5 0'
        />
        <path
          id='chip-band'
          d='M-154.5 0V30Q-154.5 36 -144 42L-23 112Q0 125 23 112L144 42Q154.5 36 154.5 30V0Z'
        />
        <g id='chip-plate'>
          <use
            href='#chip-band'
            fill='url(#chip-wall)'
            stroke='#08090a'
            strokeWidth='1.2'
          />
          <use
            href='#chip-plane'
            fill='url(#chip-cap)'
            stroke='url(#chip-rim)'
            strokeWidth='1.5'
          />
          <use
            href='#chip-edge'
            y='26'
            fill='none'
            stroke='#030305'
            strokeWidth='2'
          />
          <use
            href='#chip-edge'
            y='28'
            fill='none'
            stroke='#ffffff'
            strokeOpacity='.21'
          />
        </g>
        <g id='chip-vents'>
          {Array.from({ length: 20 }, (_, index) => (
            <rect
              key={index}
              x={index * 4.3}
              width='2.6'
              height='14'
              rx='1.3'
              fill='#060607'
              stroke='#ffffff'
              strokeOpacity='.2'
              strokeWidth='.6'
            />
          ))}
        </g>
        <g id='chip-logo'>
          <path d={MOULI_MASCOT_HEAD_PATH} />
          <rect x='37.89' y='73.39' width='8.69' height='13.09' rx='4.35' />
          <rect x='53.42' y='73.39' width='8.69' height='13.09' rx='4.35' />
        </g>
      </defs>
      <use href='#chip-plane' y='110' opacity='.66' filter='url(#chip-glow)' />
      <g transform='translate(0 53)'>
        <use href='#chip-plate' />
        <use href='#chip-vents' transform='translate(-134 24) skewY(30)' />
        <use href='#chip-vents' transform='translate(48 74) skewY(-30)' />
      </g>
      <use
        href='#chip-band'
        fill='#ff5100'
        filter='url(#chip-glow)'
        opacity='.9'
        y='14'
      />
      <g transform='translate(0 7) scale(.92 1.15)'>
        <use href='#chip-band' fill='url(#chip-core)' stroke='#ff7b29' />
        <use
          href='#chip-edge'
          y='29'
          stroke='#ffb659'
          fill='none'
          strokeWidth='2'
        />
        <use
          href='#chip-plane'
          fill='#ff5f10'
          stroke='#ffd19b'
          strokeWidth='2'
        />
        {[3, 8, 13, 18, 23].map((y) => (
          <use
            key={y}
            href='#chip-edge'
            y={y}
            fill='none'
            stroke='#ffe1a5'
            strokeOpacity='.52'
          />
        ))}
      </g>
      <g className='gateway-map__lid'>
        <g transform='translate(0 -52)'>
          <use
            href='#chip-plane'
            y='46'
            opacity='.68'
            filter='url(#chip-glow)'
          />
          <use href='#chip-plate' />
          <use
            href='#chip-plane'
            transform='scale(.94)'
            fill='url(#chip-dots)'
            stroke='#111214'
          />
          <use
            href='#chip-plane'
            transform='scale(.82)'
            fill='url(#chip-cap)'
            stroke='#fff'
            strokeOpacity='.16'
          />
          <use
            href='#chip-edge'
            y='32'
            stroke='#ff8a40'
            strokeWidth='2.2'
            fill='none'
          />
          <g transform='matrix(1 .577 -1 .577 0 -57)'>
            <use href='#chip-logo' transform='translate(4 4)' fill='#0c0d10' />
            <use href='#chip-logo' transform='translate(2 2)' fill='#c6b7ae' />
            <use href='#chip-logo' fill='url(#chip-ceramic)' />
          </g>
          <g transform='translate(-120 39) skewY(30)'>
            <rect x='-8' y='-5' width='46' height='10' rx='5' fill='#111114' />
            {[0, 11, 22].map((x) => (
              <circle key={x} cx={x} r='2.8' fill='#ff712b' />
            ))}
            <circle cx='33' r='2.6' fill='#525053' />
          </g>
          <g transform='translate(48 82) skewY(-30)'>
            <rect width='72' height='5' rx='2.5' fill='#050507' />
            <rect x='2' y='1' width='39' height='3' rx='1.5' fill='#ff762b' />
          </g>
        </g>
      </g>
    </g>
  )
}
