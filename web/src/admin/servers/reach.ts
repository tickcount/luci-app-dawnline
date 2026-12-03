// Whether a person's devices can be reached at home at all (the mesh and home devices). Who reaches what on a
// server is the router's to say (backend access.Summary, in the interfaces answer): the pages say it in its
// words and keep no rule of their own. This one line is what the ⟳N marks still count with. Pure: no DOM.

import type { Person } from '../../shared/types';

/**
 * People whose devices can be reached at home (the mesh and home devices): part of home, not held to single
 * addresses. Where the settings say how much of the home outright (`home`): the whole of it, or at least one
 * picked network; before that: home access, with no home services for somebody with the home alone.
 */
export const homeAccess = (p: Person): boolean =>
  p.access === 'internet'
    ? false
    : p.home === 'places'
      ? !!p.home_nets?.length
      : p.home === 'all' || p.access === 'both' || !p.services?.length;

/**
 * The home services that count for somebody: theirs, unless they have the internet too in settings from before
 * the form that can say «the internet and these addresses» (there the services are leftovers of when they had
 * the home alone, and the whole home is what they reach).
 */
export const pickedServices = (p: Person): string[] => (p.access === 'lan' || p.home === 'places' ? (p.services ?? []) : []);

/**
 * What a change of what somebody reaches adds to its patch, so that it is written in the form that can say it.
 * `before` is the person as the router has them, `after` as the change leaves them. Home services are all of the
 * home for whoever has them picked (no network beside them), with the internet or without it; the old form can
 * say that only for the home alone, so with the internet it goes in the form that says the home outright, and
 * somebody already in that form stays in it. Nothing for anybody else: they are written as always.
 */
export function homeForm(before: Person, after: Person): { home?: 'all' | 'places'; home_nets?: string[] } {
  if (after.access === 'internet') return {};
  // leftovers beside the internet are not a pick: only what the change itself picked, or what counted before
  const hosts = !!after.services?.length && (after.services !== before.services || pickedServices(before).length > 0);
  if (hosts && (after.access === 'both' || before.home)) return { home: 'places', home_nets: [] };
  if (!before.home || hosts) return {};
  return { home: after.home_nets?.length ? 'places' : 'all' };
}
