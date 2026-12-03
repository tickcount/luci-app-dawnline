// The connection as an `awg://` link, the form V2RayTun imports (its Android
// app since 5.24.76 and its Windows app, both with AmneziaWG 2.0):
//
//   awg://<private key>@<host>:<port>?publickey=…&address=…&dns=…#<name>
//
// Every other line of the .conf goes in as a parameter under its own name in
// lower case (PresharedKey → presharedkey, Jc → jc, I1 → i1), its value
// percent-encoded; lists lose the spaces after their commas. Made from the
// .conf itself, so the link always says what the file says.
//
// Why awg:// and not amneziawg:// (Android's own export): both apps pick the
// AmneziaWG parser for either prefix, but the Windows one (AwgParser.
// tryParseAwgUri in its Dart snapshot) then refuses any scheme but "awg", and
// the import ends in "Error". Android's parser never looks at the scheme.
//
// What V2RayTun 5.26.83 reads (its parser, from the APK; Windows reads the
// same names): the keys in lower case; jc, jmin, jmax, s1–s4 as whole numbers,
// h1–h4 and i1–i5 as text (ranges and tags pass); no AmneziaWG 3.1 keys (its
// cores have none). The name is the fragment: a .conf imported there is named
// by the clock instead (and "Import from file" read a file line by line, a
// link a line: a .txt with the link imported, a .conf did not).
//
// The server goes in by its name, as the .conf has it. Up to 5.26 the Android
// app handed the endpoint to its core as it was, and that core takes no name:
// the link then carried an IP the router looked up, which went stale the day
// the home address changed. Android 5.27.84 looks the name up itself (its
// notes of that release: "fixed domain name resolution for AWG connections",
// and "fixed import of multi-line WireGuard, AWG and JSON configurations"; not
// read from the APK). An older app has to be updated: the sheet says so where
// the address is a name (setup.ts v2rNeedsNew). Its Windows core
// (amneziawg-windows) always resolved the name itself.

/** AmneziaWG 3.1's own lines (Maximum): V2RayTun's cores (amneziawg-go 0.2.16/0.2.18) have none. */
const V31 =
  /^\s*(HeaderProtectionKey|ContentPaddingAddition|RandomTrailers|DisableCookies|RekeyAfterTime|RekeyTimeout|RejectAfterTime|KeepaliveTimeout|MaxHandshakeAttempts)\s*=/im;

/** Whether V2RayTun can take this configuration: false for AmneziaWG 3.1 (the Maximum disguise). */
export const v2rFits = (conf: string): boolean => !V31.test(conf);

/** In the order V2RayTun's own export writes them; the disguise after them. */
const FIRST = ['publickey', 'address', 'dns', 'mtu', 'presharedkey', 'allowedips', 'persistentkeepalive'];
/** Lines that are lists: "1.1.1.1, 1.0.0.1" goes in as "1.1.1.1,1.0.0.1". */
const LISTS = new Set(['address', 'dns', 'allowedips']);

export function awgLink(conf: string, name: string): string {
  const lines = new Map<string, string>();
  for (const line of conf.split(/\r?\n/)) {
    const m = /^\s*([A-Za-z0-9]+)\s*=\s*(.*?)\s*$/.exec(line);
    if (m) lines.set(m[1].toLowerCase(), m[2]);
  }
  const priv = lines.get('privatekey') ?? '';
  // The last colon splits the port off, so a bracketed IPv6 host keeps its own.
  const ep = lines.get('endpoint') ?? '';
  const at = ep.lastIndexOf(':');
  const host = at > 0 ? ep.slice(0, at) : ep;
  const port = at > 0 ? ep.slice(at + 1) : '';
  lines.delete('privatekey');
  lines.delete('endpoint');
  const keys = [...FIRST.filter((k) => lines.has(k)), ...[...lines.keys()].filter((k) => !FIRST.includes(k))];
  const query = keys
    .map((k) => {
      let v = lines.get(k)!;
      // DNS as addresses alone: the configuration may name a search domain after them (handout.SearchDomain),
      // which the AmneziaWG apps take and a link's `dns` has no place for
      if (k === 'dns')
        v = v
          .split(/,\s*/)
          .filter((x) => /^[0-9.]+$|:/.test(x))
          .join(', ');
      return `${k}=${encodeURIComponent(LISTS.has(k) ? v.replace(/,\s+/g, ',') : v)}`;
    })
    .join('&');
  return `awg://${encodeURIComponent(priv)}@${host}${port ? `:${port}` : ''}?${query}#${encodeURIComponent(name)}`;
}
