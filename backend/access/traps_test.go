package access

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/handout"
	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/netview"
	"github.com/tickcount/luci-app-dawnline/backend/nft"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
)

// Settings where «nothing is left after reading» must not be taken for «nothing was set»: each of these
// would let somebody reach more if a list that came out empty were read as no list at all. Held on the
// firewall's sets, on what a configuration sends into the tunnel and on «Check access» together, so the
// three cannot part ways over them.
//
//	gone   home only, with one home service that was since removed: nothing at home
//	stale  home and internet, limited to a home network the router no longer has: part of home, no network
//	spare  home and internet, with a home service left from when they were home only: the whole home
//	both   home only, with a home service and a picked network: the service alone
func TestListsThatCameOutEmptyAreNotNoLists(t *testing.T) {
	text, _ := os.ReadFile("testdata/access.uci")
	c, err := uci.Parse(string(text))
	if err != nil {
		t.Fatal(err)
	}
	c.Add("service", "share")
	c.Set("share", "name", "Share")
	c.Set("share", "address", "192.168.77.9")
	c.SetList("share", "port", []string{"445"})
	c.Add("service", "cabinet")
	c.Set("cabinet", "name", "Cabinet")
	c.Set("cabinet", "address", "192.168.99.9")
	people := []struct {
		id, access, address string
		services, nets      []string
		// home is the `home` option, where the settings say how much of the home outright
		home string
	}{
		{"gone", "lan", "10.77.0.21", []string{"removed"}, nil, ""},
		{"stale", "both", "10.77.0.22", nil, []string{"eth9"}, ""},
		{"spare", "both", "10.77.0.23", []string{"share"}, nil, ""},
		{"both", "lan", "10.77.0.24", []string{"share"}, []string{"br-lan"}, ""},
		// a service whose address is in no home network of the server
		{"far", "lan", "10.77.0.25", []string{"cabinet"}, nil, ""},
		// the settings say it outright: the internet with one address at home (written "internet", so that an
		// older build gives none of the home), and a picked network with an address outside it
		{"nethost", "internet", "10.77.0.26", []string{"share"}, nil, "places"},
		{"mixed", "lan", "10.77.0.27", []string{"cam"}, []string{"br-lan"}, "places"},
	}
	for _, p := range people {
		c.Add("person", p.id)
		c.Set(p.id, "server", "home")
		c.Set(p.id, "name", strings.ToUpper(p.id[:1])+p.id[1:])
		c.Set(p.id, "access", p.access)
		if p.home != "" {
			c.Set(p.id, "home", p.home)
		}
		if p.services != nil {
			c.SetList(p.id, "service", p.services)
		}
		if p.nets != nil {
			c.SetList(p.id, "home_net", p.nets)
		}
		d := "d" + p.id
		c.Add("device", d)
		c.Set(d, "person", p.id)
		c.Set(d, "name", "Phone")
		c.Set(d, "address", p.address)
		c.Set(d, "public_key", strings.Repeat(p.id[:1], 42)+"A=")
	}
	m := model.Load(c, nil)
	raw, err := os.ReadFile("../netview/testdata/trace.json")
	if err != nil {
		t.Fatal(err)
	}
	var router struct {
		Routes   json.RawMessage         `json:"routes"`
		Addrs    json.RawMessage         `json:"addrs"`
		Firewall string                  `json:"firewall"`
		Links    map[string]netview.Link `json:"links"`
	}
	if err := json.Unmarshal(raw, &router); err != nil {
		t.Fatal(err)
	}
	fw, _ := uci.Parse(router.Firewall)
	snap := netview.Take(netview.Sources{Routes: func() []byte { return router.Routes }, Addrs: func() []byte { return router.Addrs },
		Links: func() map[string]netview.Link { return router.Links }, Zones: func() netview.Zones { return netview.ZonesOf(fw) }})
	states, peers := map[string]string{}, map[string]awg.Peer{}
	for _, id := range m.PersonIDs() {
		states[id] = "active"
	}
	for _, id := range m.DeviceIDs() {
		peers[m.Devices[id].PublicKey] = awg.Peer{Handshake: 1700000000}
	}
	sets := nft.AccessSets(m, states, snap)
	// the sets a tunnel address is in, each with what stands beside the address there
	in := func(address string) string {
		var out []string
		for _, name := range nft.Names {
			for _, x := range sets[name] {
				if x == address || strings.HasPrefix(x, address+" . ") {
					out = append(out, strings.TrimSpace(name+" "+strings.TrimPrefix(strings.TrimPrefix(x, address), " . ")))
				}
			}
		}
		return strings.Join(out, " | ")
	}
	ctx := Ctx{States: states, Peers: peers, Snap: snap, Online: func(*model.Device, awg.Peer) bool { return true }}
	reaches := func(from, to string) bool {
		ok, _, err := Check(m, from, to, ctx)
		if err != nil {
			t.Fatalf("%s → %s: %v", from, to, err)
		}
		return ok
	}
	sent := func(id string) string {
		d := m.Devices["d"+id]
		p := m.People[id]
		srv := m.Servers[p.Server]
		return strings.Join(handout.AllowedIPs(m, srv, p, d, snap.PersonHome(srv, p), handout.Offer{}), ", ")
	}
	for _, want := range []struct {
		id, sets, sent string
		// a host in the home network they picked or that is all they have, the service's own address and
		// port, another port there, the internet, and the home host calling the device
		host, service, port, internet, called bool
	}{
		{"gone", "", "10.77.0.0/24, 192.168.50.0/24, 192.168.77.0/24", false, false, false, true, false},
		{"stale", "lan_ok | inet_ok", "0.0.0.0/0, ::/0", false, false, false, true, false},
		{"spare", "lan_ok | lan_all | inet_ok", "0.0.0.0/0, ::/0", true, true, true, true, true},
		{"both", "svc_ok 192.168.77.9 . 445", "10.77.0.0/24, 192.168.77.0/24", false, true, false, true, false},
		// the internet and one address: everything goes into the tunnel, the firewall lets the address and the
		// internet through, and nothing else of the home
		{"nethost", "inet_ok | svc_ok 192.168.77.9 . 445", "0.0.0.0/0, ::/0", false, true, false, true, false},
		// part of home on the picked network, and the one address beside it: named in the configuration by itself
		{"mixed", "lan_ok | lan_part 192.168.77.0/24 | svc_host 192.168.50.30", "10.77.0.0/24, 192.168.50.30/32, 192.168.77.0/24", true, true, true, true, true},
	} {
		d := "d" + want.id
		got := []bool{reaches(d, "192.168.77.20"), reaches(d, "192.168.77.9:445"), reaches(d, "192.168.77.9:22"), reaches(d, "1.1.1.1"), reaches("192.168.77.20", d)}
		if in(m.Devices[d].Address) != want.sets {
			t.Errorf("%s is in the sets %q, want %q", want.id, in(m.Devices[d].Address), want.sets)
		}
		if sent(want.id) != want.sent {
			t.Errorf("%s sends %q into the tunnel, want %q", want.id, sent(want.id), want.sent)
		}
		if w := []bool{want.host, want.service, want.port, want.internet, want.called}; !reflect.DeepEqual(got, w) {
			t.Errorf("%s: a home host, the service, another port of it, the internet, called from home: %v, want %v", want.id, got, w)
		}
	}
	// A single address is let through wherever it is: the firewall holds the address, with no home network
	// around it, and «Check access» says the same, down to what stops it in fact (the device's own
	// configuration, which names the home networks alone).
	if got := in("10.77.0.25"); got != "svc_host 192.168.99.9" {
		t.Errorf("far is in the sets %q", got)
	}
	_, steps, _ := Check(m, "dfar", "192.168.99.9", ctx)
	var said []string
	for _, s := range steps {
		said = append(said, map[bool]string{true: "+ ", false: "- "}[s.OK]+s.Title)
	}
	if got, want := strings.Join(said, " | "), "+ Far is active | + 192.168.99.9 is Cabinet, one of Far's home services | - Its configuration doesn't send it to the router | + Dawnline lets it through"; got != want {
		t.Errorf("a service outside the home networks:\n %s\nwant\n %s", got, want)
	}
	// the address beside the picked network is reached, its neighbours are not; and the router is not for
	// somebody with single addresses alone, the internet or not
	if !reaches("dmixed", "192.168.50.30") || reaches("dmixed", "192.168.50.40") {
		t.Errorf("mixed: the address beside the network %v, its neighbour %v", reaches("dmixed", "192.168.50.30"), reaches("dmixed", "192.168.50.40"))
	}
	if reaches("dnethost", "192.168.77.1:22") || !reaches("dnethost", "192.168.77.1:53") {
		t.Errorf("nethost and the router: its SSH %v, its DNS %v", reaches("dnethost", "192.168.77.1:22"), reaches("dnethost", "192.168.77.1:53"))
	}
	// who reaches what, as the settings page is told: a row for each kind of permission people have
	var rows []string
	for _, r := range Summary(m, m.Servers["home"]) {
		home := "-"
		if r.Home != nil {
			home = *r.Home
		}
		rows = append(rows, fmt.Sprintf("%s×%d %s %s %s %s", r.Access, r.People, r.Internet, home, r.Router, r.Each))
	}
	// Clara; Dima and mixed with a picked network; Eva, gone, both and far with single addresses; Anna, Boris,
	// Fedor, Gleb and spare with the whole home; Nora and stale with picked networks; nethost with the internet
	// and one address
	want := []string{"internet×1 direct - dns no", "lan×2 own some some own", "lan×4 own services dns no", "both×5 direct all all own",
		"both×2 direct some some own", "both×1 direct services dns no"}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("the server's summary:\n %s\nwant\n %s", strings.Join(rows, "\n "), strings.Join(want, "\n "))
	}
	// a kind nobody has is still a row
	if rows := Summary(m, m.Servers["cabin"]); len(rows) != 3 || rows[0].Access != "internet" || rows[0].People != 0 || rows[1].Home == nil || *rows[1].Home != "all" {
		t.Errorf("a server with two people: %+v", rows)
	}
}
