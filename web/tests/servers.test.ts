import { describe, expect, it } from 'vitest';
import { issued, lastChange, meshRewrites, refetch, refetchAny, rollout, rolloutItems } from '../src/admin/servers/rollout';
import { fieldsPatch, netPatch, refetchOf, stage, stagedOf, summary, unstage, type Staged } from '../src/admin/servers/pending';
import { stageChecks, stageOf, stageStates, wanMoved } from '../src/admin/servers/path';
import { homeAccess, homeForm, pickedServices } from '../src/admin/servers/reach';
import { paramCount, paramGroups, paramsConf } from '../src/admin/servers/params';
import { fixLabel } from '../src/admin/servers/fixes';
import type { ServiceLogEntry } from '../src/admin/api';
import type { Device, HealthCheck, Person, Server } from '../src/shared/types';

const NOW = Date.UTC(2026, 10, 8, 9, 40) / 1000;

const dev = (o: Partial<Device> = {}): Device =>
  ({
    id: 'd1',
    name: 'Phone',
    kind: 'phone',
    disabled: false,
    online: false,
    handshake: NOW - 3600,
    config_stale: false,
    config_issued: NOW - 7200,
    lan_bypass: false,
    config_broken: false,
    routes_listed: false,
    mtu: 0,
    keepalive: null,
    ...o,
  }) as Device;
const person = (o: Partial<Person> = {}): Person =>
  ({
    id: 'p1',
    name: 'Lena',
    server: 's1',
    access: 'internet',
    state: 'active',
    services: [],
    home_nets: [],
    devices: [dev()],
    ...o,
  }) as Person;
const server = (o: Partial<Server> = {}): Server =>
  ({ id: 's1', name: 'Home', enabled: true, up: true, endpoint: 'vpn.example.com', lan_like: false, mesh: 'off', ...o }) as Server;

describe('rollout', () => {
  const people = [
    person({
      id: 'a',
      devices: [dev({ id: 'a1', config_stale: true }), dev({ id: 'a2' }), dev({ id: 'a3', disabled: true, config_stale: true })],
    }),
    // never given one: not counted; given one before the router kept the time (stale or a handshake): counted
    person({
      id: 'b',
      devices: [dev({ id: 'b1', config_issued: 0, handshake: 0 }), dev({ id: 'b2', config_issued: 0, config_stale: true, handshake: 0 })],
    }),
    // paused and ended people fetch nothing until they are back
    person({ id: 'c', state: 'paused', devices: [dev({ id: 'c1', config_stale: true })] }),
    person({ id: 'd', server: 's2', devices: [dev({ id: 'd1', config_stale: true })] }),
  ];

  it('counts the devices that hold a configuration, of people the tunnel carries', () => {
    expect(rolloutItems(people, 's1').map((x) => x.d.id)).toEqual(['a1', 'a2', 'b2']);
    expect(rollout(people, 's1')).toEqual({ done: 1, of: 3 });
    expect(rollout([person()], 's1')).toBeNull();
  });

  it('knows a device that was given one', () => {
    expect(issued(dev())).toBe(true);
    expect(issued(dev({ config_issued: 0, handshake: 0 }))).toBe(false);
    expect(issued(dev({ config_issued: 0, handshake: 0, config_stale: true }))).toBe(true);
    expect(issued(dev({ config_issued: 0 }))).toBe(true);
  });
});

describe('refetch (⟳N)', () => {
  const people = [
    person({
      id: 'i',
      access: 'internet',
      devices: [
        dev({ id: 'i1', mtu: 1400, feeds: ['keepalive', 'dns'] }),
        dev({ id: 'i2', keepalive: 30, lan_bypass: true, routes_listed: true, feeds: ['mtu', 'dns'] }),
      ],
    }),
    person({
      id: 'l',
      access: 'lan',
      devices: [
        dev({ id: 'l1', feeds: ['mtu', 'keepalive', 'routes', 'home'] }),
        dev({ id: 'l2', handshake: 0, config_issued: 0, feeds: ['mtu', 'keepalive', 'routes', 'home'] }),
      ],
    }),
    person({
      id: 'b',
      access: 'both',
      home_nets: ['br-lan'],
      devices: [
        dev({ id: 'b1', lan_bypass: true, routes_listed: true, feeds: ['mtu', 'keepalive', 'dns', 'routes'] }),
        dev({ id: 'b2', feeds: ['mtu', 'keepalive', 'dns'] }),
      ],
    }),
    person({ id: 'p', state: 'expired', devices: [dev({ id: 'p1', feeds: ['mtu', 'keepalive', 'dns'] })] }),
  ];

  // Which settings a device's configuration says is the router's answer (`feeds`: backend handout.Feeds, found by
  // trying each one on the device): here the devices carry it as a router would give it, and only the counting is held.
  it('counts what a change rewrites, by what the router says each configuration holds', () => {
    expect(refetch(people, 's1', 'all')).toEqual({ n: 6, paused: 1, fresh: 1, people: 4 });
    expect(refetch(people, 's1', 'mtu').n).toBe(5);
    expect(refetch(people, 's1', 'keepalive').n).toBe(5);
    expect(refetch(people, 's1', 'dns').n).toBe(5);
    expect(refetch(people, 's1', 'routes').n).toBe(2);
    expect(refetch(people, 's1', 'home').n).toBe(1);
  });
  it('counts nothing a configuration might say before the router has answered', () => {
    const unknown = [person({ devices: [dev({ id: 'x' })] })];
    expect(refetch(unknown, 's1', 'mtu').n).toBe(0);
    expect(refetch(unknown, 's1', 'all').n).toBe(1);
  });

  it('rewrites routes only between apart and together', () => {
    expect(meshRewrites('off', 'all')).toBe(true);
    expect(meshRewrites('own', 'off')).toBe(true);
    expect(meshRewrites('all', 'own')).toBe(false);
    // a router with a network behind it: who reaches it is in their configurations
    expect(meshRewrites('all', 'own', true)).toBe(true);
    expect(meshRewrites('own', 'own', true)).toBe(false);
  });
});

describe('pending changes', () => {
  const people = [
    person({
      id: 'i',
      access: 'internet',
      devices: [
        dev({ id: 'i1', mtu: 1400, feeds: ['keepalive', 'dns'] }),
        dev({ id: 'i2', keepalive: 30, lan_bypass: true, routes_listed: true, feeds: ['mtu', 'dns'] }),
      ],
    }),
    person({
      id: 'l',
      access: 'lan',
      devices: [
        dev({ id: 'l1', feeds: ['mtu', 'keepalive', 'routes', 'home'] }),
        dev({ id: 'l2', handshake: 0, config_issued: 0, feeds: ['mtu', 'keepalive', 'routes', 'home'] }),
      ],
    }),
    person({
      id: 'b',
      access: 'both',
      home_nets: ['br-lan'],
      devices: [
        dev({ id: 'b1', lan_bypass: true, routes_listed: true, feeds: ['mtu', 'keepalive', 'dns', 'routes'] }),
        dev({ id: 'b2', feeds: ['mtu', 'keepalive', 'dns'] }),
      ],
    }),
    person({ id: 'p', state: 'expired', devices: [dev({ id: 'p1', feeds: ['mtu', 'keepalive', 'dns'] })] }),
  ];
  const mtu: Staged = { kind: 'mtu', label: 'MTU: 1380', value: '1380', values: { mtu: '1380' } };
  const port: Staged = { kind: 'port', label: 'UDP port: 443', value: '443', values: { port: '443' } };
  const dns: Staged = { kind: 'dns', label: 'DNS: 1.1.1.1', value: '1.1.1.1', values: { dns: '1.1.1.1' } };

  it('counts a device once whatever number of changes rewrite it', () => {
    // MTU leaves out i1 (its own MTU), DNS leaves out the Home-only l1: together everyone but nobody twice
    expect(refetchAny(people, 's1', ['mtu']).n).toBe(5);
    expect(refetchAny(people, 's1', ['dns']).n).toBe(5);
    expect(refetchAny(people, 's1', ['mtu', 'dns'])).toEqual({ n: 6, paused: 1, fresh: 1, people: 4 });
    expect(refetchAny(people, 's1', [])).toEqual({ n: 0, paused: 0, fresh: 0, people: 0 });
    expect(refetchOf('mtu', 's1', people)).toBe(5);
    expect(refetchOf('mesh', 's1', people)).toBe(2);
    expect(refetchOf('port', 's2', people)).toBe(0);
  });

  it('keeps one staged change a kind, the later one in the place of the earlier', () => {
    let list = stage(stage(stage([], mtu), port), dns);
    expect(list.map((x) => x.kind)).toEqual(['mtu', 'port', 'dns']);
    list = stage(list, { ...mtu, value: '1300', label: 'MTU: 1300', values: { mtu: '1300' } });
    expect(list.map((x) => x.label)).toEqual(['MTU: 1300', 'UDP port: 443', 'DNS: 1.1.1.1']);
    expect(stagedOf(list, 'mtu')?.value).toBe('1300');
    expect(unstage(list, 'port').map((x) => x.kind)).toEqual(['mtu', 'dns']);
    expect(stagedOf(unstage(list, 'port'), 'port')).toBeUndefined();
  });

  it('holds a disguise and its new values as one, and the home networks choice as one', () => {
    let list = stage([], { kind: 'disguise', label: 'Disguise: Maximum', value: 'Maximum', preset: 'max' });
    list = stage(list, { kind: 'renew', label: 'New disguise values', value: 'Balanced', preset: 'balanced' });
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({ kind: 'renew', preset: 'balanced' });
    expect(stagedOf(list, 'disguise')?.kind).toBe('renew');
    list = stage(list, { kind: 'home', label: 'Home networks', value: 'guest', net: { lan_devices: ['br-lan', 'guest'] } });
    // the section hands in the whole choice that differs from the server's: a later one replaces the earlier
    list = stage(list, { kind: 'home', label: 'Home networks', value: 'Off', net: { lan_devices: ['br-lan', 'guest'], auto_lan: false } });
    expect(stagedOf(list, 'home')?.net).toEqual({ lan_devices: ['br-lan', 'guest'], auto_lan: false });
    list = stage(list, { kind: 'home', label: 'Home networks', value: 'On', net: { lan_devices: ['br-lan', 'guest'] } });
    expect(stagedOf(list, 'home')?.net).toEqual({ lan_devices: ['br-lan', 'guest'] });
    expect(list).toHaveLength(2);
  });

  it('holds who sees whom as one whichever way it changes, and what reaches no device counts none', () => {
    let list = stage([], { kind: 'mesh', label: 'Devices see each other: Everyone', value: 'Everyone', values: { mesh: 'all' } });
    list = stage(list, { kind: 'rule', label: 'Devices see each other: Their own', value: 'Their own', values: { mesh: 'own' } });
    expect(list).toHaveLength(1);
    expect(stagedOf(list, 'mesh')?.kind).toBe('rule');
    expect(refetchOf('rule', 's1', people)).toBe(0);
    expect(refetchOf('route', 's1', people)).toBe(0);
    expect(refetchOf('wan', 's1', people)).toBe(0);
    const route: Staged = {
      kind: 'route',
      label: 'Internet traffic: Like a home device',
      value: 'Like a home device',
      net: { lan_like: true },
    };
    expect(summary([route], people, 's1')).toMatchObject({ changes: 1, breaks: false, refetch: { n: 0, fresh: 0 } });
    expect(summary([route, mtu], people, 's1')).toMatchObject({ changes: 2, refetch: { n: 5 } });
  });

  it('makes one server_interfaces patch of every staged part of that choice', () => {
    expect(netPatch([mtu])).toBeNull();
    expect(
      netPatch([
        { kind: 'route', label: '', value: '', net: { lan_like: true } },
        { kind: 'wan', label: '', value: '', net: { auto_wan: false, wan_device: 'pppoe-wan' } },
        { kind: 'home', label: '', value: '', net: { lan_devices: ['br-lan'] } },
        mtu,
      ]),
    ).toEqual({ lan_like: true, auto_wan: false, wan_device: 'pppoe-wan', lan_devices: ['br-lan'] });
  });

  it('makes one server_update patch of every staged field', () => {
    expect(fieldsPatch([])).toBeNull();
    expect(fieldsPatch([{ kind: 'disguise', label: '', value: '', preset: 'max' }])).toBeNull();
    expect(fieldsPatch([mtu, port, dns, { kind: 'disguise', label: '', value: '', preset: 'max' }])).toEqual({
      mtu: '1380',
      port: '443',
      dns: '1.1.1.1',
    });
  });

  it('says what applying them means: how many devices, and whether they stop connecting', () => {
    expect(summary([mtu], people, 's1')).toMatchObject({ changes: 1, breaks: false, refetch: { n: 5 } });
    expect(summary([mtu, dns], people, 's1')).toMatchObject({ changes: 2, breaks: false, refetch: { n: 6, people: 4 } });
    // a port change rewrites everyone's and cuts them off until they fetch
    expect(summary([mtu, port], people, 's1')).toMatchObject({ changes: 2, breaks: true, refetch: { n: 6, paused: 1, fresh: 1 } });
    expect(summary([], people, 's1')).toMatchObject({ changes: 0, breaks: false, refetch: { n: 0 } });
  });
});

describe('lastChange', () => {
  const e = (o: Partial<ServiceLogEntry>): ServiceLogEntry => ({
    ts: NOW,
    src: 'dawnline',
    level: 'info',
    msg: 'changed',
    by: 'admin',
    kind: 'server',
    ...o,
  });
  it('finds the newest change of this server, by id or by its old name', () => {
    const log = [
      e({ ts: NOW - 300, who: 'Home', note: 'DNS' }),
      e({ ts: NOW - 100, who: 'Home', note: 'name' }),
      e({ ts: NOW - 200, who: 'Renamed', sid: 's1', note: 'disguise: max' }),
      e({ ts: NOW - 50, who: 'Home', sid: 's2', note: 'MTU' }),
      e({ ts: NOW - 10, who: 'Home', msg: 'turned off' }),
    ];
    expect(lastChange(log, server())).toEqual({ note: 'disguise: max', ts: NOW - 200 });
    expect(lastChange([], server())).toBeNull();
  });
});

describe('the path', () => {
  const ck = (id: string, status: HealthCheck['status']): HealthCheck => ({ id, title: id, status, detail: '', fix: null });

  it('puts each check on its stage', () => {
    expect(stageOf('ep_s1', 's1')).toBe('entry');
    expect(stageOf('reply_s1', 's1')).toBe('entry');
    expect(stageOf('up_s1', 's1')).toBe('tunnel');
    expect(stageOf('up_s_home', 's_home')).toBe('tunnel');
    expect(stageOf('homenet_s1', 's1')).toBe('home');
    expect(stageOf('home_s1', 's1')).toBe('internet');
    expect(stageOf('awg', 's1')).toBe('disguise');
    expect(stageOf('resolver', 's1')).toBe('home');
    // another server's, and the router's own that are no stage
    expect(stageOf('up_s2', 's1')).toBeNull();
    expect(stageOf('portal', 's1')).toBeNull();
  });

  it('colours the stages by their checks and what the status says', () => {
    const failed = stageChecks(
      [ck('up_s1', 'ok'), ck('fw_s1', 'error'), ck('homenet_s1', 'warn'), ck('ep_s2', 'error'), ck('policy', 'skip')],
      's1',
    );
    expect(failed.entry.map((c) => c.id)).toEqual(['fw_s1']);
    expect(failed.internet).toEqual([]);
    const st = { wan: '91.1.2.4', like_home: { active: false, error: 'no route' } };
    expect(stageStates(st, server(), failed)).toEqual({
      devices: 'ok',
      disguise: 'ok',
      entry: 'bad',
      tunnel: 'ok',
      internet: 'ok',
      home: 'warn',
    });
    const down = stageStates(st, server({ up: false, endpoint: '91.1.2.3', lan_like: true }), stageChecks([], 's1'));
    expect([down.tunnel, down.entry, down.internet]).toEqual(['bad', 'warn', 'warn']);
    expect(Object.values(stageStates(st, server({ enabled: false }), failed)).every((s) => s === 'off')).toBe(true);
  });

  it('notices the public address left behind', () => {
    expect(wanMoved({ wan: '91.1.2.4' }, server({ endpoint: '91.1.2.3' }))).toBe(true);
    expect(wanMoved({ wan: '91.1.2.4' }, server({ endpoint: 'vpn.example.com' }))).toBe(false);
    expect(wanMoved({ wan: null }, server({ endpoint: '91.1.2.3' }))).toBe(false);
  });
});

describe('who can be reached at home', () => {
  it('is somebody with home access who is not limited to services', () => {
    expect(homeAccess(person({ access: 'lan', services: ['sv1'] }))).toBe(false);
    expect(homeAccess(person({ access: 'lan' }))).toBe(true);
    // beside the internet, in settings from before the form that can say it, services are leftovers
    expect(homeAccess(person({ access: 'both', services: ['sv1'] }))).toBe(true);
    expect(pickedServices(person({ access: 'both', services: ['sv1'] }))).toEqual([]);
    expect(pickedServices(person({ access: 'lan', services: ['sv1'] }))).toEqual(['sv1']);
  });
  it('where the settings say the home outright: the whole of it, or a picked network', () => {
    expect(homeAccess(person({ access: 'both', home: 'places', services: ['sv1'], home_nets: [] }))).toBe(false);
    expect(pickedServices(person({ access: 'both', home: 'places', services: ['sv1'] }))).toEqual(['sv1']);
    expect(homeAccess(person({ access: 'lan', home: 'places', services: ['sv1'], home_nets: ['br-lan'] }))).toBe(true);
    expect(homeAccess(person({ access: 'both', home: 'all' }))).toBe(true);
    expect(homeAccess(person({ access: 'internet', home: 'places', services: ['sv1'] }))).toBe(false);
  });
});

describe('the form what somebody reaches is written in', () => {
  const both = person({ access: 'both' });
  it('is the old one for everything it can say', () => {
    expect(homeForm(both, { ...both, access: 'lan' })).toEqual({});
    expect(homeForm(both, { ...both, home_nets: ['br-lan'] })).toEqual({});
    const lan = person({ access: 'lan' });
    expect(homeForm(lan, { ...lan, services: ['sv1'] })).toEqual({});
    expect(homeForm(both, { ...both, access: 'internet', services: ['sv1'] })).toEqual({});
  });
  it('says the home outright for the internet with home services: they are all of the home', () => {
    expect(homeForm(both, { ...both, services: ['sv1'] })).toEqual({ home: 'places', home_nets: [] });
    // the internet turned on for somebody who had services with the home alone: the services stay what they reach
    const held = person({ access: 'lan', services: ['sv1'] });
    expect(homeForm(held, { ...held, access: 'both' })).toEqual({ home: 'places', home_nets: [] });
    // leftovers beside the internet are not a pick
    const left = person({ access: 'both', services: ['sv1'] });
    expect(homeForm(left, { ...left, home_nets: ['br-lan'] })).toEqual({});
    expect(homeForm(left, { ...left, services: ['sv1'] })).toEqual({ home: 'places', home_nets: [] });
  });
  it('keeps somebody in it once they are', () => {
    const inForm = person({ access: 'both', home: 'places', services: ['sv1'], home_nets: [] });
    expect(homeForm(inForm, { ...inForm, services: [] })).toEqual({ home: 'all' });
    expect(homeForm(inForm, { ...inForm, access: 'lan' })).toEqual({ home: 'places', home_nets: [] });
    expect(homeForm(inForm, { ...inForm, access: 'internet' })).toEqual({});
    const whole = person({ access: 'both', home: 'all' });
    expect(homeForm(whole, { ...whole, home_nets: ['br-lan'] })).toEqual({ home: 'places' });
    expect(homeForm(whole, { ...whole, services: ['sv1'] })).toEqual({ home: 'places', home_nets: [] });
  });
});

describe('disguise parameters', () => {
  it('groups them and writes them as configuration lines, the key left out', () => {
    const o = { jc: '4', jmin: '40', jmax: '70', s1: '52', h1: '123', i1: '<b 0x85800001>' };
    expect(paramCount(o, true)).toBe(7);
    expect(paramGroups(o, true).map((g) => [g.title, g.items.length])).toEqual([
      ['Junk packets', 3],
      ['Padding', 1],
      ['Packet types', 1],
      ['Signatures', 1],
      ['Protection', 1],
    ]);
    expect(paramsConf(o)).toBe('Jc = 4\nJmin = 40\nJmax = 70\nS1 = 52\nH1 = 123\nI1 = <b 0x85800001>');
  });
});

describe('fixes', () => {
  it('names a fix on its button', () => {
    expect(fixLabel('netrestart')).toBe('Restart network');
    expect(fixLabel('install:awg')).toBe('Install');
    expect(fixLabel('weird')).toBe('Fix');
  });
});
