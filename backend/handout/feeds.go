package handout

import "github.com/tickcount/luci-app-dawnline/backend/model"

// Scopes are the settings of a server that a device's configuration may say, each a kind of change on the
// settings pages: the tunnel's MTU, its keep-alive, the DNS servers, who reaches whose devices ("routes":
// the tunnel network or the router's address among the networks it names), and the server's home networks.
var Scopes = []string{"mtu", "keepalive", "dns", "routes", "home"}

// Feeds is the scopes a device's configuration says: a change of that setting on its server rewrites what
// the device holds, so it fetches again. Found by trying: the setting is changed in a copy of the settings
// and the configuration made again, as o says (how this device's was made). No rule is written here or on
// the pages for which device says what; whatever the configuration is made from decides, the device's own
// MTU, its person's access, its route and its picked networks alike. Two values are tried for each, so that
// one which happens to be what the device has already is not taken for «never says it».
//
// home is the home networks its configuration names; homeAll, that they are the server's own list (not
// networks picked for its person), so a change of the server's home networks is a change of them.
func Feeds(m *model.Model, dev *model.Device, home []string, homeAll bool, o Offer) []string {
	p := m.People[dev.Person]
	if p == nil {
		return nil
	}
	srv := m.Servers[p.Server]
	if srv == nil {
		return nil
	}
	now := Fingerprint(m, dev, home, o)
	// with changes the settings as a server of its own in a copy of the model, and tells whether the
	// configuration came out another
	with := func(change func(s *model.Server), nets []string) bool {
		copied := *m
		copied.Servers = make(map[string]*model.Server, len(m.Servers))
		for id, s := range m.Servers {
			copied.Servers[id] = s
		}
		s := *srv
		change(&s)
		copied.Servers[srv.ID] = &s
		return Fingerprint(&copied, dev, nets, o) != now
	}
	either := func(a, b func(s *model.Server)) bool { return with(a, home) || with(b, home) }
	var out []string
	if either(func(s *model.Server) { s.MTU = 1300 }, func(s *model.Server) { s.MTU = 1420 }) {
		out = append(out, "mtu")
	}
	if either(func(s *model.Server) { s.Keepalive = 13 }, func(s *model.Server) { s.Keepalive = 27 }) {
		out = append(out, "keepalive")
	}
	if either(func(s *model.Server) { s.DNS = []string{"192.0.2.53"} }, func(s *model.Server) { s.DNS = []string{"192.0.2.54"} }) {
		out = append(out, "dns")
	}
	// apart and together: a device that lists its networks names the tunnel network only while devices reach
	// each other, and with it what is behind the routers it reaches
	apart := func(s *model.Server) { s.Mesh, s.DeviceMesh = "off", false }
	together := func(s *model.Server) { s.Mesh, s.DeviceMesh = "all", true }
	if either(apart, together) {
		out = append(out, "routes")
	}
	// one more home network, a private one: a public range is in a list that sends everything but local
	// networks already, and adding it there would change nothing
	if homeAll && with(func(*model.Server) {}, append(append([]string{}, home...), "172.31.213.0/24")) {
		out = append(out, "home")
	}
	return out
}
