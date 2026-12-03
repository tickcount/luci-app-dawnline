// Who sees whom on a server (kit: «visibility groups»). The rule is one of three and reads as a segmented track with
// the picked rule's meaning in one line under it; under «Everyone» the rule is drawn with the server's own people:
// those whose devices reach each other as faces on one tile, and people with internet only as a quiet line, since
// they see nobody. So the page shows who a change would touch before it is made. Circles are gone: a server whose
// settings still hold some says once whom that touched, and takes them out of the settings at a press.

import type { Circle, MeshMode, Person } from '../../shared/types';
import { h } from '../../portal/dom';
import { fmt, num, plural } from '../../shared/i18n';
import { face } from '../ui/face';
import { ic } from '../ui/icons';
import { tabs } from '../ui/tabs';
import { tip } from '../../portal/ui/tip';

export interface Visibility {
  mode: MeshMode;
  /** Picked and waiting for «Apply» (null: nothing waits). */
  next: MeshMode | null;
  people: Person[];
  /** The circles the settings still hold from before they went: they decide nothing. */
  circles: Circle[];
  write: boolean;
  pick(m: MeshMode): void;
  /** Take those circles out of the settings. */
  forget(): void;
}

const FACES = 7;
const label = (m: MeshMode) => ({ off: _('Nobody'), own: _('Their own', 'devices see each other'), all: _('Everyone') })[m];
const meaning = (m: MeshMode) =>
  ({
    off: _('Devices never reach each other: neither other people’s, nor a person’s own.'),
    all: _('Devices of everyone with home access reach each other, as devices at home do.'),
    own: _('Each person’s devices reach each other, and nobody else’s.'),
  })[m];

/** People as overlapping faces, «+N» past seven; each face names its person. */
function faces(people: Person[]): HTMLElement {
  const shown = people.slice(0, FACES);
  const el = h(
    'span',
    { class: 'kt-vis-faces' },
    ...shown.map((p) => {
      const f = face(p.name, p.online > 0 ? 'ok' : '');
      f.removeAttribute('aria-hidden');
      f.setAttribute('aria-label', p.name);
      tip(f, () => p.name);
      return f;
    }),
    people.length > FACES ? h('span', { class: 'pav kt-face more num' }, `+${people.length - FACES}`) : null,
  );
  return el;
}

const count = (n: number) => plural(n, '%s person', '%s people');

export function visibility(o: Visibility): HTMLElement {
  const shown = o.next ?? o.mode;
  const home = o.people.filter((p) => p.access !== 'internet');
  const net = o.people.filter((p) => p.access === 'internet');
  const track = tabs<MeshMode>(
    (['off', 'own', 'all'] as const).map((m) => ({ id: m, label: label(m) })),
    shown,
    (m) => o.pick(m),
    { cls: 'kt-vis-track', label: _('Devices see each other'), keep: 'visibility' },
  );
  if (!o.write) track.el.setAttribute('aria-disabled', 'true');
  const group = (head: (Node | string | null)[], who: Person[], empty: string) =>
    h(
      'div',
      { class: 'kt-vis-g' },
      h('div', { class: 'kt-vis-h' }, ...head, h('span', { class: 'kt-vis-n num' }, num(who.length))),
      who.length ? faces(who) : h('span', { class: 'kt-vis-none' }, empty),
    );
  const body = shown === 'all' ? [group([h('b', {}, _('See each other'))], home, _('nobody has home access yet'))] : [];
  // who an update took something from: people who shared a circle while the server keeps each to their own
  const mates = o.circles.flatMap((c) => {
    const m = home.filter((p) => p.circle === c.id);
    return m.length > 1 ? m : [];
  });
  const gone =
    o.mode === 'own' && shown === 'own' && mates.length
      ? h(
          'div',
          { class: 'kt-vis-q' },
          h('span', {}, fmt(_('Circles are gone. %s who shared a circle now reach only their own devices.'), count(mates.length))),
          faces(mates),
          o.write
            ? h(
                'button',
                { type: 'button', class: 'knob kt-vis-edit', 'aria-label': _('Remove the old circles'), onclick: () => o.forget() },
                ic('trash'),
              )
            : null,
        )
      : null;
  return h(
    'div',
    { class: 'kt-vis' },
    track.el,
    h(
      'p',
      { class: `kt-vis-say${o.next ? ' warn-t' : ''}` },
      o.next ? `${fmt(_('Not applied yet. Now: %s'), label(o.mode))} ` : null,
      meaning(shown),
    ),
    body.length ? h('div', { class: 'kt-vis-grid' }, ...body) : null,
    gone,
    net.length && shown !== 'off'
      ? h('p', { class: 'kt-vis-foot' }, fmt(_('%s with internet only see nobody under any rule.'), count(net.length)))
      : null,
  );
}
