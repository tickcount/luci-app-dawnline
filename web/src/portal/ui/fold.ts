// A block of a form opens or folds away, as a line of the portal's add form does (portal
// flows/device-form.ts foldLine, with the gap under the block): height, opacity and blur on SMOOTH, from how it shows
// now, so a second pick half-way goes on from there. What is under it travels with its edge.

import { SMOOTH, play } from '../motion';

/**
 * The same for what stands in a row or a column that puts a gap between its pieces (a line under a switch's
 * title, a block of the set-up's connection): the gap is not the piece's own margin, so the piece takes it back
 * as it folds (a margin of minus `gap` over it) and gives it again as it opens. Flicked half-way, it goes on
 * from where it is: it never snaps.
 */
export function foldIn(el: HTMLElement, open: boolean, gap: number) {
  const cs = getComputedStyle(el);
  const from = el.hidden
    ? { h: 0, o: 0, b: 4, m: -gap }
    : {
        h: el.getBoundingClientRect().height,
        o: +cs.opacity,
        b: +(cs.filter.match(/blur\(([\d.]+)px\)/)?.[1] ?? 0),
        m: parseFloat(cs.marginTop) || 0,
      };
  el.getAnimations().forEach((a) => a.cancel());
  el.hidden = false;
  el.style.overflow = 'hidden';
  const to = open ? { h: el.scrollHeight, o: 1, b: 0, m: 0 } : { h: 0, o: 0, b: 4, m: -gap };
  const frame = (v: typeof from) => ({ height: `${v.h}px`, opacity: v.o, filter: v.b ? `blur(${v.b}px)` : 'none', marginTop: `${v.m}px` });
  const a = play(el, [frame(from), frame(to)], { duration: SMOOTH.duration, easing: SMOOTH.easing, fill: 'forwards' });
  a.onfinish = () => {
    el.hidden = !open;
    el.style.overflow = '';
    a.cancel();
  };
}

/**
 * The same for a box whose inside may change height while it folds (a switch row in it that unfolds a line of its
 * own): a height measured at the start would be the wrong one at the end, and the box would jump to the right one.
 * So the box is a grid of one row (`.route-fold`) and what runs is the row's share, 0fr to 1fr: at every frame the
 * box is that share of what it holds now. It holds one plain box (`.fold-in`, no padding: it shrinks to nothing).
 */
export function foldRow(el: HTMLElement, open: boolean, gap: number) {
  const inner = el.firstElementChild as HTMLElement;
  const cs = getComputedStyle(el);
  const full = el.hidden ? 0 : inner.scrollHeight;
  const from = el.hidden
    ? { f: 0, o: 0, b: 4, m: -gap }
    : {
        f: full ? Math.min(1, inner.getBoundingClientRect().height / full) : 1,
        o: +cs.opacity,
        b: +(cs.filter.match(/blur\(([\d.]+)px\)/)?.[1] ?? 0),
        m: parseFloat(cs.marginTop) || 0,
      };
  el.getAnimations().forEach((a) => a.cancel());
  el.hidden = false;
  inner.style.overflow = 'hidden';
  const to = open ? { f: 1, o: 1, b: 0, m: 0 } : { f: 0, o: 0, b: 4, m: -gap };
  const frame = (v: typeof from) => ({
    gridTemplateRows: `${v.f}fr`,
    opacity: v.o,
    filter: v.b ? `blur(${v.b}px)` : 'none',
    marginTop: `${v.m}px`,
  });
  const a = play(el, [frame(from), frame(to)], { duration: SMOOTH.duration, easing: SMOOTH.easing, fill: 'forwards' });
  a.onfinish = () => {
    el.hidden = !open;
    inner.style.overflow = '';
    a.cancel();
  };
}

export function fold(el: HTMLElement, open: boolean, gap = 12) {
  const cs = getComputedStyle(el);
  const from = el.hidden
    ? { h: 0, o: 0, b: 4, m: 0 }
    : {
        h: el.getBoundingClientRect().height,
        o: +cs.opacity,
        b: +(cs.filter.match(/blur\(([\d.]+)px\)/)?.[1] ?? 0),
        m: parseFloat(cs.marginBottom) || 0,
      };
  el.getAnimations().forEach((a) => a.cancel());
  el.hidden = false;
  el.style.overflow = 'hidden';
  const to = open ? { h: el.scrollHeight, o: 1, b: 0, m: gap } : { h: 0, o: 0, b: 4, m: 0 };
  const frame = (v: typeof from) => ({
    height: `${v.h}px`,
    opacity: v.o,
    filter: v.b ? `blur(${v.b}px)` : 'none',
    marginBottom: `${v.m}px`,
  });
  const a = play(el, [frame(from), frame(to)], { duration: SMOOTH.duration, easing: SMOOTH.easing, fill: 'forwards' });
  a.onfinish = () => {
    el.hidden = !open;
    el.style.overflow = '';
    a.cancel();
  };
}
