// The rack is a projection of the recipe. Its buttons use the bench's action
// dispatcher so opening or removing a vial follows the usual editing flow.
(function (global) {
  'use strict';
  let serial = 0;
  function vial(kept) {
    const uid = 'al-vial-' + (++serial) + '-';
    const stopper = kept ? `
      <path d="M36 24L34 9Q50 4 66 9L64 24" fill="#93613b" stroke="#553921"/>
      <path d="M37 12L39 19M46 11V17M58 13V20" stroke="#eac189" stroke-width="2"/>
      <ellipse cx="50" cy="9" rx="16" ry="3" fill="#d1995c" stroke="#f4cd8e"/>
      <rect x="30" y="17" width="40" height="10" rx="4" fill="url(#rack-brass)" stroke="#ffdda0"/>
      <path d="M36 30H64" stroke="#daac64" stroke-width="3"/>` : `
      <rect x="30" y="17" width="40" height="10" rx="4" fill="url(#rack-glass)" stroke="#a1c7d4"/>
      <ellipse cx="50" cy="18" rx="19" ry="4" fill="#142d39" stroke="#b1dce3" stroke-width="2"/>
      <path d="M35 18Q48 13 63 17" stroke="#52939e" stroke-width="2"/>`;
    const seal = kept ? `<g class="al-vial-seal">
      <path d="M65 28L76 48L60 28" stroke="#dfb974" stroke-width="1.8"/>
      <path d="M70 56L66 73L72 69L76 74L79 57" fill="#b67b44" stroke="#ecc277"/>
      <circle cx="76" cy="53" r="11" fill="url(#rack-brass)" stroke="#fed595"/>
      <circle cx="76" cy="53" r="8.5" fill="#213942" stroke="#926639"/>
      <path d="M71 53L74 56L81 49" stroke="#ffe3a7" stroke-width="2.5"/>
    </g>` : '';
    const level = kept ? 60 : 79;
    return `<svg class="al-vial-glass" width="100" height="144" viewBox="0 0 100 144" aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id="rack-glass">
          <stop stop-color="#638f9e"/><stop offset=".12" stop-color="#23414e"/>
          <stop offset=".24" stop-color="#46616c"/><stop offset=".38" stop-color="#1d3543"/>
          <stop offset=".82" stop-color="#1a3141"/><stop offset="1" stop-color="#69949f"/>
        </linearGradient>
        <linearGradient id="rack-brass">
          <stop stop-color="#8c5d36"/><stop offset=".26" stop-color="#fee2a1"/>
          <stop offset=".52" stop-color="#c39457"/><stop offset=".88" stop-color="#92643f"/>
          <stop offset="1" stop-color="#f8cf8c"/>
        </linearGradient>
        <linearGradient id="rack-water" x2="0" y2="1">
          <stop stop-color="var(--al-vial-water)"/><stop offset=".76" stop-color="var(--al-vial-deep)"/>
          <stop offset="1" stop-color="var(--al-vial-water)" stop-opacity=".68"/>
        </linearGradient>
        <linearGradient id="rack-edge">
          <stop stop-color="#b7feff" stop-opacity=".62"/><stop offset=".1" stop-color="#12313f" stop-opacity=".1"/>
          <stop offset=".29" stop-color="#dcffff" stop-opacity=".27"/><stop offset=".5" stop-color="#12313f" stop-opacity=".04"/>
          <stop offset=".86" stop-color="#081a2a" stop-opacity=".44"/><stop offset="1" stop-color="#cffefb" stop-opacity=".55"/>
        </linearGradient>
        <clipPath id="rack-inside"><path d="M26 56H74V120Q74 132 63 132H37Q26 132 26 120Z"/></clipPath>
      </defs>
      <g fill="none" stroke-linecap="round" stroke-linejoin="round">
        <ellipse cx="50" cy="136" rx="38" ry="5" fill="#071a23" opacity=".7"/>
        <path d="M35 22V37C35 44 22 44 22 57V121Q22 136 36 136H64Q78 136 78 121V57C78 44 65 44 65 37V22Z" fill="url(#rack-glass)" stroke="#a7ced6" stroke-width="1.7"/>
        <g clip-path="url(#rack-inside)">
          <g transform="translate(0 ${level})">
            <g class="al-vial-liquid">
              <path d="M18 0Q33 -6 50 0T82 0V${134-level}H18Z" fill="url(#rack-water)"/>
              <path d="M18 0Q33 -6 50 0T82 0" stroke="#eafffa" opacity=".84" stroke-width="1.5"/>
            </g>
          </g>
          <path d="M26 56H74V132H26Z" fill="url(#rack-edge)"/>
          <g class="al-vial-bubbles" stroke="#e4fff8" opacity=".83">
            <circle cx="41" cy="101" r="3.7"/><circle cx="55" cy="99" r="2.4"/><circle cx="48" cy="120" r="1.8"/>
            <circle cx="59" cy="116" r="3"/><circle cx="36" cy="114" r="1.6"/>
          </g>
        </g>
        <path d="M35 34H65M25 55Q47 50 75 55" stroke="#bfede8" opacity=".37"/>
        <path d="M61 32V39C61 46 72 45 72 55M72 103V120Q72 127 64 128" stroke="#f1ffff" stroke-width="1.7" opacity=".45"/>
        <path d="M40 29V38C40 46 29 45 29 58V94M29 102V112" stroke="#e0ffff" stroke-width="3" opacity=".72"/>
        <path d="M62 55H72M67 62H72M67 69H72M62 76H72M67 83H72M67 90H72M62 97H72" stroke="#dbf6ee" opacity=".75"/>
        <path d="M32 127Q34 130 43 130" stroke="#d7fffa" stroke-width="2"/>
        <path d="M21 109H79V116H21Z" fill="url(#rack-brass)" stroke="#f1d49c"/>
        <path d="M23 113H77" stroke="#604627"/>
        <path d="M42 112L50 105L58 112L50 119Z" stroke="#efd195" fill="#172c39"/>
        <path d="M47 112L50 109L53 112L50 115Z" fill="var(--al-vial-water)"/>
        ${stopper}${seal}
      </g>
    </svg>`.replaceAll('rack-', uid);
  }

  function render(host, items) {
    const doc = host.ownerDocument;
    const rack = doc.createElement('div');
    rack.className = 'al-vial-rack';
    rack.setAttribute('role', 'list');
    rack.setAttribute('aria-label', 'Collection vials');
    function append(parent, tag, cls, text) {
      const node = doc.createElement(tag);
      node.className = cls;
      if (text) node.textContent = text;
      parent.append(node);
      return node;
    }
    for (const item of items) {
      const {label, detail, route, kept, paused, action, remove} = item;
      const slot = append(rack, 'div', 'al-vial-slot');
      slot.setAttribute('role', 'listitem');
      slot.classList.toggle('is-kept', !!kept);
      slot.classList.toggle('is-paused', !!paused);
      const button = append(slot, 'button', 'al-vial-open');
      button.type = 'button';
      button.dataset.alAction = action;
      button.title = [kept ? 'Edit collection' : 'Choose how to collect', label, route, detail].filter(Boolean).join(' · ');
      const art = append(button, 'span', 'al-vial-art');
      art.innerHTML = vial(kept);
      append(button, 'span', 'al-vial-name', label);
      append(button, 'span', 'al-vial-status', paused ? (kept ? 'Kept · Paused' : 'Paused') : kept ? 'Kept' : 'Ready to collect');
      if (detail) append(button, 'span', 'al-vial-detail', detail);
      if (route && route !== label && route !== detail) append(button, 'span', 'al-vial-route', route);
      if (remove) {
        const cross = append(slot, 'button', 'al-vial-remove', '×');
        cross.type = 'button';
        cross.dataset.alAction = remove;
        cross.title = 'Remove ' + label + ' from collections';
        cross.setAttribute('aria-label', cross.title);
      }
    }
    if (!items.length) {
      const empty = append(rack, 'div', 'al-vial-empty');
      empty.setAttribute('role', 'listitem');
      empty.innerHTML = vial(false);
      append(empty, 'span', 'al-vial-name', 'No results to collect yet');
      append(empty, 'span', 'al-vial-detail', 'Choose a field in Extract to bring it here.');
    }
    host.replaceChildren(rack);
  }
  global.GatewayAlchemyRack = { render, vial };
})(window);
