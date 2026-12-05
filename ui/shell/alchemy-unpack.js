// One set of local paint servers per drawing. The same field may appear in
// several branches, so fragments must never refer to another vessel's defs.
(function (global) {
  'use strict';
  let serial = 0;
  function art(type, state, w, h, defs, body) {
    const prefix = 'al-unpack-' + (++serial) + '-';
    return `<svg class="al-unpack-${type} ${state}" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id="au-brass">
          <stop stop-color="#8d5731"/><stop offset=".18" stop-color="#ebbd74"/>
          <stop offset=".32" stop-color="#fff1bd"/><stop offset=".55" stop-color="#c28b49"/>
          <stop offset=".78" stop-color="#865332"/><stop offset="1" stop-color="#efc783"/>
        </linearGradient>
        <linearGradient id="au-glass">
          <stop stop-color="#7da7b3"/><stop offset=".095" stop-color="#213e4b"/>
          <stop offset=".22" stop-color="#587f89"/><stop offset=".35" stop-color="#284454"/>
          <stop offset=".65" stop-color="#122934"/><stop offset=".9" stop-color="#355664"/>
          <stop offset="1" stop-color="#93c1c4"/>
        </linearGradient>
        ${defs}
      </defs>
      <g fill="none" stroke-linecap="round" stroke-linejoin="round">${body}</g>
    </svg>`.replaceAll('au-',prefix);
  }

  function box(open, animate = false) {
    const defs = `
      <linearGradient id="au-cover" x2="1" y2=".45">
        <stop stop-color="#23414e"/><stop offset=".5" stop-color="#47727c"/><stop offset="1" stop-color="#132d39"/>
      </linearGradient>
      <linearGradient id="au-pane" x2=".2" y2="1">
        <stop stop-color="#305c6a"/><stop offset="1" stop-color="#0e2330"/>
      </linearGradient>
      <radialGradient id="au-aura">
        <stop stop-color="#8dfff4" stop-opacity=".75"/><stop offset="1" stop-color="#39d0ca" stop-opacity="0"/>
      </radialGradient>
      <g id="au-slice">
        <path d="M22 52L70 31L118 52V55L70 76L22 55Z" fill="#176977" stroke="#74cec9"/>
        <path d="M22 52L70 31L118 52L70 73Z" fill="#245662" stroke="#b1fff1"/>
        <path d="M35 52L70 37L105 52L70 67ZM45 52L70 41L95 52L70 63Z" stroke="#65e0d1"/>
        <path d="M54 52L70 45L86 52L70 59Z" fill="#befff5"/>
      </g>`;
    const wafers = open ? `
      <g class="al-unpack-layers">
        <ellipse cx="70" cy="51" rx="69" ry="43" fill="url(#au-aura)"/>
        <use href="#au-slice" y="4"/><use href="#au-slice" y="-3"/><use href="#au-slice" y="-10"/>
      </g>` : '';
    const body = `
      <ellipse cx="70" cy="109" rx="50" ry="10" fill="#031723" opacity=".42"/>
      <path d="M66 113V124H74V113" fill="url(#au-glass)" stroke="#95bcc3"/>
      <path d="M70 116V124" stroke="#74dfd3" stroke-width="2"/>
      <path d="M18 57L70 34L122 57V95L70 119L18 95Z" fill="url(#au-pane)" stroke="#e2b578" stroke-width="2"/>
      <path d="M18 57L70 80L122 57L70 34Z" fill="#091f2b" stroke="#af9668"/>
      ${wafers}
      <path d="M18 57L70 80V118L18 95Z" fill="url(#au-cover)" stroke="#debb7e"/>
      <path d="M70 80L122 57V95L70 118Z" fill="url(#au-pane)" stroke="#e8c07e"/>
      <path d="M21 63L66 83V111L21 91ZM75 83L118 63V91L75 111Z" stroke="#8fbec1" opacity=".7"/>
      <path d="M29 68V94M59 81V106" stroke="#81a9b1" stroke-width="2" opacity=".5"/>
      <g transform="matrix(1 .44 0 1 44 87)">
        <circle r="12.7" fill="#142c36" stroke="#f2cd8a" stroke-width="1.4"/>
        <circle r="10.7" stroke="#926842"/>
        <path d="M-4-6H1Q8-6 4-1L2 0Q7 1 5 4Q4 6 1 6H-4M-2-6V6M-2 0H2M-1-8V-6M2-8V-6M-1 6V8M2 6V8" stroke="#ffe2a5" stroke-width="1.7"/>
      </g>
      <g transform="matrix(1 -.44 0 1 79 84)">
        <path d="M0 0H35V22H0Z" fill="#0e2230" stroke="#60828c"/>
        <path d="M4 4H31M4 11H31M4 18H31" stroke="#395c69" stroke-width="3"/>
        <path class="al-unpack-ledger" d="M4 4H31M4 11H31M4 18H31" stroke="#83e5d9" stroke-dasharray="6 3 1 4 8 2 3 9 6 4" stroke-width="1.6"/>
      </g>
      <path d="M18 56V95L70 118L122 95V56M70 81V118" stroke="url(#au-brass)" stroke-width="3.6"/>
      <path d="M18 91L70 114L122 91M67 80V115M73 80V115" stroke="#f4cf98" opacity=".7"/>
      <g class="al-unpack-lid">
        <path d="M15 51L70 27L125 51V59L70 84L15 59Z" fill="url(#au-glass)" stroke="#e5ba76" stroke-width="1.5"/>
        <path d="M15 51L70 27L125 51L70 76Z" fill="url(#au-cover)" stroke="#ffdf9d" stroke-width="2"/>
        <path d="M23 51L70 31L117 51L70 72ZM31 51L70 34L109 51L70 69Z" stroke="#9cbfc1"/>
        <path d="M24 51H116M70 31V72" stroke="#bc965d"/>
        <ellipse cx="70" cy="51" rx="22" ry="10" fill="#1d3540" stroke="#edc781" stroke-width="1.4"/>
        <ellipse cx="70" cy="51" rx="17" ry="7" stroke="#a07a4d" stroke-dasharray="1 2"/>
        <path d="M56 51L70 45L84 51L70 57Z" fill="url(#au-brass)" stroke="#ffde9b"/>
        <path d="M63 51L70 48L77 51L70 54Z" fill="#1e5860" stroke="#b1fff5"/>
        <path d="M15 56L70 81L125 56M70 77V84" stroke="#f0c17d"/>
        <path d="M23 55V63M30 58V66M110 58V66M117 55V63" stroke="url(#au-brass)" stroke-width="3"/>
      </g>`;
    return art('box', (open ? 'is-open' : 'is-closed') + (animate ? ' is-unpacking' : ''), 140, 124, defs, body);
  }
  // Neck and drain positions are identical across silhouettes so tubes stay put.
  const shapes = {
    Header: ['M36 10V22L15 35V64L36 79V84H52V79L73 64V35L52 22V10Z',
      'M40 15V25L20 38V58M20 62L32 71', 'M44 29L63 40V58L44 70L25 58V40ZM25 40L44 51L63 40M44 51V70', '#efc579', '#875032'],
    Transaction: ['M36 10V23C-1 39 17 67 38 79V84H50V79C71 67 89 39 52 23V10Z',
      'M40 15V26Q19 37 22 51M23 56L25 60', 'M34 39H54M30 46H58M32 53H56M37 60H51', '#6de4d3', '#135159'],
    Input: ['M37 10V25H20Q14 25 17 32L38 71V84H50V71L71 32Q74 25 68 25H51V10Z',
      'M41 15V29H21L32 51', 'M29 36L44 51L59 36M35 50L44 59L53 50', '#83cfe8', '#21518a'],
    Output: ['M38 10V25L16 65Q12 74 23 74H37V84H51V74H65Q76 74 72 65L50 25V10Z',
      'M42 15V26L22 64M22 69H34', 'M32 62L44 50L56 62M37 49L44 42L51 49', '#83eac0', '#127060'],
    count: ['M37 10V21C11 26 27 43 39 47V51C27 55 11 73 37 79V84H51V79C77 73 61 55 49 51V47C61 43 77 26 51 21V10Z',
      'M41 15V24Q25 28 31 36M38 57Q23 68 34 73', 'M32 31H56M37 37H51M44 44V67M33 70L44 65L55 70', '#ffcb7a', '#935c29'],
    Witness: ['M37 10V23C14 26 19 45 31 49C13 59 25 77 37 78V84H51V78C63 77 75 59 57 49C69 45 74 26 51 23V10Z',
      'M41 15V26Q24 30 30 40M32 55Q25 62 32 70', 'M34 32L54 43M54 32L34 43M34 56L54 67M54 56L34 67', '#c5bbff', '#554394'],
    Script: ['M37 10V22L24 31V69L37 78V84H51V78L64 69V31L51 22V10Z',
      'M41 15V25L29 34V62M30 67L36 71', 'M40 42L33 49L40 56M48 42L55 49L48 56', '#7ed3ec', '#23608b'],
    field: ['M37 10V29C37 35 25 32 25 44V64Q25 75 37 78V84H51V78Q63 75 63 64V44C63 32 51 35 51 29V10Z',
      'M41 15V30C41 38 30 36 30 45V61M31 66L33 69', 'M51 44H60M55 50H60M51 56H60M55 62H60M51 68H58', '#7bd9cd', '#156475']
  };
  function vessel(kind, active) {
    const [shape, glint, detail, top, base] = Object.hasOwn(shapes, kind) ? shapes[kind] : shapes.field;
    const defs = `
      <clipPath id="au-boundary"><path d="${shape}"/></clipPath>
      <linearGradient id="au-liquid" x2="0" y2="1">
        <stop stop-color="${top}"/><stop offset=".73" stop-color="${base}"/><stop offset="1" stop-color="#0b363e"/>
      </linearGradient>`;
    const height = active ? 11 : kind === 'Input' ? 33 : kind === 'count' ? 58 : 49;
    const body = `
      <path d="M40 0V94H48V0" fill="url(#au-glass)" stroke="#92b5be"/>
      <path d="M44 0V10M44 84V94" stroke="${top}" stroke-width="2"/>
      <path d="${shape}" fill="url(#au-glass)"/>
      <g clip-path="url(#au-boundary)">
        <g class="al-unpack-fluid">
          <path d="M0 ${height}q11 -4 22 0t22 0t22 0t22 0V87H0Z" fill="url(#au-liquid)" stroke="#c8ffff"/>
          <g class="al-unpack-foam" stroke="#f4ffff" opacity=".8">
            <circle cx="39" cy="63" r="2.1"/><circle cx="49" cy="69" r="1.4"/><circle cx="54" cy="55" r="1"/>
          </g>
        </g>
        <path d="${detail}" stroke="#d4fbff" stroke-width="1.3" opacity=".86"/>
      </g>
      <path d="${shape}" stroke="#a4cfd6" stroke-width="1.45"/>
      <path d="${glint}" stroke="#e3ffff" stroke-width="2.4" opacity=".78"/>
      <path d="M37 17H51M38 78H50" stroke="#cf9654" stroke-width="2"/>
      <g fill="url(#au-brass)" stroke="#ffdc9e">
        <rect x="33" y="6" width="22" height="7" rx="2.4"/>
        <rect x="34" y="81" width="20" height="6" rx="2"/>
      </g>
      <path d="M36 8H50M36 83H49" stroke="#fff0c3"/>
      <g class="al-unpack-mark">
        <path d="M51 10L63 19" stroke="#ecd096" stroke-width="1.5"/>
        <path d="M65 13L72 21L65 29L58 21Z" fill="#174045" stroke="#ffe4a6" stroke-width="1.6"/>
        <path d="M62 21L64 23L68 19" stroke="#b4fff1" stroke-width="1.8"/>
      </g>`;
    return art('vessel', active ? 'is-active' : 'is-idle', 88, 94, defs, body);
  }
  global.GatewayAlchemyUnpack = { box, vessel };
})(window);
