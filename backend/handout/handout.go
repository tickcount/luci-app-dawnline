// Package handout is what a device is given: its configuration (the .conf and what the AmneziaVPN key is
// made of), how it is made for the app that takes it (Offer), and the fingerprints that tell whether the
// one it holds is still the one it would get, and whether it still connects with it. As
// dawnline.awg client_config, allowed_ips and config_fingerprint make them, character for character: a
// fingerprint that differed between the two backends would tell every device to import again.
//
// Pure: the settings and the home networks in, text out. The home networks are the router's own (which
// interfaces are home, and what they reach): the caller reads them and hands them in.
package handout

import (
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/tickcount/luci-app-dawnline/backend/ipnet"
	"github.com/tickcount/luci-app-dawnline/backend/model"
)

// ObfKeys is the disguise's settings in the order a configuration lists them (dawnline.core OBF_KEYS).
var ObfKeys = []string{"jc", "jmin", "jmax", "s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4", "i1", "i2", "i3", "i4", "i5",
	"header_protection_key", "content_padding_addition", "rekey_after_time", "rekey_timeout", "reject_after_time",
	"keepalive_timeout", "max_handshake_attempts", "random_trailers", "disable_cookies"}

// What each is called in a .conf (dawnline.awg OBF_CONF).
var obfConf = map[string]string{
	"jc": "Jc", "jmin": "Jmin", "jmax": "Jmax", "s1": "S1", "s2": "S2", "s3": "S3", "s4": "S4",
	"h1": "H1", "h2": "H2", "h3": "H3", "h4": "H4", "i1": "I1", "i2": "I2", "i3": "I3", "i4": "I4", "i5": "I5",
	"header_protection_key": "HeaderProtectionKey", "content_padding_addition": "ContentPaddingAddition",
	"rekey_after_time": "RekeyAfterTime", "rekey_timeout": "RekeyTimeout", "reject_after_time": "RejectAfterTime",
	"keepalive_timeout": "KeepaliveTimeout", "max_handshake_attempts": "MaxHandshakeAttempts",
	"random_trailers": "RandomTrailers", "disable_cookies": "DisableCookies",
}

// Offer is how a configuration is made for the device that takes it: what the set-up asked for, kept with
// what was issued (issued.json), never a setting of the device. The router does nothing by it: it only
// changes which addresses the device sends into the tunnel.
type Offer struct {
	// Bypass: the device's own local network stays outside the tunnel (LAN Bypass).
	Bypass bool `json:"bypass,omitempty"`
	// Home: only the home goes into the tunnel, and the device's own connection carries the rest, though
	// its person may send the internet through it too (Route).
	Home bool `json:"home,omitempty"`
	// Target is the app's system the list is written for, one of Targets; "" where it is not known.
	Target string `json:"target,omitempty"`
	// legacy: the list as every device was given it before the lists were made per app (Bypass4, Bypass6),
	// for telling whether a record from then is still what the device would get (Matches).
	legacy bool
}

// Bypass4 and Bypass6 are the list every device with LAN Bypass was given before the lists were made per
// app: every IPv4 address but the private, CGNAT and link-local ranges, and IPv6 in eight pieces. A
// configuration with it still keeps the local network outside in every app; it is only no longer handed
// out (AmneziaWG iOS 3.1.4 paused a tunnel with it, Apple4).
var Bypass4 = []string{
	"0.0.0.0/5", "8.0.0.0/7", "11.0.0.0/8", "12.0.0.0/6", "16.0.0.0/4", "32.0.0.0/3", "64.0.0.0/3", "96.0.0.0/6",
	"100.0.0.0/10", "100.128.0.0/9", "101.0.0.0/8", "102.0.0.0/7", "104.0.0.0/5", "112.0.0.0/4", "128.0.0.0/3", "160.0.0.0/5",
	"168.0.0.0/8", "169.0.0.0/9", "169.128.0.0/10", "169.192.0.0/11", "169.224.0.0/12", "169.240.0.0/13", "169.248.0.0/14",
	"169.252.0.0/15", "169.255.0.0/16", "170.0.0.0/7", "172.0.0.0/12", "172.32.0.0/11", "172.64.0.0/10", "172.128.0.0/9",
	"173.0.0.0/8", "174.0.0.0/7", "176.0.0.0/4", "192.0.0.0/9", "192.128.0.0/11", "192.160.0.0/13", "192.169.0.0/16",
	"192.170.0.0/15", "192.172.0.0/14", "192.176.0.0/12", "192.192.0.0/10", "193.0.0.0/8", "194.0.0.0/7", "196.0.0.0/6",
	"200.0.0.0/5", "208.0.0.0/4",
}
var Bypass6 = []string{"::/1", "8000::/2", "c000::/3", "e000::/4", "f000::/5", "f800::/6", "fe00::/9", "fec0::/10"}

// Targets are the systems whose apps have a switch of their own for the local network, each with its own
// way of writing it. A configuration made the app's way shows that switch as it stands.
//
//	apple    AmneziaWG and WireGuard on iOS and macOS: "Exclude private IPs" writes Apple4 in place of
//	         0.0.0.0/0 and leaves IPv6 as it was (amneziawg-apple, TunnelViewModel.swift)
//	android  the same switch on Android writes Android4 (amneziawg-android, PeerProxy.kt)
//	windows  no such list: "Block untunneled traffic" swaps each /0 for its two halves, and with a /0 of
//	         either family the app blocks everything outside the tunnel, the local network included
//	         (amneziawg-windows, tunnel/addressconfig.go enableFirewall)
var Targets = []string{"apple", "android", "windows"}

// TargetOf is a target as a page names it: one of Targets, or "" for anything else.
func TargetOf(s string) string {
	for _, t := range Targets {
		if s == t {
			return t
		}
	}
	return ""
}

// Lists tells whether a configuration made this way names the networks it sends into the tunnel one by one
// (the home networks and the tunnel's among them), so the device's own local network stays outside. The
// Windows form does not: it sends everything, and the local network stays reachable by its own route.
func (o Offer) Lists() bool { return o.Bypass && o.Target != "windows" }

// Apple4 is every IPv4 address but 0.0.0.0/8, 10/8, 172.16/12, 192.168/16 and 224/3: the list the AmneziaWG
// app's "Exclude private IPs" writes in place of 0.0.0.0/0 on iOS and macOS (TunnelViewModel.PeerData
// .ipv4DefaultRouteModRFC1918String), prefix for prefix: the app shows the option as on only while every
// one of them is there. The list it replaced (CGNAT and link-local out as well, IPv6 split in eight) had
// AmneziaWG iOS 3.1.4 pause the tunnel some seconds after it came up, on a path iOS called unsatisfied (a
// device log, 2026-12-01).
var Apple4 = []string{
	"1.0.0.0/8", "2.0.0.0/8", "3.0.0.0/8", "4.0.0.0/6", "8.0.0.0/7", "11.0.0.0/8",
	"12.0.0.0/6", "16.0.0.0/4", "32.0.0.0/3", "64.0.0.0/2", "128.0.0.0/3",
	"160.0.0.0/5", "168.0.0.0/6", "172.0.0.0/12", "172.32.0.0/11", "172.64.0.0/10",
	"172.128.0.0/9", "173.0.0.0/8", "174.0.0.0/7", "176.0.0.0/4", "192.0.0.0/9",
	"192.128.0.0/11", "192.160.0.0/13", "192.169.0.0/16", "192.170.0.0/15",
	"192.172.0.0/14", "192.176.0.0/12", "192.192.0.0/10", "193.0.0.0/8",
	"194.0.0.0/7", "196.0.0.0/6", "200.0.0.0/5", "208.0.0.0/4",
}

// Android4 is the list the same switch writes on Android (PeerProxy.IPV4_PUBLIC_NETWORKS): 0.0.0.0/8 stays
// in. The app knows its own list only, by its exact prefixes: with Apple4 the switch is not shown at all.
var Android4 = []string{
	"0.0.0.0/5", "8.0.0.0/7", "11.0.0.0/8", "12.0.0.0/6", "16.0.0.0/4", "32.0.0.0/3",
	"64.0.0.0/2", "128.0.0.0/3", "160.0.0.0/5", "168.0.0.0/6", "172.0.0.0/12",
	"172.32.0.0/11", "172.64.0.0/10", "172.128.0.0/9", "173.0.0.0/8", "174.0.0.0/7",
	"176.0.0.0/4", "192.0.0.0/9", "192.128.0.0/11", "192.160.0.0/13", "192.169.0.0/16",
	"192.170.0.0/15", "192.172.0.0/14", "192.176.0.0/12", "192.192.0.0/10",
	"193.0.0.0/8", "194.0.0.0/7", "196.0.0.0/6", "200.0.0.0/5", "208.0.0.0/4",
}

// halves4 and halves6 are everything as two halves: what the Windows app writes for a /0 when it does not
// block what is outside the tunnel. A device's own local network keeps its narrower route.
var (
	halves4 = []string{"0.0.0.0/1", "128.0.0.0/1"}
	halves6 = []string{"::/1", "8000::/1"}
)

// Route is what a device sends into the tunnel, as one of three: "home" (the home alone: its own
// connection carries the rest), "local" (everything but the device's own local network) or "all". It is the
// device's choice, made when it is set up (Offer), inside what its person is permitted: somebody without
// the internet through the tunnel has only the first, whatever their device was set up with, and the home
// alone means nothing for somebody with none of it.
func Route(pt model.Permit, o Offer) string {
	switch {
	case !pt.Internet:
		return "home"
	case o.Home && pt.Home:
		return "home"
	case o.Bypass:
		return "local"
	}
	return "all"
}

// Routes are the choices as a page names them.
var Routes = []string{"all", "local", "home"}

// Routed is an offer with a page's choice of route laid over it.
func (o Offer) Routed(route string) Offer {
	o.Bypass, o.Home = route == "local", route == "home"
	return o
}

// DNS is the DNS servers a device is given. Where it sends the home alone into the tunnel by its own choice
// it keeps its own DNS, as the devices of somebody without the internet through the tunnel always did:
// names asked of the router would come back as addresses only the tunnel carries.
func DNS(m *model.Model, srv *model.Server, p *model.Person, o Offer) []string {
	if p != nil {
		if pt := p.Permit(); pt.Internet && Route(pt, o) == "home" {
			return []string{}
		}
	}
	return m.ClientDNS(srv, p)
}

// AllowedIPs is what a device sends into the tunnel (Route). The home alone: the person's home networks,
// the tunnel network or the router's address, and the DNS. Everything: everything; or, with the device's
// own local network kept outside, the list its app writes for that (o.Target), with every DNS server it is
// given and, for somebody with the home, what the home alone gets. `home` is the home networks the person
// reaches.
//
// What is behind other people's routers is part of what a device reaches: a device that sends only some
// networks into the tunnel gets those too (as the settings have them: which of them the router has taken
// is the router's to know, and a network it has not is dropped there).
func AllowedIPs(m *model.Model, srv *model.Server, p *model.Person, dev *model.Device, home []string, o Offer) []string {
	pt := p.Permit()
	route := Route(pt, o)
	if route == "all" {
		return []string{"0.0.0.0/0", "::/0"}
	}
	reach := func() []string {
		nets := append([]string{}, home...)
		// With devices reaching each other, the whole tunnel network (the router's address is in it);
		// otherwise only the router's own address.
		if srv.DeviceMesh && srv.Subnet != "" {
			nets = append(nets, srv.Subnet)
		} else if a := model.ServerAddress(srv); a != "" {
			nets = append(nets, a+"/32")
		}
		id := ""
		if dev != nil {
			id = dev.ID
		}
		// where the settings say what somebody reaches outright, each single address given to them
		if pt.Exact {
			for _, sid := range pt.Hosts {
				if s := m.Services[sid]; s != nil {
					if _, ok := ipnet.IP(s.Address); ok {
						nets = append(nets, s.Address+"/32")
					}
				}
			}
		}
		return append(nets, m.BehindReach(p, id, m.BehindOf(nil))...)
	}
	dns := DNS(m, srv, p, o)
	if route == "home" {
		nets := reach()
		if len(dns) > 0 && dns[0] != "" {
			nets = append(nets, dns[0]+"/32")
		}
		return ipnet.Collapse(nets)
	}
	if o.legacy {
		nets := append([]string{}, Bypass4...)
		var nets6 []string
		seen6 := map[string]bool{}
		for _, a := range dns {
			if _, ok := ipnet.IP(a); ok {
				nets = append(nets, a+"/32")
			} else if private6(a) && !seen6[a] {
				seen6[a] = true
				nets6 = append(nets6, a+"/128")
			}
		}
		if pt.Home {
			nets = append(nets, reach()...)
		}
		return append(append(ipnet.Collapse(nets), Bypass6...), nets6...)
	}
	// No /0 of either family: the Windows app would block the local network with one.
	if o.Target == "windows" {
		return append(append([]string{}, halves4...), halves6...)
	}
	public := Apple4
	if o.Target == "android" {
		public = Android4
	}
	// Every DNS server stays in the tunnel: a private one left out would be asked on whatever network
	// the device is on (a public one is in the rest, Collapse drops it).
	nets := append([]string{}, public...)
	for _, a := range dns {
		if _, ok := ipnet.IP(a); ok {
			nets = append(nets, a+"/32")
		}
	}
	if pt.Home {
		nets = append(nets, reach()...)
	}
	// IPv6 whole, as both apps leave it. Where the system is not known it may be Windows: two halves there.
	if o.Target == "" {
		return append(ipnet.Collapse(nets), halves6...)
	}
	return append(ipnet.Collapse(nets), "::/0")
}

// ObfNeutral tells whether the disguise's settings change nothing on the wire (plain WireGuard).
func ObfNeutral(o map[string]string) bool {
	for _, k := range ObfKeys {
		v := o[k]
		if v == "" {
			continue
		}
		want := "0"
		switch k {
		case "h1":
			want = "1"
		case "h2":
			want = "2"
		case "h3":
			want = "3"
		case "h4":
			want = "4"
		}
		if v != want {
			return false
		}
	}
	return true
}

// clientObf is the disguise a device's configuration carries. The junk a device sends is its own: within
// the preset's ranges the count and sizes are shifted a little by the device (the same way every time, so
// the configuration keeps its fingerprint), so two phones of one family do not share one profile. What
// the server must agree on stays the server's.
func clientObf(srv *model.Server, dev *model.Device) map[string]string {
	o := map[string]string{}
	for k, v := range srv.Obf {
		o[k] = v
	}
	num := func(s string) (int64, bool) {
		f, ok := model.Number(s)
		return int64(f), ok && s != ""
	}
	jc, ok := num(o["jc"])
	if ObfNeutral(o) || !ok || jc <= 0 {
		return o
	}
	key := srv.ID + "/" + dev.ID + "/" + srv.Obf["h1"]
	seed := int64(2166136261)
	for i := 0; i < len(key); i++ {
		seed = ((seed ^ int64(key[i])) * 16777619) & 0x7fffffff
	}
	pick := func(n int64) int64 {
		seed = (seed*1103515245 + 12345) & 0x7fffffff
		return seed % n
	}
	jmin, _ := num(o["jmin"])
	jmax, _ := num(o["jmax"])
	o["jc"] = strconv.FormatInt(max(1, min(10, jc+pick(3)-1)), 10)
	if jmax > jmin+32 {
		lo := jmin + pick(17)
		hi := jmax - pick(17)
		if hi <= lo {
			hi = lo + 32
		}
		o["jmin"], o["jmax"] = strconv.FormatInt(lo, 10), strconv.FormatInt(hi, 10)
	}
	return o
}

// Amnezia is what the AmneziaVPN key is made of.
type Amnezia struct {
	Host                string            `json:"host"`
	Port                int               `json:"port"`
	MTU                 string            `json:"mtu"`
	DNS                 []string          `json:"dns"`
	AllowedIPs          []string          `json:"allowed_ips"`
	ClientIP            string            `json:"client_ip"`
	ClientPrivKey       string            `json:"client_priv_key"`
	ClientPubKey        string            `json:"client_pub_key"`
	PSKKey              string            `json:"psk_key"`
	ServerPubKey        string            `json:"server_pub_key"`
	PersistentKeepAlive string            `json:"persistent_keep_alive"`
	Obfuscation         map[string]string `json:"obfuscation"`
}

// Config is a device's configuration.
type Config struct {
	Name          string  `json:"name"`
	Person        string  `json:"person"`
	Server        string  `json:"server"`
	Filename      string  `json:"filename"`
	Conf          string  `json:"conf"`
	HasPrivateKey bool    `json:"has_private_key"`
	Amnezia       Amnezia `json:"amnezia"`
}

// ClientConfig is the configuration a device gets now, made as o says, or nil when it has no server.
func ClientConfig(m *model.Model, dev *model.Device, home []string, o Offer) *Config {
	p := m.People[dev.Person]
	if p == nil {
		return nil
	}
	srv := m.Servers[p.Server]
	if srv == nil {
		return nil
	}
	host := m.EndpointHost(srv)
	ep := host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		ep = "[" + host + "]"
	}
	allowed := AllowedIPs(m, srv, p, dev, home, o)
	dns := DNS(m, srv, p, o)
	mtu := model.DeviceMTU(srv, dev)
	priv := dev.PrivateKey
	if priv == "" {
		priv = "<private key stays on your device>"
	}
	lines := []string{"[Interface]", "PrivateKey = " + priv, "Address = " + dev.Address + "/32"}
	if len(dns) > 0 {
		lines = append(lines, "DNS = "+strings.Join(append(append([]string{}, dns...), SearchDomain(m, srv, p, dev, dns)...), ", "))
	}
	lines = append(lines, fmt.Sprintf("MTU = %d", mtu))
	// "Off" is plain WireGuard: neutral values are left out, so any WireGuard app accepts the file.
	obf := clientObf(srv, dev)
	if !ObfNeutral(obf) {
		for _, k := range ObfKeys {
			if obf[k] != "" {
				lines = append(lines, obfConf[k]+" = "+obf[k])
			}
		}
	}
	lines = append(lines, "", "[Peer]", "PublicKey = "+srv.PublicKey)
	if dev.PresharedKey != "" {
		lines = append(lines, "PresharedKey = "+dev.PresharedKey)
	}
	lines = append(lines, "AllowedIPs = "+strings.Join(allowed, ", "), fmt.Sprintf("Endpoint = %s:%d", ep, srv.Port))
	keepalive := ""
	if lo, hi, on := model.KeepaliveRange(srv, dev); on {
		keepalive = strconv.Itoa(lo)
		if hi != lo {
			keepalive = fmt.Sprintf("%d-%d", lo, hi)
		}
		lines = append(lines, "PersistentKeepalive = "+keepalive)
	}
	alive := keepalive
	if alive == "" {
		alive = "0"
	}
	return &Config{
		Name: dev.Name, Person: p.Name, Server: srv.Name,
		// The file name is the tunnel's name in WireGuard apps: the server's.
		Filename:      fileName(srv.Name, o) + ".conf",
		Conf:          strings.Join(lines, "\n") + "\n",
		HasPrivateKey: dev.PrivateKey != "",
		Amnezia: Amnezia{
			Host: host, Port: srv.Port, MTU: strconv.Itoa(mtu), DNS: dns, AllowedIPs: allowed,
			ClientIP: dev.Address, ClientPrivKey: dev.PrivateKey, ClientPubKey: dev.PublicKey,
			PSKKey: dev.PresharedKey, ServerPubKey: srv.PublicKey, PersistentKeepAlive: alive, Obfuscation: obf,
		},
	}
}

// Its own alone, in no fingerprint: the device's private key, and its junk's count and sizes.
var ownLines = []string{"PrivateKey ", "Jc ", "Jmin ", "Jmax "}

// What both ends must agree on, or the device does not connect: its address and keys, the server's port,
// and the disguise's values the server reads packets by (amneziawg-go's README names them server-side: the
// paddings, the packet types, the header protection key, the trailers). Everything else in a configuration
// is the device's own business: with an older value it still connects. Of the endpoint only the port is
// here: a name the admin changed may well still lead to this router, and "it no longer connects" must not
// be said of a device that does.
var wireLines = []string{"Address ", "S1 ", "S2 ", "S3 ", "S4 ", "H1 ", "H2 ", "H3 ", "H4 ", "HeaderProtectionKey ", "RandomTrailers ",
	"PublicKey ", "PresharedKey "}

func starts(line string, any []string) bool {
	for _, k := range any {
		if strings.HasPrefix(line, k) {
			return true
		}
	}
	return false
}

func hashed(lines []string) string {
	h := uint32(2166136261)
	for _, b := range []byte(strings.Join(lines, "\n")) {
		h = (h ^ uint32(b)) * 16777619
	}
	return fmt.Sprintf("%08x", h)
}

// Fingerprint is what a device holds, made as o says, minus what is its own alone: it changes when the
// configuration the device would get now is not the one it was given. "" for a device with no server.
func Fingerprint(m *model.Model, dev *model.Device, home []string, o Offer) string {
	c := ClientConfig(m, dev, home, o)
	if c == nil {
		return ""
	}
	var keep []string
	for _, l := range strings.Split(c.Conf, "\n") {
		if !starts(l, ownLines) {
			keep = append(keep, serversOnly(l))
		}
	}
	return hashed(keep)
}

// SearchDomain is the name a person's devices add to a short one they look up ("nas" asked as "nas.lan"),
// written into the DNS line after the servers, where every AmneziaWG app takes a word that is no address as
// one (Apple's dnsSearch, Android's addDnsSearchDomain, Windows' DNSSearch). Only for someone who reaches the
// home, and only while the router itself answers their names (its address among dns): a resolver elsewhere
// knows no names of this home. None otherwise, and none for a router: its configuration is imported in LuCI,
// whose import takes addresses alone in the DNS line and refuses the whole file for a word there («DNS
// setting is invalid», luci-proto-amneziawg of both builds Dawnline installs from), and a router asks its own
// resolver anyway.
func SearchDomain(m *model.Model, srv *model.Server, p *model.Person, dev *model.Device, dns []string) []string {
	d := strings.TrimSpace(m.Settings.Domain)
	if d == "" || p == nil || !p.Permit().Member || (dev != nil && dev.Kind == "router") {
		return nil
	}
	if a := model.ServerAddress(srv); a == "" || !slices.Contains(dns, a) {
		return nil
	}
	return []string{d}
}

// serversOnly is a configuration's line with its DNS line cut to the servers: a search domain is a
// convenience, and a device without one still reaches every server and every name by its full name, so
// it is never a reason to set a device up again.
func serversOnly(l string) string {
	rest, ok := strings.CutPrefix(l, "DNS = ")
	if !ok {
		return l
	}
	var keep []string
	for _, a := range strings.Split(rest, ", ") {
		if _, err := netip.ParseAddr(a); err == nil {
			keep = append(keep, a)
		}
	}
	return "DNS = " + strings.Join(keep, ", ")
}

// private6 tells whether an IPv6 address is one the earlier list (Bypass6) leaves out: in fc00::/7, fe80::/10
// or ff00::/8. False for anything that is no IPv6 address.
func private6(s string) bool {
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is6() || a.Is4In6() {
		return false
	}
	b := a.As16()
	g := uint16(b[0])<<8 | uint16(b[1])
	return g&0xfe00 == 0xfc00 || g&0xffc0 == 0xfe80 || g&0xff00 == 0xff00
}

// Matches tells whether a device given a configuration with fingerprint fp holds what it would get now. A
// record from before the lists were made per app (LAN Bypass, no app known) matches the list it was given
// then as well: that one still works, and the device is not told to set up again for a list it need not change.
func Matches(fp string, m *model.Model, dev *model.Device, home []string, o Offer) bool {
	if fp == Fingerprint(m, dev, home, o) {
		return true
	}
	if !o.Bypass || o.Target != "" {
		return false
	}
	o.legacy = true
	return fp == Fingerprint(m, dev, home, o)
}

// Wire is the fingerprint of what both ends must agree on (wireLines) and nothing else: while it stands, a
// device with an older configuration still connects. "" for a device with no server.
func Wire(m *model.Model, dev *model.Device) string {
	c := ClientConfig(m, dev, nil, Offer{})
	if c == nil {
		return ""
	}
	var keep []string
	for _, l := range strings.Split(c.Conf, "\n") {
		if starts(l, wireLines) {
			keep = append(keep, l)
		} else if strings.HasPrefix(l, "Endpoint ") {
			keep = append(keep, "Port "+l[strings.LastIndex(l, ":")+1:])
		}
	}
	return hashed(keep)
}

// ServerWire is the fingerprint of a server's side of what both ends must agree on: its key, its port and
// the disguise's shared values. While it stands, whoever connects holds these as they are; the moment it
// moves is when every configuration given before stopped connecting (the watcher notes it), and a device
// that has shaken hands since then holds the new ones, whatever its record says.
func ServerWire(srv *model.Server) string {
	lines := []string{"PublicKey " + srv.PublicKey, "Port " + strconv.Itoa(srv.Port)}
	for _, k := range []string{"s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4", "header_protection_key", "random_trailers"} {
		lines = append(lines, k+" "+srv.Obf[k])
	}
	return hashed(lines)
}

// Cyrillic letters written in Latin, from а (dawnline.util translit).
var cyrillic = []string{"a", "b", "v", "g", "d", "e", "zh", "z", "i", "y", "k", "l", "m", "n", "o", "p", "r", "s", "t", "u",
	"f", "kh", "ts", "ch", "sh", "shch", "", "y", "", "e", "yu", "ya"}
var cyrillicMore = map[rune]string{0x451: "yo", 0x456: "i", 0x457: "yi", 0x454: "ye", 0x491: "g"}

// Translit writes Cyrillic letters in Latin ("Мама" → "mama"); other characters are left alone.
func Translit(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x410 && r <= 0x42f:
			r += 0x20
		case r == 0x401:
			r = 0x451
		case r == 0x406:
			r = 0x456
		case r == 0x407:
			r = 0x457
		case r == 0x404:
			r = 0x454
		case r == 0x490:
			r = 0x491
		}
		if r >= 0x430 && int(r-0x430) < len(cyrillic) {
			b.WriteString(cyrillic[r-0x430])
		} else if t, ok := cyrillicMore[r]; ok {
			b.WriteString(t)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fileName is a server's name as the configuration file's, which the apps call the tunnel by. Plain Latin of
// at most 15 (TunnelName) is what Android and Windows take and nothing else; the Apple apps name a tunnel by
// the file's name whatever it holds and ask only that it is not empty (amneziawg-apple TunnelImporter.swift,
// TunnelsManager.add), so a file made for them carries the server's name as it was written, as the profile's
// tunnel does.
func fileName(name string, o Offer) string {
	if o.Target == "apple" {
		if own := OwnName(name); own != "" {
			return own
		}
	}
	return TunnelName(name)
}

// OwnName is a name as a file may carry it on any system: without what no file's name holds (a slash, a
// colon, the marks Windows refuses, control characters), its blanks single, no dot or blank at either end,
// at most 48 letters. "" when nothing is left.
func OwnName(name string) string {
	var b strings.Builder
	gap := false
	n := 0
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r):
			continue
		case unicode.IsSpace(r):
			gap = b.Len() > 0
			continue
		}
		if n >= 48 {
			break
		}
		if gap {
			b.WriteByte(' ')
			n++
		}
		gap = false
		b.WriteRune(r)
		n++
	}
	return strings.Trim(b.String(), ". ")
}

// Names Windows keeps for devices: no file may be called that.
var winDevices = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true}

// TunnelName is a server's name as a tunnel's (a file's) name: Latin letters and digits, at most 15.
func TunnelName(name string) string {
	var b strings.Builder
	gap := false
	for _, c := range []byte(Translit(name)) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			if gap {
				b.WriteByte('-')
			}
			gap = false
			b.WriteByte(c)
		} else {
			gap = true
		}
	}
	// a gap at either end is trimmed: one before the first letter was written as a dash above
	l := strings.Trim(b.String(), "-")
	if len(l) > 15 {
		l = l[:15]
	}
	l = strings.TrimRight(l, "-")
	low := strings.ToLower(l)
	if l == "" || winDevices[low] || (len(low) == 4 && (strings.HasPrefix(low, "com") || strings.HasPrefix(low, "lpt")) && low[3] >= '1' && low[3] <= '9') {
		return "dawnline"
	}
	return l
}
