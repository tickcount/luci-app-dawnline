package methods

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/handout"
	"github.com/tickcount/luci-app-dawnline/backend/issued"
	"github.com/tickcount/luci-app-dawnline/backend/retired"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
)

// What the devices were given goes where their settings go: into every backup, and into an export as how
// each configuration was made. An import takes that only for devices it brings, and only what a record may say.
func TestWhatWasGivenTravelsWithTheSettings(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(dir+"/data", 0o755)
	os.WriteFile(dir+"/config", []byte("config settings 'settings'\nconfig device 'phone'\nconfig device 'laptop'\nconfig person 'anna'\n"), 0o600)
	d := Deps{Config: dir + "/config", RunDir: dir, DataDir: dir + "/data"}
	issued.Change(dir, dir+"/data", nil, func(all map[string]issued.Entry) {
		all["phone"] = issued.Entry{FP: "0a0b0c0d", TS: 5, Offer: handout.Offer{Bypass: true, Target: "android"}}
		all["laptop"] = issued.Entry{FP: "01020304", TS: 6}
	})
	retired.Add(dir, dir+"/data", "OLDKEY", retired.Entry{Device: "phone", At: 7})
	// the nightly kind holds the settings alone, and these with them
	name, err := backupCreate(d, "auto")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(dir + "/data/backups/" + name)
	defer f.Close()
	zr, _ := gzip.NewReader(f)
	tr := tar.NewReader(zr)
	held := map[string]int{}
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		raw, _ := io.ReadAll(tr)
		held[h.Name] = len(raw)
	}
	if len(held) != 3 || held["etc/dawnline/issued.json"] == 0 || held["etc/dawnline/retired.json"] == 0 || held["etc/config/dawnline"] == 0 {
		t.Fatalf("what the backup holds: %v", held)
	}
	// an export says how the phone's configuration was made; the laptop's was made the plain way
	out, _ := export(d)
	made, _ := out["issued"].(map[string]any)
	if !reflect.DeepEqual(made, map[string]any{"phone": map[string]any{"bypass": true, "target": "android"}}) {
		t.Fatalf("the export's word on what was given: %v", made)
	}
	c, _ := uci.Parse("config device 'phone'\nconfig person 'anna'\n")
	got := offersOf(map[string]any{
		"phone":  map[string]any{"bypass": true, "target": "android"},
		"laptop": map[string]any{"bypass": true}, // not in what is imported
		"anna":   map[string]any{"bypass": true}, // no device
		"weird":  "yes",                          // no record
	}, c)
	if !reflect.DeepEqual(got, map[string]handout.Offer{"phone": {Bypass: true, Target: "android"}}) {
		t.Errorf("what an import takes: %v", got)
	}
	if o := offersOf(map[string]any{"phone": map[string]any{"bypass": "1", "target": "amiga"}}, c); o["phone"].Bypass || o["phone"].Target != "" {
		t.Errorf("a word an import must not take as it is: %+v", o["phone"])
	}
	if len(offersOf(nil, c)) != 0 {
		t.Error("an export from before this was kept says something")
	}
}
