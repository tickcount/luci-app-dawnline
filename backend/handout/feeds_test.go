package handout

import (
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/model"
)

// Which of its server's settings a device's configuration says, found by trying each: the pages count the
// devices that fetch again after a change with this answer and keep no rule of their own. What decides is
// whatever the configuration is made from: the device's own values, what it is, its person's access, the
// route it was set up with and the networks picked for its person.
func TestWhatAConfigurationSaysOfItsServer(t *testing.T) {
	_, m := fixture(t)
	home := []string{"192.168.77.0/24"}
	pick := func(access string) (*model.Person, *model.Device) {
		for _, id := range m.PersonIDs() {
			p := m.People[id]
			if p.Access == access && len(p.Devices) > 0 && m.Servers[p.Server] != nil && len(p.HomeNets) == 0 && len(p.Services) == 0 && p.DNSMode != "home" {
				return p, m.Devices[p.Devices[0]]
			}
		}
		t.Fatalf("the fixture has nobody with access %q", access)
		return nil, nil
	}
	says := func(d *model.Device, all bool, o Offer) string {
		return strings.Join(Feeds(m, d, home, all, o), " ")
	}
	_, net := pick("internet")
	_, both := pick("both")
	_, lan := pick("lan")
	// a computer, with nothing of its own
	for _, d := range []*model.Device{net, both, lan} {
		d.Kind, d.MTU, d.Keepalive = "computer", 0, nil
	}
	for _, c := range []struct {
		what string
		d    *model.Device
		all  bool
		o    Offer
		want string
	}{
		// everything through the tunnel: the link's values and the DNS, no network by name
		{"the internet alone", net, true, Offer{}, "mtu keepalive dns"},
		{"the internet and the home, everything through the tunnel", both, true, Offer{}, "mtu keepalive dns"},
		// all but its own local network: the home's networks are named, and the tunnel's
		{"the internet and the home, all but the local network", both, true, Offer{Bypass: true, Target: "apple"}, "mtu keepalive dns routes home"},
		// with networks picked for its person, the server's own list is not what it names
		{"the same with picked networks", both, false, Offer{Bypass: true, Target: "apple"}, "mtu keepalive dns routes"},
		// the home alone, by the person's access or by the device's choice: no DNS of the server's
		{"the home alone", lan, true, Offer{}, "mtu keepalive routes home"},
		{"the home alone by the device's choice", both, true, Offer{Home: true}, "mtu keepalive routes home"},
	} {
		if got := says(c.d, c.all, c.o); got != c.want {
			t.Errorf("%s says %q, want %q", c.what, got, c.want)
		}
	}
	// its own MTU and keep-alive win over the server's
	both.MTU = 1400
	seven := 7
	both.Keepalive = &seven
	if got := says(both, true, Offer{}); got != "dns" {
		t.Errorf("with its own MTU and keep-alive it says %q", got)
	}
	// a phone's MTU is held at 1280 whatever the tunnel's is: the server's value is not in what it holds
	both.MTU, both.Keepalive, both.Kind = 0, nil, "phone"
	if got := says(both, true, Offer{}); got != "keepalive dns" {
		t.Errorf("a phone says %q", got)
	}
	// nothing was changed by asking
	if srv := m.Servers[m.People[both.Person].Server]; srv.DNS != nil && len(srv.DNS) > 0 && srv.DNS[0] == "192.0.2.53" {
		t.Error("the settings were changed by the trial")
	}
}
