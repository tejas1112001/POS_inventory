import { useId } from 'react';
import { cn } from '@/lib/utils';

// useSvgId is useId without the characters that break url(#...) references.
const useSvgId = () => `s${useId().replace(/[^\w-]/g, '')}`;

// Waves are the soft teal shapes in the top-left and bottom-right corners of
// the storefront's page. Only decoration: they sit behind everything and
// never take a click.
export function Waves() {
  const id = useSvgId();
  const wave = (flip) => (
    <svg
      aria-hidden="true"
      viewBox="0 0 400 260"
      preserveAspectRatio="none"
      className={cn(
        'pointer-events-none absolute -z-10 h-44 w-64 sm:h-64 sm:w-[26rem]',
        flip ? 'right-0 bottom-0 rotate-180' : 'top-0 left-0'
      )}
    >
      <defs>
        <linearGradient id={`${id}${flip ? 'b' : 'a'}`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#20b6a4" stopOpacity="0.32" />
          <stop offset="1" stopColor="#20b6a4" stopOpacity="0.04" />
        </linearGradient>
      </defs>
      <path d="M0 0H400C320 30 270 95 190 150C120 198 55 214 0 222Z" fill={`url(#${id}${flip ? 'b' : 'a'})`} />
      <path d="M0 0H250C200 50 140 105 0 150Z" fill="#20b6a4" fillOpacity="0.1" />
    </svg>
  );
  return (
    <>
      {wave(false)}
      {wave(true)}
    </>
  );
}

// EmptyBag is the picture for a shop with nothing listed yet: a teal
// shopping bag with a cart on it, between two leaves.
export function EmptyBag({ className }) {
  const id = useSvgId();
  return (
    <svg aria-hidden="true" viewBox="0 0 260 200" className={className}>
      <defs>
        <linearGradient id={`${id}bag`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#34c9b5" />
          <stop offset="1" stopColor="#13877f" />
        </linearGradient>
      </defs>
      <ellipse cx="130" cy="184" rx="100" ry="10" fill="#def2ee" />
      {/* leaves */}
      <path d="M78 176C40 172 22 140 26 112C52 122 74 146 78 176Z" fill="#cdeee8" />
      <path d="M74 178C56 158 50 132 58 104C74 122 82 150 74 178Z" fill="#b9e7df" />
      <path d="M182 176C220 172 238 140 234 112C208 122 186 146 182 176Z" fill="#cdeee8" />
      <path d="M186 178C204 158 210 132 202 104C186 122 178 150 186 178Z" fill="#b9e7df" />
      {/* bag */}
      <path d="M86 70H174L186 172Q187 182 177 182H83Q73 182 74 172Z" fill={`url(#${id}bag)`} />
      <path d="M86 70H174L176 86H84Z" fill="#fff" fillOpacity="0.16" />
      <path d="M108 76V58A22 22 0 0 1 152 58V76" fill="none" stroke="#13877f" strokeWidth="7" strokeLinecap="round" />
      <circle cx="108" cy="78" r="4.5" fill="#0f6e68" />
      <circle cx="152" cy="78" r="4.5" fill="#0f6e68" />
      {/* cart */}
      <circle cx="130" cy="128" r="29" fill="#fff" />
      <path
        d="M114 115H120L126 137H143L148 122H122"
        fill="none"
        stroke="#17807a"
        strokeWidth="4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="128" cy="144" r="3" fill="#17807a" />
      <circle cx="141" cy="144" r="3" fill="#17807a" />
      {/* sparkle */}
      <g stroke="#20b6a4" strokeWidth="4" strokeLinecap="round">
        <path d="M192 44L198 28" />
        <path d="M201 58L216 49" />
        <path d="M203 72L220 73" />
      </g>
    </svg>
  );
}
