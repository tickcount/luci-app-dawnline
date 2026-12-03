// Setting a device up: one sheet. Its layout follows where the page is open:
// on the device itself, two steps (get the app, add the connection) with a way
// round folded under the wait; a router, its packages and the file; a phone or
// a tablet set up from elsewhere, its link as a code or the connection as a
// code for an app it has (the link again where the key is too long for one); a
// computer, or another device added from a phone, its link or the connection
// to send there. Which app and where it comes from follow the
// server's disguise and the platform (setup.ts). The wait for the first
// connection sits on top the whole time (wait.ts); once the device is heard
// from (can't finish, no data, connected) what is under it folds away.

import type { ClientConfig, Device } from '../../shared/types';
import { fmt } from '../../shared/i18n';
import { awgLink } from '../../shared/awglink';
import { vpnKey, vpnQrText } from '../../shared/vpnkey';
import { ApiError, call } from '../api';
import { h, put } from '../dom';
import { SMOOTH, play } from '../motion';
import {
  APP_NAME,
  type AppId,
  appsFor,
  appsOn,
  awgNeeds,
  deviceNoun,
  inWebview,
  keyFileName,
  ownTarget,
  profileFits,
  profileHere,
  sameDevice,
  setupLink,
  v2rNeedsNew,
  profileInSafari,
} from '../setup';
import { pageUrl, platform, preset, repaint } from '../state';
import { accordion, regrow } from '../ui/accordion';
import { foldIn } from '../ui/fold';
import { codeRow, linkRow, type CodeRow } from '../ui/codes';
import { once, toast } from '../ui/feedback';
import { glass, glassOf, markShape } from '../ui/glass';
import { morphInto, morphText, swapWhole } from '../ui/morph';
import { iconSeg, type IconSeg } from '../ui/seg';
import { glide, go, head, onClosed, onLeave, openSheet, sub, type View } from '../ui/sheet';
import { notice } from '../page/notices';
import { secureFirst, showSecure } from './secure';
import {
  APP_ICON,
  connPill,
  autoRows,
  connectKids,
  filePane,
  recallApp,
  rememberApp,
  scanLine,
  type ScanLine,
  sendKids,
  storeBlock,
  type SetupCtx,
  safariLine,
} from './setup-parts';
import { follow, waitWay } from '../ui/wait-way';
import { watchFirstConnection } from './wait';

/**
 * The device's configuration, made as it was last. Open on the device itself, the page says which system that
 * is: its LAN Bypass list is then written the way that system's app reads it (setup.ts ownTarget).
 */
async function getConfig(d: Device, here: boolean): Promise<ClientConfig | null> {
  const target = ownTarget(d.kind, platform(), here);
  try {
    return await call<ClientConfig>(`devices/${d.id}/config${target === null ? '' : `?target=${target}`}`);
  } catch (e) {
    if (e instanceof ApiError && e.httpsUrl) showSecure(e.httpsUrl);
    else toast((e as Error).message, true);
    return null;
  }
}

/**
 * Set up a device from its card: the configuration first (the button waits for it), then the sheet. `here`: the
 * page came from the device's own set-up link, so it is open on that device (setup.ts sameDevice).
 */
export async function openSetup(d: Device, from?: EventTarget | null, here = false) {
  if (secureFirst()) return;
  const run = async () => {
    const cfg = await getConfig(d, here);
    if (!cfg) return;
    const key = await vpnKey(cfg, cfg.server);
    openSheet(() => setupView(d, cfg, key, here));
  };
  if (from instanceof HTMLButtonElement) await once(from, run);
  else await run();
}

/** Further in a flow (Add, Reconnect): the configuration the router just sent, in the open sheet. */
export async function continueSetup(d: Device, cfg: ClientConfig) {
  const key = await vpnKey(cfg, cfg.server);
  go(() => setupView(d, cfg, key));
}

/** A numbered step: its number, a title, what to do. */
function step(n: string, title: Node | string, kids: (Node | null)[]): HTMLElement {
  return h(
    'div',
    { class: 'step' },
    h('span', { class: 'step-n' }, n),
    h('div', { class: 'step-b' }, typeof title === 'string' ? h('span', { class: 'step-t' }, title) : title, kids),
  );
}

/** A block folded away: no height, blurred out. */
const FOLDED: Keyframe = { height: '0px', opacity: 0, filter: 'blur(4px)' };

/**
 * Fold a block away (height, then gone) or bring it back, from where it stands
 * now: a fold turned round half-way (a double click) never jumps. What holds it
 * (a row still opening) glides on to its new height with it.
 * `instant` without motion.
 */
function foldBlock(el: HTMLElement, fold: boolean, instant: boolean) {
  const cs = getComputedStyle(el);
  const cur: Keyframe = el.hidden
    ? FOLDED
    : { height: `${el.getBoundingClientRect().height}px`, opacity: cs.opacity, filter: cs.filter === 'none' ? 'blur(0px)' : cs.filter };
  el.getAnimations().forEach((a) => a.cancel());
  el.hidden = fold;
  regrow(el.parentElement);
  if (instant) {
    el.style.overflow = '';
    return;
  }
  el.style.overflow = 'hidden';
  el.hidden = false;
  const to = fold ? FOLDED : { height: `${el.getBoundingClientRect().height}px`, opacity: 1, filter: 'blur(0px)' };
  play(el, [cur, to], { duration: SMOOTH.duration, easing: SMOOTH.easing }).onfinish = () => {
    el.style.overflow = '';
    el.hidden = fold;
  };
}

type Layout = 'same' | 'router' | 'away' | 'pc-away';

function setupView(d: Device, cfg: ClientConfig, key: string, here = false): View {
  const pf = platform();
  const apps = appsFor(preset());
  const handheld = d.kind === 'phone' || d.kind === 'tablet';
  const router = d.kind === 'router';
  const same = sameDevice(d.kind, pf, here);
  const layout: Layout = same ? 'same' : router ? 'router' : handheld ? 'away' : 'pc-away';
  const there = deviceNoun(d.kind);
  const thereOn = deviceNoun(d.kind, true);
  // A router takes AmneziaWG or WireGuard, never AmneziaVPN; elsewhere WireGuard is AmneziaWG's choice; V2RayTun
  // is for Android and Windows (setup.ts appsOn).
  const choices = appsOn(d.kind, apps, same ? pf : null);
  // AmneziaWG first, as the picker lists it; a device set up before opens on the app it was set up with.
  let app: AppId = recallApp(d) ?? 'awg';
  if (!choices.some((a) => a.id === app)) app = choices[0].id;
  // V2RayTun gets the server by its name (shared/awglink.ts). Its Android app looks a name up only since 5.27.84:
  // where the address is a name and this is not its Windows app (which always did), the words say which version it takes.
  const link = awgLink(cfg.conf, cfg.server);
  const v2rNew = v2rNeedsNew(cfg.amnezia.host, same ? pf : null);
  // AmneziaWG refuses a file for one value it does not know: the words say which version knows this one's
  const awgNew = router ? null : awgNeeds(cfg.amnezia.obfuscation, same ? pf : null);
  // The disguise off: WireGuard takes AmneziaWG's file and code (one choice, both names; a router keeps both packages).
  const wgToo = preset() === 'off' && !router;
  // Where it turns on by itself: two switches over the connection, where a profile can say so (an iPhone or an
  // iPad set up from its own Safari, or a Mac from any browser, with a key the router holds; a Mac's second
  // switch is a cable). They stand through every refill: a press
  // only refills what is under them.
  const homeScreen = !!(navigator as Navigator & { standalone?: boolean }).standalone || matchMedia('(display-mode: standalone)').matches;
  const auto = profileHere(pf, same, d.browser_key, navigator.userAgent, homeScreen)
    ? autoRows(() => (glide(fill), regrowAll()), pf === 'mac')
    : null;
  // Not in Safari nor from the Home Screen (another browser, a page inside an app): a line in their place says
  // where it is set up, with the link
  const safari =
    !auto && profileInSafari(pf, same, d.browser_key, navigator.userAgent, homeScreen) ? safariLine(setupLink(pageUrl(), d.id)) : null;
  /** What stands over the connection for AmneziaWG alone: the switches, or that line. */
  const autoBox = auto?.el ?? safari;
  const c: SetupCtx = {
    d,
    cfg,
    key,
    link,
    v2rNew,
    awgNew,
    safariLink: homeScreen ? setupLink(pageUrl(), d.id) : null,
    wgToo,
    pf,
    there,
    app: () => app,
    same: () => same,
    again: !!d.set_up_again,
    auto: () => (auto && profileFits(app, pf, same, d.browser_key, navigator.userAgent, homeScreen) ? auto.get() : null),
  };

  // The pickers and the boxes a pick changes live across repaints: a pick only
  // refills what it changes, so the pills glide and nothing else in the sheet moves.
  const segs: IconSeg<AppId>[] = [];
  const picker = () => {
    if (choices.length < 2) return null;
    const s = iconSeg(
      choices.map((a) => ({ value: a.id, label: a.name, icon: APP_ICON[a.id] })),
      app,
      (v) => {
        app = v;
        rememberApp(d, v);
        segs.forEach((x) => x.sync(v));
        // The sheet glides to its new height; inside, what changed morphs (morphInto). A row still opening
        // around what changed glides on to its new height, and the sheet with it.
        glide(fill);
        regrowAll();
      },
    );
    segs.push(s);
    return s.el;
  };
  const title1 = h('span', { class: 'step-t' });
  const getBox = h('div', { class: 'step-box' });
  const addBox = h('div', { class: 'step-box' });
  const codeBox = h('div', { class: 'step-box' });
  const sendBox = h('div', { class: 'step-box' });
  const regrowAll = () => regrow(title1, getBox, addBox, codeBox, sendBox);
  // Not on the device: the link goes there (as a code for a phone's camera); the page there does the rest.
  const linkThere = setupLink(pageUrl(), d.id);
  // A connection too long for a camera (a key this browser cannot compress, a configuration with a long list of
  // networks): the code is the link instead; the page there hands it over. The words follow the app picked.
  const tooLong = {
    text: linkThere,
    words: () => [
      h(
        'span',
        {},
        app === 'vpn'
          ? fmt(_('The key is too long for a code. Scan this one to open your link on the %s instead.'), thereOn)
          : fmt(_('The configuration is too long for a code. Scan this one to open your link on the %s instead.'), thereOn),
      ),
    ],
  };
  let code: CodeRow | null = null;
  let scan: ScanLine | null = null;
  let codeApp: AppId | null = null;
  const pill =
    layout === 'away'
      ? connPill(() => ({
          // V2RayTun: its link, copied or as a .txt. Its "Import config from locally" takes a file line by line,
          // each line a link: a .conf does not import that way (and its server's name would not connect either).
          ...(app === 'vpn'
            ? { text: key, msg: _('Key copied'), file: keyFileName(cfg.filename) }
            : app === 'v2r'
              ? { text: link, msg: _('Link copied'), file: cfg.filename.replace(/\.conf$/i, '.txt'), link: true }
              : { text: cfg.conf, msg: _('Configuration copied'), file: cfg.filename }),
          app: APP_NAME[app],
        }))
      : null;

  /** The picked app's own mark, as the glass of the row that adds the connection (a device set up from here). */
  let appGlass = glassOf(markShape(APP_ICON[app]));

  /** Is the connection's box the profile (a switch on, AmneziaWG picked), not the file? */
  let asProfile = false;
  /** Do the two switches show (AmneziaWG is picked)? */
  let autoShown = false;

  /** Everything a pick changes, refilled in place. */
  function fill() {
    morphText(title1, router ? fmt(_('Get %s on the router'), APP_NAME[app]) : fmt(_('Get %s'), APP_NAME[app]), undefined, { whole: true });
    morphInto(getBox, storeBlock(app, pf, router, wgToo));
    // the two switches are AmneziaWG's alone: a profile names that app
    if (autoBox) {
      const show = app === 'awg';
      // as a block of a form opens and folds away, the gap over it with it (a pick back half-way goes on from
      // there); as it stands, before the sheet is up
      if (!autoBox.isConnected) autoBox.hidden = !show;
      else if (show !== autoShown) foldIn(autoBox, show, 10);
      autoShown = show;
    }
    // The router's file is the same for either app: it stays as it is (a folded configuration stays folded).
    // a file and its steps, or the profile and its own: from one to the other the box swaps whole (two lists of
    // steps never stand over each other); within one, what changed morphs
    const profileNow = !router && !!c.auto() && (c.auto()!.wifi || c.auto()!.cell);
    if (!router) (profileNow !== asProfile && addBox.firstChild ? swapWhole : morphInto)(addBox, connectKids(c));
    else if (!addBox.firstChild) put(addBox, filePane(cfg));
    asProfile = profileNow;
    // The connection as a code: only a phone or a tablet set up from here shows one.
    if (layout === 'away') {
      // V2RayTun scans its link: a .conf would come in named by the clock, the link carries the server's name.
      const text = app === 'vpn' ? vpnQrText(key) : app === 'v2r' ? link : cfg.conf;
      // Another app: its words morph in place, the code changes only when it holds something else (codes.ts).
      if (code && scan && code.el.isConnected) {
        if (codeApp !== app) {
          code.swap(text);
          scan.set(app);
        }
      } else {
        scan = scanLine(app, v2rNew, wgToo, awgNew);
        code = codeRow(text, [scan.el], tooLong);
        codeBox.replaceChildren(code.el);
      }
      codeApp = app;
    }
    morphInto(sendBox, sendKids(c));
    pill?.sync();
    if (appGlass.isConnected) {
      const next = glassOf(markShape(APP_ICON[app]));
      appGlass.replaceWith(next);
      appGlass = next;
    }
  }
  fill();

  const linkBody = () => [
    handheld
      ? codeRow(linkThere, [h('span', {}, _('Point its camera at the code: the link opens there.'))]).el
      : h('p', { class: 'desc' }, fmt(_('Open this link on the %s to set it up there.'), thereOn)),
    linkRow(linkThere),
  ];
  const inSteps = layout === 'same' || layout === 'router';
  // The connection, one element: its picker (none in step 2: step 1's is there) and its layout's box.
  const pickEl = inSteps ? null : picker();
  const pick = pickEl ? h('div', { class: 'conn-pick' }, pickEl) : null;
  const box = layout === 'away' ? codeBox : layout === 'pc-away' ? sendBox : addBox;
  const conn = h('div', { class: 'conn' }, pick, autoBox, box);

  const body = h('div', { class: 'setup' });
  if (inWebview(navigator.userAgent))
    body.appendChild(
      notice('warn', 'browser', null, _('Open this page in Safari or Chrome: the store opens from here, but the app handoff does not.')),
    );
  const steps = () =>
    h(
      'div',
      { class: 'steps-wrap' },
      layout === 'same' ? h('div', { class: 'steps-gap' }) : null,
      step('1', title1, [picker(), getBox]),
      step('2', router ? _('Import the configuration') : _('Add the connection'), [conn]),
    );
  /** The link to the device and the connection beside it, as rows (`open`: the one open as it starts). */
  const rows = (icon: Element, title: string, open: number, aside: Node | null = null) =>
    accordion(
      [
        { icon: glass('link'), title: fmt(_('Open your link on the %s'), thereOn), body: linkBody() },
        { icon, title, body: [conn], aside },
      ],
      { inset: true, open },
    ).el;
  if (layout === 'same') {
    // Opened, the way round folds the steps away: the device is not in hand.
    const s = steps();
    const round = accordion([{ icon: glass('link'), title: fmt(_('Not on the %s right now?'), thereOn), body: linkBody() }], {
      inset: true,
      onToggle: (_i, open, instant) => foldBlock(s, open, instant),
    });
    body.append(round.el, s);
  } else if (layout === 'router') body.append(steps());
  // A phone or a tablet set up from here: its link as a code, or the connection as a code for an app it has.
  // The connection's download and copy sit on its own row, while it is open.
  else if (layout === 'away') body.append(rows(appGlass, _('Add the connection'), 1, pill?.el ?? null));
  // A computer set up from somewhere else, or something else (a TV, a box, a NAS) set up from a phone: its system is
  // not known here, so the link goes there and the page there does both steps.
  else body.append(rows(glass('key'), _('Copy or save the connection'), 0));

  const subline = sub(
    layout === 'same'
      ? _('Two steps, about a minute')
      : router
        ? _('The packages and the file for OpenWrt')
        : fmt(_('The app goes on the %s.'), there),
  );
  const way = waitWay(d);
  const wait = follow(d, way, { sub: subline, rest: body, closed: () => repaint({ flash: d.id }) });
  onLeave(watchFirstConnection(d, wait.seen, wait.gaveUp));
  // Closed before the device connected: the page shows what the polls brought.
  onClosed(() => repaint());

  const title = fmt(_('Set up %s'), d.name);
  const el = h('div', { class: 'view' }, head(title), subline, way.el, body);
  return { el, label: title };
}
