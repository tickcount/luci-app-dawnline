package watch

import (
	"github.com/tickcount/luci-app-dawnline/backend/files"
	"github.com/tickcount/luci-app-dawnline/backend/handout"
)

// When a server's side of what devices must share with it last changed (its key, its port, the disguise's
// shared values: handout.ServerWire). A configuration given before that moment no longer connects, and a
// device that has shaken hands after it holds the new values: the pages then stop saying it cannot connect,
// whatever was last noted as given to it.
//
// Kept in wire.json in the data directory, written only when a server's side changes (an admin's doing, a
// few times in a router's life). A server first seen has no moment: nothing is known of before.

// wireMark is one server's side as last seen, and since when.
type wireMark struct {
	FP    string `json:"fp"`
	Since int64  `json:"since"`
}

// wireMoved holds the marks against the settings just read (under the watcher's lock, in load).
func (w *Watcher) wireMoved() {
	path := w.DataDir + "/wire.json"
	if w.wire == nil {
		w.wire = map[string]wireMark{}
		files.ReadJSON(path, &w.wire)
	}
	changed := false
	for _, id := range w.m.ServerIDs() {
		fp := handout.ServerWire(w.m.Servers[id])
		was, known := w.wire[id]
		switch {
		case !known:
			w.wire[id] = wireMark{FP: fp}
			changed = true
		case was.FP != fp:
			w.wire[id] = wireMark{FP: fp, Since: w.Now().Unix()}
			changed = true
		}
	}
	for id := range w.wire {
		if w.m.Servers[id] == nil {
			delete(w.wire, id)
			changed = true
		}
	}
	if changed {
		files.WriteJSON(path, w.wire, 0o600)
	}
}
