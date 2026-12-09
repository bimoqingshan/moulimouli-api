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
const ROBOT = [
  '..........A..........',
  '..........H..........',
  '.......HHHHHHH.......',
  '.....HHHHHHHHHHH.....',
  '....HHHHHHHHHMMMM....',
  '...HHVVVVVVVVVVVMM...',
  '..AHHVVVVVVVVVVVMMA..',
  '..AHHVVEEVVEEVVVMMA..',
  '..AHHVVEEVVEEVVVMMA..',
  '...HHVVVVVVVVVVVMM...',
  '....HMMMMMMMMMMM.....',
] as const

const GLYPHS: Record<string, string> = {
  A: '+',
  H: ':',
  M: '#',
  V: '.',
  E: '·',
}

const robot = ROBOT.map((row, y) =>
  Array.from(row, (pixel, x) => (
    // eslint-disable-next-line react/no-array-index-key -- The fixed sprite coordinates identify each pixel.
    <span key={`${x}-${y}`} data-pixel={pixel}>
      {GLYPHS[pixel]}
    </span>
  ))
)

export function PixelRobot() {
  return (
    <div className='pixel-robot-avatar' aria-hidden='true'>
      <div className='pixel-robot'>{robot}</div>
    </div>
  )
}

const drones = ['relay', 'orbit', 'scout', 'signal', 'comet', 'pulse']
const drone = [
  '    +    ',
  '   :::   ',
  '  ##%##  ',
  ' +#o.o#+ ',
  '  #####  ',
  '   # #   ',
].join('\n')

export function PixelRobotField(props: { paused: boolean }) {
  return (
    <div
      className='pixel-robot-field'
      data-paused={props.paused}
      aria-hidden='true'
    >
      {drones.map((name) => (
        <pre key={name} className={`pixel-drone pixel-drone-${name}`}>
          {drone}
        </pre>
      ))}
    </div>
  )
}
