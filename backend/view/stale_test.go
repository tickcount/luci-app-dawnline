package view

import (
	"os"
	"testing"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/handout"
	"github.com/tickcount/luci-app-dawnline/backend/issued"
	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
	"github.com/tickcount/luci-app-dawnline/backend/usage"
	"github.com/tickcount/luci-app-dawnline/backend/zone"
)

// A configuration that is no longer the one a device would get is told apart from one that no longer
// connects: only a change of what both ends must agree on breaks it, and a record from before that was
// kept (an update from an older version) never says "broken".
func TestStaleAndBroken(t *testing.T) {
	zone.Set(time.UTC)
	text, err := os.ReadFile("testdata/view.uci")
	if err != nil {
		t.Fatal(err)
	}
	c, err := uci.Parse(string(text))
	if err != nil {
		t.Fatal(err)
	}
	load := func() *model.Model { return model.Load(c, nil) }
	m := load()
	dev := m.Devices["a1"]
	srv := m.Servers[m.People[dev.Person].Server]
	given := issued.Entry{FP: handout.Fingerprint(m, dev, nil, handout.Offer{}), Wire: handout.Wire(m, dev), TS: 5}
	show := func(e issued.Entry) Device {
		m := load()
		w := World{M: m, Usage: usage.Empty(), Issued: map[string]issued.Entry{"a1": e}, Now: 1794460039}
		for _, d := range w.PersonOf(m.People[dev.Person], true).Devices {
			if d.ID == "a1" {
				return d
			}
		}
		t.Fatal("the device is not shown")
		return Device{}
	}
	if d := show(given); d.ConfigStale || d.ConfigBroken || d.ConfigIssued != 5 {
		t.Errorf("just given: %+v", d)
	}
	// the device's own business: a new DNS server
	c.SetList(srv.ID, "dns", []string{"9.9.9.9"})
	if d := show(given); !d.ConfigStale || d.ConfigBroken {
		t.Errorf("a new DNS server: stale %v, broken %v", d.ConfigStale, d.ConfigBroken)
	}
	// what both ends must agree on: the port
	c.Set(srv.ID, "port", "40123")
	if d := show(given); !d.ConfigStale || !d.ConfigBroken {
		t.Errorf("a new port: stale %v, broken %v", d.ConfigStale, d.ConfigBroken)
	}
	// it has shaken hands since the server's side changed: it holds the new port, however it came by it
	proven := func(hs, since int64) Device {
		m := load()
		w := World{M: m, Usage: usage.Empty(), Issued: map[string]issued.Entry{"a1": given}, Now: 1794460039,
			WireSince: map[string]int64{srv.ID: since}, Peers: map[string]awg.Peer{dev.PublicKey: {Ifname: "dawn0", Handshake: hs}}}
		for _, d := range w.PersonOf(m.People[dev.Person], true).Devices {
			if d.ID == "a1" {
				return d
			}
		}
		return Device{}
	}
	if d := proven(1794460000, 1794459000); !d.ConfigStale || d.ConfigBroken {
		t.Errorf("connected after the change: stale %v, broken %v", d.ConfigStale, d.ConfigBroken)
	}
	if d := proven(1794458000, 1794459000); !d.ConfigBroken {
		t.Error("its last handshake is from before the change, and it is not told")
	}
	if d := proven(1794460000, 0); !d.ConfigBroken {
		t.Error("when the server's side changed is not known, and a handshake is taken for proof")
	}
	old := given
	old.Wire = ""
	if d := show(old); !d.ConfigStale || d.ConfigBroken {
		t.Errorf("a record from before the second fingerprint: stale %v, broken %v", d.ConfigStale, d.ConfigBroken)
	}
	// how it was made is shown from the record, and a record that only says how is no hand-out yet
	how := issued.Entry{Offer: handout.Offer{Bypass: true}}
	if d := show(how); !d.LanBypass || !d.RoutesListed || d.ConfigStale || d.ConfigIssued != 0 {
		t.Errorf("only how it was made: %+v", d)
	}
	how.Target = "windows"
	if d := show(how); !d.LanBypass || d.RoutesListed {
		t.Errorf("the Windows form names no networks: %+v", d)
	}
}

// A device that was connected when the router's public address changed and has not come back is told so,
// where devices reach the server by a name; one that left before, came back, or holds the address itself
// is not.
func TestStrandedByAChangeOfAddress(t *testing.T) {
	const moved, window = 1_000_000, 190
	for name, c := range map[string]struct {
		hs, now int64
		host    string
		want    bool
	}{
		"connected then, gone since":       {moved - 60, moved + 3600, "vpn.example.org", true},
		"too soon to tell":                 {moved - 60, moved + 300, "vpn.example.org", false},
		"long ago":                         {moved - 60, moved + 4*86400, "vpn.example.org", false},
		"left before the change":           {moved - 4000, moved + 3600, "vpn.example.org", false},
		"came back":                        {moved + 20, moved + 3600, "vpn.example.org", false},
		"never connected":                  {0, moved + 3600, "vpn.example.org", false},
		"the address is in its own config": {moved - 60, moved + 3600, "203.0.113.7", false},
		"an IPv6 address likewise":         {moved - 60, moved + 3600, "2001:db8::1", false},
		"no address at all":                {moved - 60, moved + 3600, "", false},
	} {
		if got := stranded(c.hs, moved, c.now, window, c.host); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if stranded(500, 0, 5000, window, "vpn.example.org") {
		t.Error("no change of address is known, and a device is said to be left behind by one")
	}
}

// A device that got new keys still runs its old configuration for a moment, and knocks with it: that is
// told only once its owner had the time to add the new one, and never once it connected with it.
func TestOldKeysAreToldAfterAWhile(t *testing.T) {
	zone.Set(time.UTC)
	text, err := os.ReadFile("testdata/view.uci")
	if err != nil {
		t.Fatal(err)
	}
	c, err := uci.Parse(string(text))
	if err != nil {
		t.Fatal(err)
	}
	m := model.Load(c, nil)
	const made = 1_794_460_000
	show := func(now int64, hs int64, knocks bool) Device {
		w := World{M: m, Usage: usage.Empty(), Now: now, Reconnect: map[string]float64{"a1": made}, OldKey: map[string]bool{"a1": knocks},
			Peers: map[string]awg.Peer{m.Devices["a1"].PublicKey: {Ifname: "dawn0", Handshake: hs}}}
		for _, d := range w.PersonOf(m.People[m.Devices["a1"].Person], true).Devices {
			if d.ID == "a1" {
				return d
			}
		}
		t.Fatal("the device is not shown")
		return Device{}
	}
	if d := show(made+20, 0, true); !d.SetUpAgain || d.OldKey {
		t.Errorf("seconds after its new keys: set up again %v, told of old keys %v", d.SetUpAgain, d.OldKey)
	}
	if d := show(made+oldKeyAfter, 0, true); !d.SetUpAgain || !d.OldKey {
		t.Errorf("still knocking with the old ones two minutes on: set up again %v, told %v", d.SetUpAgain, d.OldKey)
	}
	if d := show(made+600, 0, false); d.OldKey {
		t.Error("nobody knocks, and old keys are told")
	}
	if d := show(made+600, made+300, true); d.SetUpAgain || d.OldKey {
		t.Errorf("connected with the new ones: set up again %v, told %v", d.SetUpAgain, d.OldKey)
	}
}
