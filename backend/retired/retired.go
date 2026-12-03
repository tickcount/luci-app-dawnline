// Package retired is the public keys devices no longer connect with: the key a device had before its new
// ones, and the key of a device that was removed (retired.json in the data directory). It is the file's one
// reader and one writer; a writer takes its lock ("retired" in the run directory) and no other.
//
// A public key is no secret. It is kept so that a knock with it can be named: the module tells of every
// handshake made with a key its tunnel does not hold (awg.Knock), and without this a device that still
// tries with its old configuration is only a key nobody knows.
package retired

import (
	"os"
	"sort"

	"github.com/tickcount/luci-app-dawnline/backend/files"
)

const (
	// Keep is how long a key is remembered, in seconds: a device that has not tried in two months has
	// forgotten its old configuration, or is gone.
	Keep = 60 * 86400
	// Most is how many are kept at the most, the newest.
	Most = 300
)

// Entry is whose key it was.
type Entry struct {
	// Device is the device that has new keys now; "" for one that was removed.
	Device string `json:"device,omitempty"`
	// Person and Name are the person's and the device's names when the key was retired, for a line about a
	// device that is no more.
	Person string `json:"person,omitempty"`
	Name   string `json:"name,omitempty"`
	// At is when (unix seconds).
	At int64 `json:"at"`
}

// File is the keys' file under a data directory.
func File(dataDir string) string { return dataDir + "/retired.json" }

// Read is every entry of the file, by public key.
func Read(path string) map[string]Entry {
	out := map[string]Entry{}
	files.ReadJSON(path, &out)
	return out
}

// Add remembers a key, and lets go of the ones kept too long and of the oldest past Most.
func Add(runDir, dataDir, key string, e Entry) {
	if key == "" {
		return
	}
	defer files.Lock(runDir, "retired")()
	all := Read(File(dataDir))
	all[key] = e
	keys := make([]string, 0, len(all))
	for k, x := range all {
		if e.At-x.At > Keep {
			delete(all, k)
			continue
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if all[keys[i]].At != all[keys[j]].At {
			return all[keys[i]].At > all[keys[j]].At
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys[min(len(keys), Most):] {
		delete(all, k)
	}
	os.MkdirAll(dataDir, 0o700)
	files.WriteJSON(File(dataDir), all, 0o600)
}
