package handout

import (
	"strings"
	"testing"
)

// Who reaches the home and asks the router for names is given its domain to look short names up in; it
// is never a reason to set a device up again, and nobody who asks a resolver elsewhere is given it.
func TestSearchDomain(t *testing.T) {
	_, m := fixture(t)
	given, without := 0, 0
	for _, id := range m.DeviceIDs() {
		d := m.Devices[id]
		p := m.People[d.Person]
		if p == nil || m.Servers[p.Server] == nil {
			continue
		}
		srv := m.Servers[p.Server]
		dns := m.ClientDNS(srv, p)
		cfg := ClientConfig(m, d, nil, Offer{})
		line := ""
		for _, l := range strings.Split(cfg.Conf, "\n") {
			if strings.HasPrefix(l, "DNS = ") {
				line = l
			}
		}
		fp := Fingerprint(m, d, nil, Offer{})
		if len(SearchDomain(m, srv, p, d, dns)) == 0 {
			without++
			if strings.HasSuffix(line, ", lan") {
				t.Errorf("%s is given the home's domain: %s", id, line)
			}
			continue
		}
		given++
		if !p.Permit().Member || !strings.HasSuffix(line, ", lan") || strings.Contains(strings.Join(cfg.Amnezia.DNS, " "), "lan") {
			t.Errorf("%s: %q, servers %v", id, line, cfg.Amnezia.DNS)
		}
		// the same configuration without it: the same fingerprint
		m.Settings.Domain = ""
		if Fingerprint(m, d, nil, Offer{}) != fp {
			t.Errorf("%s would be told to set up again for a search domain", id)
		}
		m.Settings.Domain = "lan"
	}
	// a router's file goes through LuCI's import, which takes addresses alone in the DNS line
	for _, id := range m.DeviceIDs() {
		d := m.Devices[id]
		p := m.People[d.Person]
		if p == nil || m.Servers[p.Server] == nil || !p.Permit().Member {
			continue
		}
		was := d.Kind
		d.Kind = "router"
		if cfg := ClientConfig(m, d, nil, Offer{}); strings.Contains(cfg.Conf, ", lan\n") {
			t.Errorf("%s as a router is given the domain", id)
		}
		d.Kind = was
	}
	if given == 0 || without == 0 {
		t.Errorf("the fixture shows %d with the domain and %d without", given, without)
	}
}
