// Package issued is what each device was last given: the fingerprints of its configuration, when, and how
// it was made (issued.json in the data directory). It is the file's one reader and one writer; the writers
// take its lock ("issued" in the run directory) and no other.
//
// A record is a fact about a hand-out, not a setting: nothing on the router follows from it. The pages
// read it to say whose configuration is no longer the one they would get, and to offer the same choices
// again when a device is set up anew.
package issued

import (
	"encoding/json"
	"os"

	"github.com/tickcount/luci-app-dawnline/backend/files"
	"github.com/tickcount/luci-app-dawnline/backend/handout"
)

// Entry is one device's record.
type Entry struct {
	// FP is the fingerprint of the configuration it was given (handout.Fingerprint); "" when only how it
	// was made is known (a device from before the choice was kept here).
	FP string `json:"fp"`
	// Wire is the fingerprint of what it must share with the server to connect (handout.Wire); "" in a
	// record from before it was kept: nothing can be said of that device then.
	Wire string `json:"wire,omitempty"`
	// TS is when (unix seconds), 0 for a record from before moments were kept.
	TS float64 `json:"ts"`
	// How it was made.
	handout.Offer
}

// File is the records' file under a data directory.
func File(dataDir string) string { return dataDir + "/issued.json" }

// Read is every record of the file, by device. An entry from before moments were kept is the fingerprint
// alone; one that says nothing (no fingerprint, no choice) is left out.
func Read(path string) map[string]Entry {
	var raw map[string]json.RawMessage
	files.ReadJSON(path, &raw)
	out := map[string]Entry{}
	for id, v := range raw {
		var fp string
		var e Entry
		if json.Unmarshal(v, &fp) == nil {
			e = Entry{FP: fp}
		} else if json.Unmarshal(v, &e) != nil {
			continue
		}
		if e.TS < 0 {
			e.TS = 0
		}
		e.Target = handout.TargetOf(e.Target)
		if e.FP == "" && !e.Bypass && !e.Home {
			continue
		}
		out[id] = e
	}
	return out
}

// Change rewrites the file under its lock: fn gets every record and changes them in place. The records
// of devices that are no more (known answers false) are dropped on the way.
func Change(runDir, dataDir string, known func(id string) bool, fn func(all map[string]Entry)) {
	defer files.Lock(runDir, "issued")()
	path := File(dataDir)
	all := Read(path)
	for id := range all {
		if known != nil && !known(id) {
			delete(all, id)
		}
	}
	fn(all)
	os.MkdirAll(dataDir, 0o700)
	files.WriteJSON(path, all, 0o600)
}
