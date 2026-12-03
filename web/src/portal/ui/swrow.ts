// A row that is a switch: a glass icon, a title with a line under it, and the
// switch at its end; the whole row is the button. Built as it stands (on or
// off) before it is on the page, so nothing slides in; a press toggles it
// where it is, so its knob and its icon move by their own transitions. The line
// under the title says what the option does and never changes; what the row
// adds while it is on (what it leaves out, what it costs) is a second line that
// folds in under it, so the row grows and what is under it travels with its edge.

import { h } from '../dom';
import { foldIn } from './fold';

export interface SwRowOpts {
  glass: Element;
  title: string;
  /** The line under the title: what the option does, the same on and off. */
  sub: string;
  on: boolean;
  /** A line that stands under the first only while the row is on; none: the row is one height either way. */
  note?: string | null;
  /** After a press, with the new state. */
  onChange(on: boolean): void;
}

export interface SwRow {
  el: HTMLButtonElement;
  on(): boolean;
}

export function swRow(o: SwRowOpts): SwRow {
  let on = o.on;
  const note = o.note ? h('span', { class: 'sw-sub sw-note', hidden: !on }, o.note) : null;
  const el = h(
    'button',
    {
      type: 'button',
      class: on ? 'swrow on' : 'swrow',
      role: 'switch',
      'aria-checked': String(on),
      onclick: () => {
        on = !on;
        el.classList.toggle('on', on);
        el.setAttribute('aria-checked', String(on));
        // the 1 px between the lines goes with it (controls.css .sw-t)
        if (note) foldIn(note, on, 1);
        o.onChange(on);
      },
    },
    o.glass,
    h('span', { class: 'sw-t' }, h('b', {}, o.title), h('span', { class: 'sw-sub' }, o.sub), note),
    h('span', { class: 'sw', 'aria-hidden': 'true' }),
  ) as HTMLButtonElement;
  return { el, on: () => on };
}
