package handout

import (
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/model"
)

// The route is the device's choice inside what its person is permitted. A device of somebody with the
// internet and the home, set up to send the home alone, is given exactly what a device of somebody with
// the home alone is given: the same networks, and no DNS of the router's (its own connection carries the
// rest, names too). The choice changes nothing for somebody it does not apply to, and a record from before
// it (no choice kept) makes the configuration it always made.
func TestTheHomeAloneIsTheDevicesChoice(t *testing.T) {
	_, m := fixture(t)
	home := []string{"192.168.77.0/24"}
	var both, lan, net *model.Person
	for _, id := range m.PersonIDs() {
		p := m.People[id]
		if srv := m.Servers[p.Server]; srv == nil || len(p.Devices) == 0 || len(p.HomeNets) > 0 || len(p.Services) > 0 || p.DNSMode == "home" {
			continue
		}
		switch p.Access {
		case "both":
			if both == nil {
				both = p
			}
		case "lan":
			if lan == nil {
				lan = p
			}
		case "internet":
			if net == nil {
				net = p
			}
		}
	}
	if both == nil || lan == nil || net == nil || both.Server != lan.Server {
		t.Fatalf("the fixture: %v %v %v", both, lan, net)
	}
	sent := func(p *model.Person, o Offer) string {
		return strings.Join(AllowedIPs(m, m.Servers[p.Server], p, m.Devices[p.Devices[0]], home, o), ", ")
	}
	dns := func(p *model.Person, o Offer) string {
		c := ClientConfig(m, m.Devices[p.Devices[0]], home, o)
		for _, l := range strings.Split(c.Conf, "\n") {
			if strings.HasPrefix(l, "DNS = ") {
				return l
			}
		}
		return ""
	}
	for _, c := range []struct {
		pt   model.Permit
		o    Offer
		want string
	}{
		{both.Permit(), Offer{}, "all"}, {both.Permit(), Offer{Bypass: true}, "local"}, {both.Permit(), Offer{Home: true}, "home"},
		// the home alone wins where a record holds both
		{both.Permit(), Offer{Home: true, Bypass: true}, "home"},
		// without the internet through the tunnel there is one route
		{lan.Permit(), Offer{}, "home"}, {lan.Permit(), Offer{Bypass: true}, "home"},
		// with none of the home, the home alone would be nothing: everything, or all but the local network
		{net.Permit(), Offer{Home: true}, "all"}, {net.Permit(), Offer{Home: true, Bypass: true}, "local"},
	} {
		if got := Route(c.pt, c.o); got != c.want {
			t.Errorf("%+v with %+v goes %q, want %q", c.pt, c.o, got, c.want)
		}
	}
	if got, want := sent(both, Offer{Home: true}), sent(lan, Offer{}); got != want || strings.Contains(got, "0.0.0.0/0") {
		t.Errorf("the home alone by choice sends %q; somebody with the home alone sends %q", got, want)
	}
	if dns(both, Offer{}) == "" || dns(both, Offer{Home: true}) != "" || dns(lan, Offer{}) != "" {
		t.Errorf("DNS: everything %q, the home alone by choice %q, the home alone %q", dns(both, Offer{}), dns(both, Offer{Home: true}), dns(lan, Offer{}))
	}
	// the choice is part of what the device holds: going to it or from it is a new configuration
	d := m.Devices[both.Devices[0]]
	if Fingerprint(m, d, home, Offer{Home: true}) == Fingerprint(m, d, home, Offer{}) {
		t.Error("the home alone and everything have one fingerprint")
	}
	// and it is nothing where it does not apply
	for _, p := range []*model.Person{lan, net} {
		d := m.Devices[p.Devices[0]]
		if Fingerprint(m, d, home, Offer{Home: true}) != Fingerprint(m, d, home, Offer{}) {
			t.Errorf("%s: a choice that does not apply changed the configuration", p.ID)
		}
	}
	// as a page names it
	if o := (Offer{Bypass: true, Target: "apple"}).Routed("home"); !o.Home || o.Bypass || o.Target != "apple" {
		t.Errorf("routed home: %+v", o)
	}
	if o := (Offer{Home: true}).Routed("local"); o.Home || !o.Bypass {
		t.Errorf("routed local: %+v", o)
	}
	if o := (Offer{Home: true, Bypass: true}).Routed("all"); o.Home || o.Bypass {
		t.Errorf("routed all: %+v", o)
	}
}

// Where the settings say what somebody reaches outright, a configuration that lists its networks names
// each single address given to them by itself; in settings from before that it names the home networks,
// as it always did (the firewall lets the addresses through either way).
func TestSingleAddressesInAConfiguration(t *testing.T) {
	_, m := fixture(t)
	home := []string{"192.168.77.0/24"}
	// somebody with the home alone, given one address of it
	var p *model.Person
	for _, id := range m.PersonIDs() {
		if q := m.People[id]; q.Access == "lan" && len(q.Services) == 0 && len(q.HomeNets) == 0 && len(q.Devices) > 0 && m.Servers[q.Server] != nil {
			p = q
			break
		}
	}
	if p == nil {
		t.Fatal("the fixture has nobody with the home alone")
	}
	m.Services["nas"] = &model.Service{ID: "nas", Name: "NAS", Address: "192.168.77.5"}
	p.Services = []string{"nas"}
	srv, d := m.Servers[p.Server], m.Devices[p.Devices[0]]
	addr := m.Services[p.Services[0]].Address
	old := strings.Join(AllowedIPs(m, srv, p, d, home, Offer{}), ", ")
	if !strings.Contains(old, "192.168.77.0/24") {
		t.Fatalf("before the form: %s", old)
	}
	p.HomeForm = "places"
	p.HomeNets = nil
	// the caller gives the home its configuration names: none now (netview.PersonHome)
	now := strings.Join(AllowedIPs(m, srv, p, d, nil, Offer{}), ", ")
	if !strings.Contains(now, addr+"/32") || strings.Contains(now, "192.168.77.0/24") {
		t.Errorf("with the form: %s (the address is %s)", now, addr)
	}
	// the internet too, and all but the local network: the address is named beside the rest
	p.Access = "internet"
	if got := strings.Join(AllowedIPs(m, srv, p, d, nil, Offer{}), ", "); got != "0.0.0.0/0, ::/0" {
		t.Errorf("with the internet: %s", got)
	}
	if got := strings.Join(AllowedIPs(m, srv, p, d, nil, Offer{Bypass: true, Target: "apple"}), ", "); !strings.Contains(got, addr+"/32") {
		t.Errorf("with the internet, all but the local network: %s", got)
	}
}
