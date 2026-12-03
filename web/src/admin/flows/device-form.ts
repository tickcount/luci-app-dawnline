// What the admin's device flows ask (add a device, new keys), on the portal's
// own form parts (portal/flows/device-form.ts: the kind tiles, the route's
// switch rows) in the admin's voice: the portal speaks to the device's owner
// ("your local network"), the admin sets up someone else's device.

import type { Person, Server } from '../../shared/types';
import { routeRows } from '../../portal/flows/device-form';
import type { Route } from '../../portal/setup';
import { homeOf } from '../../shared/format';

/**
 * What the device sends into the tunnel, as the admin sees it: «Local network access» (the device's own local
 * network stays outside, its home networks excepted) and, for somebody with the home as well as the internet,
 * «Internet through VPN» over it.
 */
export function adminRoute(p: Person, srv: Server | undefined, route: Route, onChange: (r: Route) => void): HTMLElement {
  return routeRows(route, homeOf(p, srv), onChange, _('The device’s local network stays reachable while connected.'));
}
