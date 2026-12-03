// Setting up a device: which app, where it comes from, and whether the page
// is open on the device being set up. Pure: the set-up sheet (flows/) draws it.

import type { Kind } from '../shared/types';
import { fmt } from '../shared/i18n';
import { V2R_WINDOWS } from '../shared/flags';

/** What a device sends into the tunnel: all of it, all but its own local network, or the home alone. */
export type Route = 'all' | 'local' | 'home';

/** The route a device was last set up with, as its sheet offers it again. */
export const routeOf = (d: { lan_bypass: boolean; route?: 'home' }): Route =>
  d.route === 'home' ? 'home' : d.lan_bypass ? 'local' : 'all';

export type Platform = 'ios' | 'android' | 'windows' | 'mac' | 'linux' | 'unknown';
export type AppId = 'vpn' | 'awg' | 'v2r' | 'wg';
/** The server's disguise generation as the portal sees it. */
export type Preset = 'off' | 'balanced' | 'max' | 'legacy';

export const APP_NAME: Record<AppId, string> = { vpn: 'AmneziaVPN', awg: 'AmneziaWG', v2r: 'V2RayTun', wg: 'WireGuard' };

/** The platform the page is open on. iPadOS Safari calls itself a Mac; touch points tell. */
export function platformOf(ua: string, touchPoints = 0): Platform {
  if (/iPhone|iPad|iPod/.test(ua)) return 'ios';
  if (/Macintosh/.test(ua) && touchPoints > 1) return 'ios';
  if (/Android/.test(ua)) return 'android';
  if (/Windows/.test(ua)) return 'windows';
  if (/Mac OS X|Macintosh/.test(ua)) return 'mac';
  if (/CrOS/.test(ua)) return 'unknown';
  if (/Linux|X11/.test(ua)) return 'linux';
  return 'unknown';
}

/** A browser inside another app (Telegram, Instagram…): vpn:// and the share sheet do not work there. */
export const inWebview = (ua: string): boolean => /Telegram|FBAN|FBAV|Instagram|VKClient|Line\//i.test(ua);

/**
 * Is the page open on the device being set up? A router never is; an unknown
 * platform never counts. Something else (a TV, a box, a NAS) counts when the
 * page came from its own set-up link (`here`: it is open there, an Android TV
 * included) or on a computer's system: added from a phone, it is not the
 * phone in hand.
 */
export function sameDevice(kind: Kind, platform: Platform, here = false): boolean {
  if (kind === 'router' || platform === 'unknown') return false;
  if (kind === 'phone' || kind === 'tablet') return platform === 'ios' || platform === 'android';
  if (kind === 'computer') return platform === 'windows' || platform === 'mac' || platform === 'linux';
  return here || platform === 'windows' || platform === 'mac' || platform === 'linux';
}

/**
 * The system whose app a configuration with LAN Bypass is written for (the router's handout.Targets), '' where
 * it is not known. Each app writes "my own local network stays outside" its own way and reads only its own:
 * Apple's and Android's lists differ, and the Windows app blocks the local network for any list that sends
 * a whole address family into the tunnel.
 */
export type Target = 'apple' | 'android' | 'windows' | '';

/**
 * The system of the device being set up, as the page itself can tell it: only when the page is open on that
 * device (sameDevice). null otherwise: an admin's browser, or a phone added from a computer, says nothing of it.
 */
export function ownTarget(kind: Kind, platform: Platform, here = false): Target | null {
  if (!sameDevice(kind, platform, here)) return null;
  if (platform === 'ios' || platform === 'mac') return 'apple';
  return platform === 'android' || platform === 'windows' ? platform : '';
}

/**
 * The system a new configuration is made for: the page's own when it is open on the device; else a phone or a
 * tablet gets the Apple app's list (Android takes it as plain routes, and neither is a Windows computer),
 * anything else the one every system takes.
 */
export const targetFor = (kind: Kind, platform: Platform, here = false): Target =>
  ownTarget(kind, platform, here) ?? (kind === 'phone' || kind === 'tablet' ? 'apple' : '');

/**
 * The system a device's next configuration is made for, when it is set up again: the page's own when it is open
 * on the device; else what its last one was made for, while it is still the same kind of device (the device
 * said so itself once, and a guess from elsewhere must not undo that); else by what it is, as for a new one.
 */
export const targetAgain = (kind: Kind, was: { kind: Kind; target?: Target }, platform: Platform, here = false): Target =>
  ownTarget(kind, platform, here) ?? (kind === was.kind && was.target ? was.target : targetFor(kind, platform, here));

export interface AppChoice {
  id: AppId;
  name: string;
}

/**
 * The apps that connect to a server with this disguise, in the picker's order:
 * the tunnel apps first (AmneziaWG; any WireGuard app without a disguise), then
 * AmneziaVPN and V2RayTun. The sheet opens on the first, AmneziaWG (flows/setup-view.ts).
 * V2RayTun runs AmneziaWG 2.0 (amneziawg-go 0.2.16 on Android, 0.2.18 on
 * Windows), not 3.1: Maximum leaves it out.
 */
export function appsFor(preset: Preset): AppChoice[] {
  const out: AppChoice[] = [{ id: 'awg', name: APP_NAME.awg }];
  if (preset === 'off') out.push({ id: 'wg', name: APP_NAME.wg });
  out.push({ id: 'vpn', name: APP_NAME.vpn });
  if (preset !== 'max') out.push({ id: 'v2r', name: APP_NAME.v2r });
  return out;
}

/**
 * The apps a device can take. A router takes AmneziaWG or WireGuard (its
 * packages, one choice each). Anything else takes WireGuard under AmneziaWG's
 * choice (the same file, code and menus: appName says both). V2RayTun has AmneziaWG in its Android app (phones, tablets,
 * Android TV) and its Windows app, not on iOS, macOS or Linux (`os`: the
 * device's own system where the page is open on it, else null). A phone or
 * something else set up from elsewhere may be on Android; a computer only
 * where the page is open on it under Windows (its link opens it there), and
 * only while Windows is on (`windows`, shared/flags.ts V2R_WINDOWS).
 */
export function appsOn(kind: Kind, apps: AppChoice[], os: Platform | null = null, windows = V2R_WINDOWS): AppChoice[] {
  return apps.filter((a) => {
    if (kind === 'router') return a.id !== 'vpn' && a.id !== 'v2r';
    if (a.id === 'wg') return false;
    if (a.id !== 'v2r') return true;
    if (os === 'android' || (windows && os === 'windows')) return true;
    return os === null && kind !== 'computer';
  });
}

/**
 * An app's name in a sentence: with the disguise off (`wgToo`), AmneziaWG's
 * choice is WireGuard's too ("AmneziaWG or WireGuard"), as their apps take the
 * same file and code through the same menus.
 */
export const appName = (app: AppId, wgToo = false): string =>
  wgToo && app === 'awg' ? fmt(_('%s or %s'), APP_NAME.awg, APP_NAME.wg) : APP_NAME[app];

type Mark = 'appstore' | 'googleplay' | 'windows' | 'apple' | 'linux' | 'openwrt' | 'github' | 'telegram' | 'site';

export interface Store {
  href: string;
  /** The small line and the bold line of the badge. */
  top: string;
  main: string;
  mark: Mark;
  /** A second source shown beside the first: where the store can fail (Android), or the app's own channel. */
  alt?: { href: string; top: string; main: string; mark: Mark; why: string };
}

const GH_CLIENT = 'https://github.com/amnezia-vpn/amnezia-client/releases/latest';
/** AmneziaVPN's Android package: its Google Play page, and the app a key's intent names. */
const AMNEZIA_VPN_ANDROID = 'org.amnezia.vpn';
/** V2RayTun's channel (linked from v2raytun.com): its news and updates, beside its store. */
const v2rChannel = (): NonNullable<Store['alt']> => ({
  href: 'https://t.me/v2raytun',
  top: _('Channel on'),
  main: 'Telegram',
  mark: 'telegram',
  why: _('V2RayTun’s own channel: news and updates of the app.'),
});
const apk = (href: string): NonNullable<Store['alt']> => ({
  href,
  top: _('APK file on'),
  main: 'GitHub',
  mark: 'github',
  why: _('The APK is for phones without Google Play, or where the store hides the app.'),
});

/** Where the app comes from on a platform: the store first, the official GitHub release where no store has it. */
export function storeFor(app: AppId, platform: Platform): Store | null {
  const onAppStore = _('Download on the');
  const onPlay = _('Get it on');
  const onGitHub = _('Official release on GitHub');
  const S: Record<AppId, Partial<Record<Platform, Store>>> = {
    vpn: {
      ios: { href: 'https://apps.apple.com/app/amneziavpn/id1600529900', top: onAppStore, main: 'App Store', mark: 'appstore' },
      android: {
        href: `https://play.google.com/store/apps/details?id=${AMNEZIA_VPN_ANDROID}`,
        top: onPlay,
        main: 'Google Play',
        mark: 'googleplay',
        alt: apk(GH_CLIENT),
      },
      windows: { href: GH_CLIENT, top: onGitHub, main: _('Download for Windows'), mark: 'windows' },
      mac: { href: GH_CLIENT, top: onGitHub, main: _('Download for Mac'), mark: 'apple' },
      linux: { href: GH_CLIENT, top: onGitHub, main: _('Download for Linux'), mark: 'linux' },
    },
    awg: {
      ios: { href: 'https://apps.apple.com/us/app/amneziawg/id6478942365', top: onAppStore, main: 'App Store', mark: 'appstore' },
      android: {
        href: 'https://play.google.com/store/apps/details?id=org.amnezia.awg',
        top: onPlay,
        main: 'Google Play',
        mark: 'googleplay',
        alt: apk('https://github.com/amnezia-vpn/amneziawg-android/releases'),
      },
      windows: {
        href: 'https://github.com/amnezia-vpn/amneziawg-windows-client/releases',
        top: onGitHub,
        main: _('Download for Windows'),
        mark: 'windows',
      },
      mac: {
        href: 'https://apps.apple.com/us/app/amneziawg/id6478942365',
        top: onAppStore,
        main: 'Mac App Store',
        mark: 'appstore',
      },
      linux: { href: 'https://github.com/amnezia-vpn/amneziawg-tools', top: _('On GitHub'), main: 'amneziawg-tools', mark: 'linux' },
    },
    v2r: {
      android: {
        href: 'https://play.google.com/store/apps/details?id=com.v2raytun.android',
        top: onPlay,
        main: 'Google Play',
        mark: 'googleplay',
        // Its site's Android download is this store page too: the channel goes beside it.
        alt: v2rChannel(),
      },
      // The installer the official site (v2raytun.com) links to.
      windows: {
        href: 'https://storage.v2raytun.com/v2RayTun_Setup.exe',
        top: _('Download from'),
        main: 'v2raytun.com',
        mark: 'windows',
        alt: v2rChannel(),
      },
    },
    wg: {
      ios: { href: 'https://apps.apple.com/app/wireguard/id1441195209', top: onAppStore, main: 'App Store', mark: 'appstore' },
      android: {
        href: 'https://play.google.com/store/apps/details?id=com.wireguard.android',
        top: onPlay,
        main: 'Google Play',
        mark: 'googleplay',
      },
      windows: { href: 'https://www.wireguard.com/install/', top: _('Download from'), main: 'wireguard.com', mark: 'windows' },
      mac: { href: 'https://apps.apple.com/app/wireguard/id1451685025', top: onAppStore, main: 'Mac App Store', mark: 'appstore' },
      linux: { href: 'https://www.wireguard.com/install/', top: _('Install from'), main: 'wireguard.com', mark: 'linux' },
    },
  };
  return S[app][platform] ?? null;
}

/** Where a router gets its client: OpenWrt packages. */
export const routerStore = (app: AppId): Store =>
  app === 'wg'
    ? {
        href: 'https://openwrt.org/docs/guide-user/services/vpn/wireguard/start',
        top: _('OpenWrt packages'),
        main: 'wireguard-tools',
        mark: 'openwrt',
      }
    : // One line on a phone: the kernel module goes on top.
      { href: 'https://openwrt.org/packages/start', top: _('OpenWrt packages + kmod'), main: 'amneziawg-tools', mark: 'openwrt' };

/**
 * Does AmneziaVPN here open a `vpn://` link? Only the Android app registers the
 * scheme: on iOS, macOS and Windows the link opens nothing ("the address is
 * invalid"), or another app that claims vpn:// gets the key.
 */
export const opensKeyLinks = (platform: Platform): boolean => platform === 'android';

/**
 * A `vpn://` key as the link that hands it to AmneziaVPN on Android: an intent
 * naming the app, so no other app that claims vpn:// gets the key, and a phone
 * without the app goes to its page in Google Play instead of nowhere.
 */
export const keyIntent = (key: string): string =>
  `intent://${key.replace(/^vpn:\/\//, '')}#Intent;scheme=vpn;package=${AMNEZIA_VPN_ANDROID};end`;

/** The key as a file for the share sheet: AmneziaVPN on iOS imports `.vpn` files (the key as text). */
export const keyFileName = (confName: string): string => `${confName.replace(/\.conf$/i, '')}.vpn`;

/** A path through an app's menus: its items in order. */
const menu = (...items: string[]) => items.join(' → ');

/*
 * Inside the app: where the scanner and the importer are, word for word as
 * each platform's app labels them, in its own Russian when the page is in
 * Russian (every one of these apps has it). Checked against the apps'
 * sources in October 2026: wireguard-apple, wireguard-android and
 * wireguard-windows, their amneziawg forks (the same apps, menus included)
 * and amnezia-client. The context keeps the apps' words apart from the
 * portal's own. AmneziaVPN opens its "Connection" screen from the + in its
 * bottom bar (no label there); the scanner is on it on phones only.
 */
function tunnelMenu(platform: Platform): { file: string; qr?: string } | undefined {
  const menus: Partial<Record<Platform, { file: string; qr?: string }>> = {
    ios: { file: menu('+', _('Create from file or archive', 'WireGuard app')), qr: menu('+', _('Create from QR code', 'WireGuard app')) },
    android: { file: menu('+', _('Import from file or archive', 'WireGuard app')), qr: menu('+', _('Scan from QR code', 'WireGuard app')) },
    mac: { file: menu('+', _('Import Tunnel(s) from File…', 'WireGuard app')) },
    windows: { file: menu(_('Add Tunnel', 'WireGuard app'), _('Import tunnel(s) from file…', 'WireGuard app')) },
  };
  return menus[platform];
}

/*
 * V2RayTun, read from its apps in November 2026 (its sources are closed).
 * Android 5.26.83: the + at the top of its server list (menu_main); both items
 * hand the text to one importer, which takes an amneziawg:// or awg:// link or a .conf.
 * Windows (the Flutter app of v2RayTun_Setup.exe, read from its Dart snapshot):
 * a + (tooltip "Import") at the top of the connection screen opens Import from
 * clipboard, Type manually, Import from file, Import from QR code (an image
 * file) and Import from phone. The clipboard takes an awg:// link (its parser
 * refuses the amneziawg:// scheme) or a whole .conf;
 * "Import from file" offers .txt and .json only and reads them line by line,
 * a link a line. AmneziaWG runs there in its Tunnel mode (or Proxy + Tunnel),
 * picked under "Mode" on the same screen.
 */
const v2rScan = () => menu('+', _('Import config from QRcode', 'V2RayTun app'));
const v2rImport = (platform: Platform) =>
  menu('+', platform === 'windows' ? _('Import from clipboard', 'V2RayTun app') : _('Import config from Clipboard', 'V2RayTun app'));

/**
 * Where a tunnel turns on by itself, for a profile (the router's handout.Auto): on Wi-Fi, on mobile data.
 * Neither is by hand: the file as it always was.
 */
export interface Auto {
  wifi: boolean;
  cell: boolean;
}

/**
 * Is this Safari itself? Only Safari is known to hand a configuration profile to Settings: another browser on an
 * iPhone, or a page opened inside an app, may save it as a file nobody can install, or show nothing at all.
 */
export const inSafari = (ua: string): boolean =>
  /Version\/[\d.]+.* Safari\//.test(ua) && !/CriOS|FxiOS|EdgiOS|OPiOS|OPT\/|YaBrowser|DuckDuckGo|GSA\//.test(ua) && !inWebview(ua);

/**
 * Can a configuration profile be installed from this page? The page open on the very device, with a key the
 * router holds (a profile carries it): an iPhone or an iPad in Safari or from the Home Screen (`homeScreen`: the
 * page kept there runs without Safari's bars and does not call itself Safari, but it is Safari's engine that
 * opens it; the owner, 2026-12-02: «она там должна работать»), or a Mac in any browser (there it is a file,
 * saved and opened, which System Settings takes).
 */
export const profileHere = (platform: Platform, same: boolean, browserKey: boolean, ua: string, homeScreen = false): boolean =>
  same && !browserKey && ((platform === 'ios' && (inSafari(ua) || homeScreen)) || platform === 'mac');

/**
 * Would a profile be offered here but for the browser? An iPhone or an iPad set up on itself, with a key the
 * router holds, the page open in another browser or inside an app. The page then says so and hands the link
 * over, instead of the option being silently gone.
 */
export const profileInSafari = (platform: Platform, same: boolean, browserKey: boolean, ua: string, homeScreen = false): boolean =>
  platform === 'ios' && same && !browserKey && !profileHere(platform, same, browserKey, ua, homeScreen);

/**
 * Can this device take its connection as a configuration profile, which says when the tunnel turns on by itself?
 * Where one can be installed, for the AmneziaWG app (the profile names that app).
 */
export const profileFits = (app: AppId, platform: Platform, same: boolean, browserKey: boolean, ua: string, homeScreen = false): boolean =>
  app === 'awg' && profileHere(platform, same, browserKey, ua, homeScreen);

/**
 * The profile's address under a personal link: a file the browser opens, not a call the page makes. On a Mac
 * (`mac`) the other network is a cable, and the file is a download.
 */
export const profileUrl = (base: string, device: string, a: Auto, lang = '', mac = false): string =>
  `${base}/api/devices/${device}/profile?wifi=${a.wifi ? 1 : 0}&cell=${a.cell ? 1 : 0}${mac ? '&mac=1' : ''}${/^[a-z]{2,3}([_-][A-Za-z]{2,4})?$/.test(lang) ? `&lang=${lang}` : ''}`;

/**
 * Installing a profile on an iPhone, in iOS's own words (Russian: its own): Safari asks to allow the download,
 * Settings then shows «Profile Downloaded» at its top, and the app takes the tunnel up the first time it is
 * opened after that (amneziawg-apple, MOBILECONFIG.md).
 */
export const profileSteps = (mac = false): [string, string][] =>
  mac
    ? // a Mac: the file is saved, opened, and found in System Settings › General › Device Management (macOS 15)
      [
        [_('Open the downloaded file', 'step'), ''],
        [`${_('System Settings', 'macOS')} › ${_('General', 'macOS')} → `, _('Device Management', 'macOS')],
        [_('Install', 'iOS'), ''],
        [fmt(_('Open %s once', 'step'), APP_NAME.awg), ''],
      ]
    : [
        [_('Allow the download', 'step'), ''],
        [`${_('Settings', 'iOS')} → `, _('Profile Downloaded', 'iOS')],
        [_('Install', 'iOS'), ''],
        [fmt(_('Open %s once', 'step'), APP_NAME.awg), ''],
      ];

/** The disguise's values only AmneziaWG 3.1 and newer know, and those that came with 3.0 (`amnezia.obfuscation`). */
const AWG_31 = ['random_trailers', 'disable_cookies'];
const AWG_30 = [
  'header_protection_key',
  'content_padding_addition',
  'rekey_after_time',
  'rekey_timeout',
  'reject_after_time',
  'keepalive_timeout',
  'max_handshake_attempts',
];

/**
 * The AmneziaWG a configuration needs, or null where any takes it. An app that does not know one key of a file
 * refuses the whole file, so a configuration with the newer disguise is no use to an older app, and its refusal
 * names no version. The keys of 3.1 came with the apps' 3.1 (Apple v3.1.3, Android v3.1.20260813, Windows
 * 3.1.0), those of 3.0 with 3.0.1 on Apple and Android; Windows had no 3.0 of its own (`os`: the device's own
 * system when the page is open on it, null when not known).
 */
export function awgNeeds(obf: Record<string, string> | undefined, os: Platform | null): string | null {
  const has = (keys: string[]) => keys.some((k) => obf?.[k] != null && obf[k] !== '');
  if (has(AWG_31)) return '3.1';
  if (has(AWG_30)) return os === 'windows' ? '3.1' : '3.0';
  return null;
}

/** The V2RayTun for Android that looks a server's name up itself (shared/awglink.ts). */
export const V2R_NAMES_SINCE = '5.27.84';

/**
 * Does the link to V2RayTun need its newer Android app? Where the server's address is a name, unless the page is
 * open on a Windows computer being set up (`os`: the device's own system, null when not known), whose app always
 * looked names up. An address written as numbers needs no look-up at all.
 */
export const v2rNeedsNew = (host: string, os: Platform | null): boolean => os !== 'windows' && !/^[0-9.]+$|:/.test(host.trim());

/** V2RayTun's mode AmneziaWG needs on Windows, in its own words (it restarts as administrator for it). */
export const v2rTunnelMode = () => _('Tunnel', 'V2RayTun app');

/** Where the app scans a code; a phone of either kind gets both wordings. */
export function scanPath(app: AppId, platform: Platform = 'unknown'): string {
  if (app === 'vpn') return menu('+', _('QR code', 'AmneziaVPN app'));
  if (app === 'v2r') return v2rScan();
  const qr = tunnelMenu(platform)?.qr;
  return qr ?? fmt(_('%s (Android: %s)'), tunnelMenu('ios')!.qr, tunnelMenu('android')!.qr!.replace(/^.* → /, ''));
}

/**
 * Where the app takes the connection: a file, or what is copied (AmneziaVPN:
 * the key, pasted by its Insert button; V2RayTun: the link, from the
 * clipboard); elsewhere, the Android app's words.
 */
export function importPath(app: AppId, platform: Platform = 'unknown'): string {
  if (app === 'vpn') return menu('+', _('Insert', 'AmneziaVPN app'));
  if (app === 'v2r') return v2rImport(platform);
  return (tunnelMenu(platform) ?? tunnelMenu('android')!).file;
}

/** The last step in AmneziaVPN, once the key is in: its Continue button. */
export const vpnContinue = () => fmt(_('Tap “%s” and connect'), _('Continue', 'AmneziaVPN app'));

/**
 * The file into the app, step by step: [text, the part in bold]. Linux has no
 * app, only the tools: the file goes up straight from where it was saved
 * (its name is a valid interface name, see tunnel_name on the router); with
 * the disguise off (`wgToo`) wireguard-tools' wg-quick takes it too.
 */
/**
 * The tunnel a device that is set up again must remove from its app first, or null. The AmneziaWG and WireGuard
 * apps name a tunnel after its file and take no second one of that name: the import fails with "already exists"
 * (wireguard-android TunnelManager.create, wireguard-apple TunnelsManager.add, wireguard-windows tunnelspage
 * importFiles, and their amneziawg forks). AmneziaVPN and V2RayTun name what they import themselves.
 */
export const oldTunnel = (app: AppId, file: string, again: boolean): string | null =>
  again && (app === 'awg' || app === 'wg') ? file.replace(/\.conf$/i, '') : null;

export function importSteps(app: AppId, platform: Platform, file: string, shared: boolean, wgToo = false): [string, string][] {
  if (platform === 'linux')
    return [
      [_('Open a terminal in the folder with the file'), ''],
      // The command comes after the word, in bold: "Run sudo awg-quick up …".
      [`${_('Run')} `, `sudo ${app === 'wg' ? 'wg-quick' : 'awg-quick'} up ./${file}`],
      ...(wgToo && app === 'awg' ? ([[`${_('Or, with wireguard-tools,')} `, `sudo wg-quick up ./${file}`]] as [string, string][]) : []),
    ];
  const path = importPath(app, platform);
  return [
    [fmt(_('Open %s', 'step'), appName(app, wgToo)), ''],
    [path.replace(/ → [^→]*$/, ' → '), path.replace(/^.* → /, '')],
    [shared ? _('Confirm the import and connect') : _('Pick the file and connect'), ''],
  ];
}

/** The platform in a sentence: its name, or "this device". */
export function platformLabel(p: Platform): string {
  return { ios: 'iPhone / iPad', android: 'Android', windows: 'Windows', mac: 'Mac', linux: 'Linux', unknown: _('this device') }[p];
}

/**
 * The personal link that opens straight on one device's set-up: the page then
 * starts it by itself. In the fragment, which never reaches the router: the
 * link stays the key, the device only says where to start.
 */
export const setupLink = (page: string, id: string): string => `${page}#setup=${id}`;

/** The device a link asks to set up (`#setup=d_…`), or null; anything else in the fragment is ignored. */
export function setupFromHash(hash: string): string | null {
  return /^#setup=(d_[0-9a-f]{8})$/.exec(hash)?.[1] ?? null;
}

/** The personal link that opens straight on "Add a device": for the device itself to add, from its own browser. */
export const addLink = (page: string): string => `${page}#add`;

/** Does the link ask to add a device (`#add`)? */
export const wantsAdd = (hash: string): boolean => hash === '#add';

/**
 * "the phone", "the computer": the device being set up, in a sentence. The
 * sheet's title already names it; the lines under it do not repeat the name.
 * `on`: the word after "on the" ("open it on the phone"), which other
 * languages decline (Russian: на телефоне, but на телефон after "to the").
 */
export const deviceNoun = (kind: Kind, on = false): string =>
  (on
    ? {
        phone: _('phone', 'on the'),
        tablet: _('tablet', 'on the'),
        computer: _('computer', 'on the'),
        router: _('router', 'on the'),
        other: _('device', 'on the'),
      }
    : { phone: _('phone'), tablet: _('tablet'), computer: _('computer'), router: _('router'), other: _('device') })[kind];
