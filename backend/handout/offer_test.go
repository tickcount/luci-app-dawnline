package handout

import (
	"os"
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
)

func fixture(t *testing.T) (*uci.Config, *model.Model) {
	t.Helper()
	text, err := os.ReadFile("testdata/conf.uci")
	if err != nil {
		t.Fatal(err)
	}
	c, err := uci.Parse(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return c, model.Load(c, nil)
}

// person is someone of the fixture with this access and a device, on a server that hands out a DNS server.
func person(t *testing.T, m *model.Model, access string) (*model.Server, *model.Person, *model.Device) {
	t.Helper()
	for _, id := range m.PersonIDs() {
		p := m.People[id]
		srv := m.Servers[p.Server]
		if p.Access != access || srv == nil || len(p.Devices) == 0 || len(m.ClientDNS(srv, p)) == 0 {
			continue
		}
		return srv, p, m.Devices[p.Devices[0]]
	}
	t.Fatalf("the fixture has nobody with access %q", access)
	return nil, nil, nil
}

// What each app does with a list is in its own code (the comments on Targets say where). A configuration
// with LAN Bypass must turn out so that the app's own switch reads it, and so that no app blocks the local
// network it was asked to leave reachable.
func TestBypassAsEachAppWritesIt(t *testing.T) {
	_, m := fixture(t)
	home := []string{"192.168.50.0/24"}
	for _, access := range []string{"internet", "both"} {
		srv, p, dev := person(t, m, access)
		has := func(list []string, x string) bool {
			for _, v := range list {
				if v == x {
					return true
				}
			}
			return false
		}
		zero := func(list []string) string {
			for _, v := range list {
				if strings.HasSuffix(v, "/0") {
					return v
				}
			}
			return ""
		}
		// Apple and Android: every prefix of the app's own list, as it writes them, whatever else is added
		for target, own := range map[string][]string{"apple": Apple4, "android": Android4} {
			got := AllowedIPs(m, srv, p, dev, home, Offer{Bypass: true, Target: target})
			for _, x := range own {
				if !has(got, x) {
					t.Errorf("%s, %s: %s of the app's list is not in %v", access, target, x, got)
				}
			}
			if has(got, "0.0.0.0/0") {
				t.Errorf("%s, %s: everything is sent into the tunnel: %v", access, target, got)
			}
			if access == "both" && !has(got, home[0]) {
				t.Errorf("%s, %s: the home network is not named: %v", access, target, got)
			}
		}
		// Windows, and where the system is not known (it may be Windows): no /0 of either family
		for _, target := range []string{"windows", ""} {
			got := AllowedIPs(m, srv, p, dev, home, Offer{Bypass: true, Target: target})
			if z := zero(got); z != "" {
				t.Errorf("%s, %q: %s would have the Windows app block the local network: %v", access, target, z, got)
			}
		}
		if got := AllowedIPs(m, srv, p, dev, home, Offer{Bypass: true, Target: "windows"}); strings.Join(got, ", ") != "0.0.0.0/1, 128.0.0.0/1, ::/1, 8000::/1" {
			t.Errorf("%s: the Windows form is its own two halves: %v", access, got)
		}
		// without it, everything, for every system
		for _, target := range append([]string{""}, Targets...) {
			if got := AllowedIPs(m, srv, p, dev, home, Offer{Target: target}); strings.Join(got, ", ") != "0.0.0.0/0, ::/0" {
				t.Errorf("%s, %q, no bypass: %v", access, target, got)
			}
		}
	}
	if (Offer{Bypass: true, Target: "windows"}).Lists() || !(Offer{Bypass: true}).Lists() || (Offer{Target: "apple"}).Lists() {
		t.Error("Lists: only a bypass list names its networks, and the Windows form is none")
	}
	if TargetOf("windows") != "windows" || TargetOf("Windows") != "" || TargetOf("ios") != "" {
		t.Error("TargetOf takes the names of Targets and nothing else")
	}
}

// What a device must share with the server to connect has a fingerprint of its own: it moves with the
// server's port, keys and the disguise's shared values, and stays for what is the device's own business.
func TestWireIsWhatMustMatch(t *testing.T) {
	c, m := fixture(t)
	srv, _, dev := person(t, m, "both")
	wire := func() string { return Wire(model.Load(c, nil), dev) }
	full := func() string { return Fingerprint(model.Load(c, nil), dev, nil, Offer{}) }
	was, all := wire(), full()
	if was == "" || was == all {
		t.Fatalf("the two fingerprints: %q and %q", was, all)
	}
	// the device's own business
	for key, value := range map[string]string{"keepalive": "41", "i1": "<r 20>", "jc": "7", "endpoint": "other.example.org"} {
		old, had := c.Section(srv.ID).Get(key)
		c.Set(srv.ID, key, value)
		if wire() != was {
			t.Errorf("%s is the device's own: the device still connects with the old one", key)
		}
		if key != "jc" && full() == all {
			t.Errorf("%s changed and the configuration is said to be the same", key)
		}
		if had {
			c.Set(srv.ID, key, old)
		} else {
			c.Delete(srv.ID, key)
		}
	}
	// what both ends must agree on
	for key, value := range map[string]string{"port": "40123", "h1": "77", "s1": "33", "public_key": "b3RoZXJvdGhlcm90aGVyb3RoZXJvdGhlcm90aGVyb3Q="} {
		old, had := c.Section(srv.ID).Get(key)
		c.Set(srv.ID, key, value)
		if wire() == was {
			t.Errorf("%s changed: the device no longer connects, and is not told", key)
		}
		if had {
			c.Set(srv.ID, key, old)
		} else {
			c.Delete(srv.ID, key)
		}
	}
	if wire() != was || full() != all {
		t.Error("the fixture did not come back as it was")
	}
}

// A device given its LAN Bypass list before the lists were made per app still holds what it would get: the
// fingerprints are the ones the code of then gave these devices (frozen), and they match while no app is
// known; once the app is known (a new hand-out), only its own list does.
func TestEarlierBypassListStillMatches(t *testing.T) {
	_, m := fixture(t)
	home := []string{"192.168.77.0/24"}
	for id, then := range map[string]string{"d_j_both_1": "172e274e", "d_p_both_1": "f14dd099", "d_p_net_1": "e45e89f4"} {
		d := m.Devices[id]
		if !Matches(then, m, d, home, Offer{Bypass: true}) {
			t.Errorf("%s: the list it was given is called old", id)
		}
		if Matches(then, m, d, home, Offer{Bypass: true, Target: "apple"}) || Matches(then, m, d, home, Offer{}) {
			t.Errorf("%s: the list of then stands for another way of making it", id)
		}
		if !Matches(Fingerprint(m, d, home, Offer{Bypass: true}), m, d, home, Offer{Bypass: true}) {
			t.Errorf("%s: today's list does not match itself", id)
		}
	}
}

// The file is named for the app that takes it: plain Latin of at most 15 for Android and Windows (and where
// the app is not known), the server's own name for the Apple apps, which call the tunnel by it.
func TestFileNameForItsApp(t *testing.T) {
	_, m := fixture(t)
	_, _, dev := person(t, m, "both")
	srv := m.Servers[m.People[dev.Person].Server]
	srv.Name = "  Дом на море:  2/3 \t"
	for target, want := range map[string]string{"apple": "Дом на море 23.conf", "android": "dom-na-more-2-3.conf", "windows": "dom-na-more-2-3.conf", "": "dom-na-more-2-3.conf"} {
		if got := ClientConfig(m, dev, nil, Offer{Target: target}).Filename; got != want {
			t.Errorf("for %q the file is %q, not %q", target, got, want)
		}
	}
	// nothing left of the name: the plain one, never an empty file name
	srv.Name = " ../: "
	if got := ClientConfig(m, dev, nil, Offer{Target: "apple"}).Filename; got != "dawnline.conf" {
		t.Errorf("a name of marks alone: %q", got)
	}
	if got := OwnName(strings.Repeat("я", 80)); len([]rune(got)) != 48 {
		t.Errorf("a long name is cut to %d", len([]rune(got)))
	}
}
