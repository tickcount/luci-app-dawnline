// What a device is and how it connects, as Add a device and Reconnect ask it:
// the kinds as four tiles (phones and tablets are one choice, the same apps and
// the same smaller packets) and LAN Bypass, the whole row a switch.

import type { Kind } from '../../shared/types';
import { netsLabel, pickLabel, pickOf, type KindPick } from '../../shared/format';
import { fmt } from '../../shared/i18n';
import { h } from '../dom';
import { glass } from '../ui/glass';
import type { Route } from '../setup';
import { swRow } from '../ui/swrow';
import { foldRow } from '../ui/fold';

export const UA = navigator.userAgent;
export const IPAD = /iPad/.test(UA) || (/Macintosh/.test(UA) && navigator.maxTouchPoints > 1);

/** Best guess at the kind of device this page is open on (the browser never tells). */
export function guessKind(): Kind {
  if (IPAD || /Tablet/i.test(UA) || (/Android/.test(UA) && !/Mobile/.test(UA))) return 'tablet';
  if (/Android|iPhone|Mobile/i.test(UA)) return 'phone';
  return 'computer';
}

/** The kind a pick keeps: Mobile is a tablet when this page is open on one, or when the device was one already (`was`). */
export function kindOf(p: KindPick, was?: Kind): Kind {
  if (was && pickOf(was) === p) return was;
  return p !== 'mobile' ? p : guessKind() === 'tablet' ? 'tablet' : 'phone';
}

export interface KindTiles {
  el: HTMLElement;
  /** Ring this one (the ring does not travel between tiles: the picked tile rings itself where it stands). */
  set(k: KindPick): void;
}

/** The kinds a router takes, as tiles; `onPick` on a tap, after the ring moved. */
export function kindTiles(picks: KindPick[], onPick: (k: KindPick) => void): KindTiles {
  const el = h('div', { class: 'kinds', role: 'radiogroup', 'aria-label': _('What is it?') });
  el.style.setProperty('--n', String(picks.length));
  const set = (k: KindPick) =>
    tiles.forEach((t, i) => {
      const on = picks[i] === k;
      t.classList.toggle('on', on);
      t.setAttribute('aria-checked', String(on));
    });
  const tiles = picks.map((k) => {
    const t = h(
      'button',
      {
        type: 'button',
        class: 'kind',
        role: 'radio',
        'aria-label': pickLabel(k),
        onclick: () => {
          set(k);
          onPick(k);
        },
      },
      h('span', { class: 'kind-tile' }, glass(k, 'blue')),
      h('span', { class: 'kind-lbl' }, pickLabel(k)),
    );
    el.appendChild(t);
    return t;
  });
  return { el, set };
}

/**
 * The route as two switch rows, for somebody who has the home as well as the internet (`home`: their home
 * networks): «Internet through VPN» (on unless the device was set up to send the home alone), and under it
 * «Local network access» (the device's own local network kept outside the tunnel). With the first off the
 * internet and the local network are both outside already, so the second has nothing to say: it folds away and
 * comes back as it was. For anybody else there is «Local network access» alone. `lanSub` is its line in another
 * voice.
 */
export function routeRows(route: Route, home: string[], onChange: (r: Route) => void, lanSub?: string): HTMLElement {
  let bypass = route !== 'all';
  let exit = route !== 'home';
  const tell = () => onChange(!exit ? 'home' : bypass ? 'local' : 'all');
  const lan = lanSwitch(
    bypass,
    home,
    (on) => {
      bypass = on;
      tell();
    },
    lanSub,
  );
  if (!home.length) return lan;
  // The row folds inside a box of its own: a row has padding, and a thing with padding cannot be folded to
  // nothing by its height (it stops at its padding and snaps the rest), so the box is what opens and shuts,
  // and the row in it keeps its shape and goes under the box's edge (as Add a device's router block does).
  // The row unfolds a line of its own, so the box folds by its row's share, not to a height (ui/fold.ts foldRow).
  const box = h('div', { class: 'route-fold', hidden: !exit }, h('div', { class: 'fold-in' }, lan));
  const node = swRow({
    glass: glass('globe', 'blue'),
    title: _('Internet through VPN'),
    sub: _('Off: the internet goes directly.'),
    on: exit,
    onChange: (on) => {
      exit = on;
      foldRow(box, on, 10);
      tell();
    },
  }).el;
  return h('div', { class: 'step-box route-rows' }, node, box);
}

/**
 * «Local network access» (the option the settings and the API call `lan_bypass`), the whole row the switch,
 * built as it is (`on`) before it is on the page: nothing slides. With home access the home networks still go
 * into the tunnel: a local network on the same addresses is out of reach, and the row says so while it is on.
 */
function lanSwitch(on: boolean, home: string[], onChange: (on: boolean) => void, sub?: string): HTMLElement {
  return swRow({
    glass: glass('lan', 'blue'),
    title: _('Local network access'),
    sub: sub ?? _('Your local network stays reachable while connected.'),
    on,
    note: home.length ? fmt(_('Except %s: those addresses lead to this server’s network.'), netsLabel(home)) : null,
    onChange,
  }).el;
}
