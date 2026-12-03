package watch

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/retired"
)

// Knocks with a key the tunnel does not hold: a device that is kept out is shown as trying, one that got
// new keys as still on its old ones, and a key of nobody here goes to the service log once.
func TestKnocksAreToldByWhoKnocks(t *testing.T) {
	s := newStand(t)
	var said []string
	s.w.Said = func(msg, detail, who string) { said = append(said, msg+" | "+detail+" | "+who) }
	// the laptop's old key, from before its new ones; a tablet that was removed
	retired.Add(s.dir+"/run", s.dir+"/data", "OLDLAPTOPKEY", retired.Entry{Device: "laptop", Person: "Anna", Name: "Laptop", At: s.now})
	retired.Add(s.dir+"/run", s.dir+"/data", "GONEKEY", retired.Entry{Person: "Anna", Name: "Tablet", At: s.now})
	s.w.Start()
	// the laptop is in the tunnel; the phone is kept out (its key is not there)
	s.peers[keyLaptop] = awg.Peer{Ifname: "dawn0"}
	s.look()
	view := func() (map[string]int64, map[string]bool) {
		w := s.w.World()
		return w.Knocked, w.OldKey
	}
	if k, o := view(); len(k) != 0 || len(o) != 0 {
		t.Fatalf("nobody knocked yet: %v %v", k, o)
	}
	rev := func() int64 {
		var p struct{ People map[string]int64 }
		s.read("run/presence.json", &p)
		return p.People["anna"]
	}
	before := rev()
	s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: keyPhone, Endpoint: "203.0.113.7:41821"})
	s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: "OLDLAPTOPKEY", Endpoint: "203.0.113.8:500"})
	s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: "GONEKEY", Endpoint: "203.0.113.9:500"})
	s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: "NOBODYSKEY", Endpoint: "[2001:db8::1]:500"})
	// another AmneziaWG interface on the router is not ours
	s.w.Knock(awg.Knock{Ifname: "awg9", PublicKey: "ELSEWHERE", Endpoint: "203.0.113.10:1"})
	s.look()
	k, o := view()
	if k["phone"] != s.now || len(k) != 1 || !o["laptop"] || len(o) != 1 {
		t.Errorf("after the knocks: kept out %v, on old keys %v", k, o)
	}
	if rev() == before {
		t.Error("someone started trying and their pages were not told")
	}
	// where each came from is told, as connections are logged here; the server by its name
	want := []string{"a removed device still tries to connect · Anna · Tablet | 203.0.113.9 | home",
		"a device that is not on the list tried to connect with this server's settings | 2001:db8::1 | home"}
	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Errorf("the service log: %q", said)
	}
	// the same strangers again: nothing more is said that day; the same devices again: no page is told again
	told := rev()
	for i := 0; i < 5; i++ {
		s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: "GONEKEY"})
		s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: keyPhone})
		s.look()
	}
	if len(said) != 2 || rev() != told {
		t.Errorf("repeated knocks: %d lines, revision %d then %d", len(said), told, rev())
	}
	// let in again, the phone is no longer kept out, whatever it did a moment ago
	s.peers[keyPhone] = awg.Peer{Ifname: "dawn0"}
	s.look()
	if k, _ := view(); len(k) != 0 {
		t.Errorf("a device its tunnel holds is shown as kept out: %v", k)
	}
	delete(s.peers, keyPhone)
	// they stop trying: the laptop is no longer "on its old keys", the phone keeps the moment it last tried
	last := s.now - 1
	for i := 0; i < KnockLive+5; i++ {
		s.look()
	}
	if k, o := view(); len(o) != 0 || k["phone"] != last {
		t.Errorf("after they stopped: kept out %v (last tried %d), on old keys %v", k, last, o)
	}
	if rev() == told {
		t.Error("they stopped trying and their pages were not told")
	}
	// someone trying key after key: an hour's lines are held to a few
	said = nil
	for i := 0; i < 3*strangerHour; i++ {
		s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: "KEY" + itoa(int64(i))})
		s.look()
	}
	if len(said) > strangerHour || len(said) == 0 {
		t.Errorf("%d lines about strangers within the hour", len(said))
	}
	// a flood between two looks is held to the queue's length
	for i := 0; i < 10*knockQueue; i++ {
		s.w.Knock(awg.Knock{Ifname: "dawn0", PublicKey: keyPhone})
	}
	if len(s.w.knockQ) != knockQueue {
		t.Errorf("the queue holds %d", len(s.w.knockQ))
	}
}

// When a server's side of what devices share with it changes, the moment is kept: a server first seen has
// none, a change of its port has one, a change of what is the devices' own business has none.
func TestTheMomentAServersSideChanged(t *testing.T) {
	s := newStand(t)
	s.w.Start()
	s.look()
	if w := s.w.World(); len(w.WireSince) != 0 {
		t.Fatalf("a server first seen: %v", w.WireSince)
	}
	rewrite := func(from, to string) {
		raw, _ := os.ReadFile(s.dir + "/config")
		if !strings.Contains(string(raw), from) {
			t.Fatalf("the settings have no %q", from)
		}
		// a later moment for the file, so the watcher sees it changed
		os.WriteFile(s.dir+"/config", []byte(strings.Replace(string(raw), from, to, 1)), 0o600)
		later := time.Unix(s.now+5, 0)
		os.Chtimes(s.dir+"/config", later, later)
		s.now += 5
		s.look()
	}
	rewrite("option name 'Anna'", "option name 'Anna B'")
	if w := s.w.World(); len(w.WireSince) != 0 {
		t.Errorf("a person renamed: %v", w.WireSince)
	}
	rewrite("option subnet '10.77.0.0/24'", "option subnet '10.77.0.0/24'\n\toption port '40123'")
	at := s.w.World().WireSince["home"]
	if at == 0 || at > s.now {
		t.Fatalf("a new port: %d (now %d)", at, s.now)
	}
	var kept map[string]wireMark
	if !s.read("data/wire.json", &kept) || kept["home"].Since != at {
		t.Errorf("what is kept: %v", kept)
	}
	// another watcher (a restart) takes the moment up
	s.w.wire = nil
	rewrite("option name 'Anna B'", "option name 'Anna'")
	if got := s.w.World().WireSince["home"]; got != at {
		t.Errorf("after a restart: %d, not %d", got, at)
	}
}
