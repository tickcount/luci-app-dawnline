package handout

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// A configuration as an Apple configuration profile (.mobileconfig) for the AmneziaWG app on an iPhone or
// an iPad. A profile holds what a .conf cannot: when the tunnel turns on by itself (on-demand rules), which
// iOS then follows on its own. Installed again, it takes the place of the one before it (the same payload
// identifier), where a file would be a second tunnel of the same name.
//
// The format is the app's own (amneziawg-apple, MOBILECONFIG.md): a VPN payload whose VPNSubType is the
// app's bundle identifier and whose VendorConfig carries the wg-quick text; the app takes it up the first
// time it is opened after the install. The on-demand rules are written exactly as the app writes them for
// the same choice (ActivateOnDemandOption.swift), so its own screen shows them as what they are: any other
// shape works as well, and shows there as "off". Whether the app may change a tunnel a profile installed is
// not known from its code; iOS's own switch for it is Settings › VPN › Connect On Demand.

const (
	// AppleApp is the AmneziaWG app's bundle identifier, on iOS and macOS alike (the App Store's).
	AppleApp = "org.amnezia.awg"
	// ProfileType is what a profile is served as: Safari hands it to Settings by this type.
	ProfileType = "application/x-apple-aspen-config"
)

// Auto is where a tunnel turns on by itself. Neither: it does not, and no profile is needed.
type Auto struct {
	// Wifi: on Wi-Fi, but for the networks named in Home (none named: on every Wi-Fi network).
	Wifi bool
	// Cell: on the network that is not Wi-Fi: mobile data on an iPhone or an iPad, a cable on a Mac.
	Cell bool
	// Mac: the profile is for the Mac app, whose other network is a cable (Ethernet): the app's own
	// rules use the same shapes with that one in mobile data's place (ActivateOnDemandOption.swift).
	Mac bool
	// Home is Wi-Fi networks, by name, where the tunnel stays off. The portal names none: the router's own
	// Wi-Fi is not the home of whoever holds a link, and theirs is not known on the router.
	Home []string
}

// rule is one on-demand rule: what to do, on which kind of network ("" any), on which Wi-Fi networks.
type rule struct {
	action, on string
	ssids      []string
}

// rules is the on-demand rules of a choice, in the shapes the app itself makes (and so recognises):
//
//	Wi-Fi but home, and mobile   disconnect on the home networks, connect on Wi-Fi, connect on mobile data
//	Wi-Fi but home, not mobile   disconnect on the home networks, connect on Wi-Fi, disconnect on mobile data
//	every Wi-Fi, and mobile      connect, on anything
//	every Wi-Fi, not mobile      connect on Wi-Fi, disconnect on mobile data
//	mobile alone                 connect on mobile data, disconnect on Wi-Fi
//
// On a Mac a cable stands where mobile data does.
func (a Auto) rules() []rule {
	wifi, cell := "WiFi", "Cellular"
	if a.Mac {
		cell = "Ethernet"
	}
	mobile := rule{action: "Disconnect", on: cell}
	if a.Cell {
		mobile.action = "Connect"
	}
	switch {
	case a.Wifi && len(a.Home) > 0:
		return []rule{{"Disconnect", wifi, a.Home}, {"Connect", wifi, nil}, mobile}
	case a.Wifi && a.Cell:
		return []rule{{"Connect", "", nil}}
	case a.Wifi:
		return []rule{{"Connect", wifi, nil}, mobile}
	case a.Cell:
		return []rule{mobile, {"Disconnect", wifi, nil}}
	}
	return nil
}

var xmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// uuidOf is a UUID made from a name, the same one each time: a profile made again for the same device is
// the same profile to iOS.
func uuidOf(name string) string {
	h := sha256.Sum256([]byte("dawnline/" + name))
	h[6] = h[6]&0x0f | 0x40
	h[8] = h[8]&0x3f | 0x80
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16]))
}

// identifier is a reverse-DNS name for a device's profile: letters, digits, dots and dashes only.
func identifier(device string) string {
	var b strings.Builder
	for _, c := range []byte(device) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	return "org.dawnline.device." + b.String()
}

// Profile is a device's configuration as a profile, with where it turns on by itself; nil when it turns on
// nowhere by itself (that is the file's job), or the configuration has no private key to carry. `device` is
// the device's id: its profile's name to iOS, so a later one replaces this one. `about` is what iOS shows
// under the profile's name, as it is installed and in Settings ever after: said by whoever knows the
// reader's language; none: whose device it is.
func Profile(c *Config, device string, a Auto, about string) []byte {
	rs := a.rules()
	if c == nil || !c.HasPrivateKey || len(rs) == 0 {
		return nil
	}
	// The server's name as its owner wrote it: what Settings lists the profile and its VPN under, and the
	// tunnel's name in the app. A file's name has to be plain Latin for the other systems' sake
	// (TunnelName); a profile is no file, and the Apple app asks of a name only that it is not empty.
	tunnel := strings.TrimSpace(c.Server)
	if tunnel == "" {
		tunnel = strings.TrimSuffix(c.Filename, ".conf")
	}
	id := identifier(device)
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	str := func(indent, key, value string) {
		w("%s<key>%s</key>\n%s<string>%s</string>\n", indent, key, indent, xmlText.Replace(value))
	}
	w("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	w("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	w("<plist version=\"1.0\">\n<dict>\n")
	str("\t", "PayloadDisplayName", tunnel)
	if strings.TrimSpace(about) == "" {
		about = c.Name + " · " + c.Person
	}
	str("\t", "PayloadDescription", about)
	str("\t", "PayloadType", "Configuration")
	w("\t<key>PayloadVersion</key>\n\t<integer>1</integer>\n")
	str("\t", "PayloadIdentifier", id)
	str("\t", "PayloadUUID", uuidOf(id))
	w("\t<key>PayloadContent</key>\n\t<array>\n\t\t<dict>\n")
	str("\t\t\t", "PayloadDisplayName", "VPN")
	str("\t\t\t", "PayloadType", "com.apple.vpn.managed")
	w("\t\t\t<key>PayloadVersion</key>\n\t\t\t<integer>1</integer>\n")
	str("\t\t\t", "PayloadIdentifier", id+".tunnel")
	str("\t\t\t", "PayloadUUID", uuidOf(id+".tunnel"))
	str("\t\t\t", "UserDefinedName", tunnel)
	str("\t\t\t", "VPNType", "VPN")
	str("\t\t\t", "VPNSubType", AppleApp)
	w("\t\t\t<key>VendorConfig</key>\n\t\t\t<dict>\n")
	str("\t\t\t\t", "WgQuickConfig", c.Conf)
	w("\t\t\t</dict>\n\t\t\t<key>VPN</key>\n\t\t\t<dict>\n")
	str("\t\t\t\t", "RemoteAddress", fmt.Sprintf("%s:%d", c.Amnezia.Host, c.Amnezia.Port))
	str("\t\t\t\t", "AuthenticationMethod", "Password")
	// The on-demand keys belong to the VPN dictionary, beside the server's address (Apple's Device
	// Management reference, VPN.VPN: OnDemandEnabled, OnDemandRules). At the payload's own level iOS
	// installs the profile and never turns the tunnel on.
	w("\t\t\t\t<key>OnDemandEnabled</key>\n\t\t\t\t<integer>1</integer>\n")
	w("\t\t\t\t<key>OnDemandRules</key>\n\t\t\t\t<array>\n")
	for _, r := range rs {
		w("\t\t\t\t\t<dict>\n")
		str("\t\t\t\t\t\t", "Action", r.action)
		if r.on != "" {
			str("\t\t\t\t\t\t", "InterfaceTypeMatch", r.on)
		}
		if len(r.ssids) > 0 {
			w("\t\t\t\t\t\t<key>SSIDMatch</key>\n\t\t\t\t\t\t<array>\n")
			for _, s := range r.ssids {
				w("\t\t\t\t\t\t\t<string>%s</string>\n", xmlText.Replace(s))
			}
			w("\t\t\t\t\t\t</array>\n")
		}
		w("\t\t\t\t\t</dict>\n")
	}
	w("\t\t\t\t</array>\n\t\t\t</dict>\n\t\t</dict>\n\t</array>\n</dict>\n</plist>\n")
	return []byte(b.String())
}
