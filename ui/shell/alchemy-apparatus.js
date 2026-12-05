// Connected glassware. Each section has a fixed aspect ratio and a stretch of
// feed pipe that extends to its neighbour, even when the bench changes width.
(function (global) {
  'use strict';
  let serial = 0;
  const labels = [['Extract', 'Bitcoin fields'], ['Process', 'Filter & calculate'], ['Collect', 'Result vials']];
  const pipes = [
    'M76 95V53Q76 40 89 40H142Q155 40 155 53V77 M168 77V40Q168 26 182 26H700',
    'M-100 26H269Q285 26 285 42V78 M285 124V150Q285 160 295 160H319Q330 160 330 148V50Q330 36 344 36H379Q391 36 391 48V83 M407 81V42Q407 26 423 26H920',
    'M-100 26H641Q655 26 655 40V94 M545 26V94 M600 26V94'
  ];
  const instruments = [
    `<g class="al-instrument" stroke="#d9b375" stroke-width="1.6">
<path d="M38 106L75 89L112 106V149L75 167L38 149Z" fill="#243847"/><path d="M38 106L75 125L112 106M75 125V167M38 119L75 138L112 119M38 133L75 152L112 133"/>
<path d="M146 70V88C101 116 144 142 157 152V167H166V152C179 142 222 116 177 88V70Z" fill="url(#gwb-glass)" stroke="#a7cacf"/>
<path d="M137 115Q161 119 186 115Q186 128 162 149Q139 130 137 115" fill="url(#gwb-potion)" stroke="none"/>
<path d="M142 73H181M151 154H172M153 167H170M116 179H204" stroke-width="5"/><path d="M127 97V177M122 110H143M182 110H196V178"/>
<g class="al-rig-bubbles" stroke="#dcfff4"><circle cx="157" cy="126" r="2.5"/><circle cx="168" cy="133" r="1.5"/></g>
<path d="M151 92Q135 101 141 112" stroke="#ddffff" stroke-width="3"/>
</g>`,
    `<g class="al-instrument" stroke="#d9b375" stroke-width="1.6">
<path d="M253 75H317L291 115V129H279V115Z" fill="url(#gwb-glass)" stroke="#a7cacf"/><path d="M261 86H309L300 99H270Z" fill="#96754f"/><path d="M270 87L279 98M280 87L289 98M290 87L299 98M300 87L290 98M290 87L280 98M280 87L272 96"/>
<path d="M385 69V95A39 39 0 1 0 413 95V69Z" fill="url(#gwb-glass)" stroke="#b2d6d7"/>
<path d="M364 125Q380 119 399 125T434 125A35.5 35.5 0 1 1 364 125Z" fill="url(#gwb-potion)" stroke="none"/>
<path d="M381 69H417M369 169H429L437 179H361Z" stroke-width="4"/><path d="M382 104Q367 114 370 132" stroke="#dffafa" stroke-width="3"/>
<g class="al-rig-bubbles" stroke="#dcfff4"><circle cx="394" cy="141" r="3"/><circle cx="415" cy="135" r="5"/><circle cx="404" cy="115" r="3"/><circle cx="391" cy="123" r="2"/></g>
</g>`,
    `<g class="al-instrument"><path d="M512 178V114H688V178" stroke="#b39668" stroke-width="5"/>
<use href="#gwb-vial" x="545" y="93"/><use href="#gwb-vial" x="600" y="93"/><use href="#gwb-vial" x="655" y="93"/>
<path d="M503 122H697M505 177H695" stroke="#be995e" stroke-width="7"/><path d="M503 120H697M505 175H695" stroke="#f6cd8e" stroke-width="1.5"/></g>`
  ];
  function drawing(i) {
    const prefix = 'al-glass-' + (++serial) + '-';
    const vial = i === 2 ? `<g id="gwb-vial"><path d="M-13 0V63Q0 83 13 63V0Z" fill="url(#gwb-glass)" stroke="#a1c9cb"/><path d="M-10 30Q0 33 10 30V62Q0 77 -10 62Z" fill="url(#gwb-potion)"/><rect x="-17" y="-6" width="34" height="10" rx="3" fill="#9b7446" stroke="#ffdb94"/><path d="M-7 10V52M6 16H12M6 23H12M6 30H12" stroke="#c9f6f8" opacity=".65"/></g>` : '';
    return `<svg class="al-apparatus-drawing" aria-hidden="true" focusable="false" viewBox="${240*i} 12 240 180">
<defs>
<linearGradient id="gwb-glass"><stop stop-color="#548897"/><stop offset=".09" stop-color="#254350"/><stop offset=".2" stop-color="#44626e"/><stop offset=".32" stop-color="#182e3b"/><stop offset=".8" stop-color="#203643"/><stop offset="1" stop-color="#6c8d95"/></linearGradient>
<linearGradient id="gwb-potion" x2="0" y2="1"><stop stop-color="var(--al-rig-water)"/><stop offset="1" stop-color="#135759"/></linearGradient>
<path id="gwb-line" d="${pipes[i]}"/>
${vial}
</defs>
<g fill="none" stroke-linejoin="round" stroke-linecap="round">
<path d="M${i === 0 ? 15 : -100} 181H${i === 2 ? 705 : 920}M${i === 0 ? 28 : -100} 185H${i === 2 ? 692 : 920}" stroke="#92744d"/>
<use href="#gwb-line" stroke="#8ca8ae" stroke-width="9"/><use href="#gwb-line" stroke="#1c3744" stroke-width="6"/><use href="#gwb-line" class="al-rig-current" stroke-width="3"/>
${instruments[i]}
</g></svg>`.replaceAll('gwb-', prefix);
  }

  // Small silhouettes mirror the extractor, round reaction flask and vial rack.
  function miniature(i) {
    const glass = [
      '<path d="M8 3h8M9 3v5l-5 6 8 7 8-7-5-6V3M5 14h14M12 21v2"/><path stroke="#7ce1d2" d="M9 16l3 2.5 3-2.5"/>',
      '<path d="M8 2h8M9 2v6a7.2 7.2 0 1 0 6 0V2M6 22h12"/><path stroke="#7ce1d2" d="M6 14q3-2 6 0t6 0"/><circle cx="14" cy="11" r="1" fill="#7ce1d2" stroke="none"/>',
      '<path d="M2 20V10h20v10M2 20h20M4 4h6M14 4h6M5 4v11a2 2 0 0 0 4 0V4M15 4v11a2 2 0 0 0 4 0V4"/><path stroke="#7ce1d2" d="M7 12v3m10-3v3"/>'
    ];
    return `<svg class="al-apparatus-mini" viewBox="0 0 24 24" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${glass[i]}</svg>`;
  }

  function mount(root, onSelect) {
    root.classList.add('al-apparatus');
    root.innerHTML = `<nav aria-label="Alchemy workspaces" class="al-apparatus-nav">
      <button type="button" data-apparatus-index="-1" class="al-apparatus-all">
        <svg viewBox="0 0 32 26" aria-hidden="true" width="32" height="26" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round">
          <path d="M5 13V7Q5 4 8 4H24Q27 4 27 7V13M16 4V9M1 24H31"/>
          <circle cx="5" cy="16" r="3.5"/><circle cx="16" cy="14" r="5"/><circle cx="27" cy="16" r="3.5"/>
        </svg>Overview
      </button>
      <div class="al-apparatus-rig">${labels.map(([name, hint], i) => `
        <button type="button" data-apparatus-index="${i}" aria-label="${name}" class="al-apparatus-stage">
          <span class="al-apparatus-art">${drawing(i)}</span>
          <span class="al-apparatus-label">${miniature(i)}${name}<span class="al-apparatus-count"></span></span>
          <small>${hint}</small>
        </button>`).join('')}
      </div></nav>`;
    // Keep selection and presentation independent. Touch has no persistent
    // hover, so a tap gives a brief look without requiring a second tap.
    let peekTimer;
    function dismiss(){
      clearTimeout(peekTimer);
      root.classList.remove('is-peeking');
    }
    root.addEventListener('pointerdown',event=>{
      if(event.pointerType==='mouse')return;
      dismiss();
      root.classList.add('is-peeking');
      peekTimer=setTimeout(dismiss,1800);
    });
    root.parentElement.addEventListener('pointerdown',event=>{
      if(!root.contains(event.target))dismiss();
    },true);
    root.addEventListener('keydown',event=>{
      if(event.key==='Escape'){
        dismiss();event.stopPropagation();event.preventDefault();
        root.querySelector(':focus')?.blur();
      }
    });
    const buttons = Array.from(root.querySelectorAll('[data-apparatus-index]'));
    buttons.forEach((button, n) => {
      button.addEventListener('click', () => onSelect(n - 1));
      button.addEventListener('keydown', event => {
        const next = {ArrowRight: (n + 1) % 4, ArrowLeft: (n + 3) % 4, Home: 0, End: 3}[event.key];
        if (!Number.isInteger(next)) return;
        event.preventDefault();
        buttons[next].focus();
      });
    });
    function update(index, counts = []) {
      root.classList.toggle('is-focused', index >= 0);
      buttons.forEach((button, n) => {
        button.setAttribute('aria-pressed', String(index === n - 1));
        if (!n) return;
        const count = counts[n - 1] || 0;
        button.querySelector('.al-apparatus-count').textContent = String(count);
        button.title = labels[n - 1][0] + ' · ' + count + ' ' + ['source', 'step', 'collection'][n - 1] + (count === 1 ? '' : 's');
        button.setAttribute('aria-description', button.title);
      });
    }
    update(-1);
    return { update };
  }
  global.GatewayAlchemyApparatus = { mount };
})(window);
