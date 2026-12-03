package watch

import (
	"fmt"
	"os"
	"strings"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/retired"
)

// Knocks: devices that try to connect with a key no tunnel holds. The module tells of each (awg.Knock) the
// moment it reads their handshake; a tunnel's counters never show them, since there is no peer to count
// for. Three kinds are told apart:
//
//   - a device of the settings that is kept out (its person is paused, past their end date or over a total
//     limit; the device is turned off): it is shown as trying, on its own line;
//   - a device that got new keys and knocks with the ones it had (package retired): its app still holds the
//     old configuration, which the set-up sheet and its line say;
//   - anything else has this server's key and disguise and a key of nobody here: a removed device, or a
//     configuration passed on. It goes to the service log, each key once a day at the most.
//
// Nothing is written to flash for a knock, and what is kept is bounded: a time per device, and the keys
// last told of. A knock is a fact of the moment: after a restart nobody "is trying" until they try again.

const (
	// knockQueue is the knocks held between two looks; past it they are dropped (a second of knocks from
	// more devices than a home has).
	knockQueue = 64
	// KnockLive is how long after its last knock a device still counts as trying: an app repeats a handshake
	// every 5 s for a minute and a half, then rests before it starts again.
	KnockLive = 180
	// OldKeyAfter is the seconds a device knocks with its old keys before that is told (package view tells it
	// by the same measure, from when the keys were made).
	OldKeyAfter = 120
	// strangerEvery is the least seconds between two log lines about one key; strangerKeys the keys remembered;
	// strangerHour the lines an hour at the most, whoever knocks (someone trying key after key).
	strangerEvery = 86400
	strangerKeys  = 256
	strangerHour  = 12
)

// Knock takes a knock from the listener. It only queues it: the next look reads the queue.
func (w *Watcher) Knock(k awg.Knock) {
	w.knockMu.Lock()
	defer w.knockMu.Unlock()
	if len(w.knockQ) < knockQueue {
		w.knockQ = append(w.knockQ, k)
	}
}

// retiredKeys reads the retired keys again when their file changed.
func (w *Watcher) retiredKeys() {
	sig := "-"
	if st, err := os.Stat(retired.File(w.DataDir)); err == nil {
		sig = fmt.Sprintf("%d/%d", st.ModTime().UnixNano(), st.Size())
	}
	if w.retired != nil && sig == w.retiredSig {
		return
	}
	w.retired, w.retiredSig = retired.Read(retired.File(w.DataDir)), sig
}

// knocks takes the queued knocks into what is known (a look's step, under the watcher's lock), and lets
// go of what lapsed. Whoever starts or stops trying has their person's pages read again.
func (w *Watcher) knocks(now int64) {
	w.knockMu.Lock()
	queue := w.knockQ
	w.knockQ = nil
	w.knockMu.Unlock()
	if w.knocked == nil {
		w.knocked, w.oldKey, w.strangers, w.knockShown = map[string]int64{}, map[string]int64{}, map[string]int64{}, map[string]bool{}
		w.oldSince = map[string]int64{}
	}
	m := w.m
	mark := func(list map[string]int64, id string) { list[id] = now }
	if len(queue) > 0 {
		w.retiredKeys()
		ours := map[string]bool{}
		for _, name := range m.TunnelIfnames() {
			ours[name] = true
		}
		byKey := map[string]string{}
		for _, id := range m.DeviceIDs() {
			byKey[m.Devices[id].PublicKey] = id
		}
		for _, k := range queue {
			// another AmneziaWG interface on the router is not ours to read
			if !ours[k.Ifname] {
				continue
			}
			if id, is := byKey[k.PublicKey]; is {
				mark(w.knocked, id)
			} else if r, is := w.retired[k.PublicKey]; is && r.Device != "" && m.Devices[r.Device] != nil {
				mark(w.oldKey, r.Device)
			} else {
				w.stranger(k, r, is, now)
			}
		}
	}
	// who is trying right now, against who was a look ago: a start and a stop are each told once
	for name, list := range map[string]map[string]int64{"in:": w.knocked, "old:": w.oldKey} {
		for id, at := range list {
			dev := m.Devices[id]
			if dev == nil {
				delete(list, id)
				delete(w.knockShown, name+id)
				delete(w.knockShown, "told:"+id)
				delete(w.oldSince, id)
				continue
			}
			live := now-at <= KnockLive
			if live != w.knockShown[name+id] {
				w.knockShown[name+id] = live
				w.touched[dev.Person] = true
			}
			// Old keys are told a while after they began (view.go: the owner is given the time to add the new
			// configuration): the pages read again at that moment too, not only when the knocks began.
			if name == "old:" {
				if !live {
					delete(w.oldSince, id)
				} else if w.oldSince[id] == 0 {
					w.oldSince[id] = at
				}
				if told := live && now-w.oldSince[id] >= OldKeyAfter; told != w.knockShown["told:"+id] {
					w.knockShown["told:"+id] = told
					w.touched[dev.Person] = true
				}
			}
		}
	}
}

// stranger tells the service log of a knock with a key of nobody here, once a day for a key. Where it
// came from is told only where connections are logged at all.
func (w *Watcher) stranger(k awg.Knock, was retired.Entry, removed bool, now int64) {
	if last, told := w.strangers[k.PublicKey]; told && now-last < strangerEvery {
		return
	}
	if len(w.strangers) >= strangerKeys {
		w.strangers = map[string]int64{}
	}
	w.strangers[k.PublicKey] = now
	if hour := now / 3600; hour != w.strangerAt {
		w.strangerAt, w.strangerSaid = hour, 0
	}
	if w.strangerSaid++; w.strangerSaid > strangerHour || w.Said == nil {
		return
	}
	server := k.Ifname
	for _, id := range w.m.ServerIDs() {
		if w.m.Servers[id].Ifname == k.Ifname {
			server = w.m.Servers[id].Name
		}
	}
	from := ""
	if w.m.Settings.LogConnections {
		if i := strings.LastIndex(k.Endpoint, ":"); i > 0 {
			from = strings.Trim(k.Endpoint[:i], "[]")
		}
	}
	if removed && was.Device == "" {
		who := was.Name
		if was.Person != "" {
			who = was.Person + " · " + was.Name
		}
		w.Said("a removed device still tries to connect · "+who, from, server)
		return
	}
	w.Said("a device that is not on the list tried to connect with this server's settings", from, server)
}

// knockView is what a view is told: when each device its tunnel does not hold last knocked, and who knocks
// right now with the key they had before their new ones. A device whose key the tunnel holds is not kept
// out, whatever it did a minute ago (it was let in since).
func (w *Watcher) knockView(now int64) (knocked map[string]int64, oldKey map[string]bool) {
	knocked, oldKey = map[string]int64{}, map[string]bool{}
	for id, at := range w.knocked {
		if dev := w.m.Devices[id]; dev != nil {
			if _, held := w.peers[dev.PublicKey]; !held {
				knocked[id] = at
			}
		}
	}
	for id, at := range w.oldKey {
		if now-at <= KnockLive {
			oldKey[id] = true
		}
	}
	return knocked, oldKey
}
