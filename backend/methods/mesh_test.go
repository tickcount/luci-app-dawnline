package methods

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/netview"
	"github.com/tickcount/luci-app-dawnline/backend/store"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
	"github.com/tickcount/luci-app-dawnline/backend/view"
)

// «Each person's own devices» is kept in the settings under the word the file always had for it, `circles`:
// a build from before circles went reads a word it does not know as «everyone», so a file that said `own`
// would let everybody reach everybody after a step back, or once a backup is carried to an older router.
// Whichever method writes the choice, and whichever of the two words a page sends, the file says `circles`
// and the model reads "own".
func TestOwnDevicesAreWrittenWithTheFilesOldWord(t *testing.T) {
	dir := t.TempDir()
	text, _ := os.ReadFile("../access/testdata/access.uci")
	c, _ := uci.Parse(string(text))
	os.WriteFile(dir+"/dawnline", []byte(c.Format()), 0o600)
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
	d := Deps{World: func() *view.World { return &view.World{} }, Store: &store.Store{Config: dir + "/dawnline", RunDir: dir},
		Snapshot: func() *netview.Snapshot {
			return netview.Take(netview.Sources{Routes: func() []byte { return router.Routes }, Addrs: func() []byte { return router.Addrs },
				Links: func() map[string]netview.Link { return router.Links }, Zones: func() netview.Zones { return netview.ZonesOf(fw) }})
		},
		Config: dir + "/dawnline", RunDir: dir, DataDir: dir + "/data", Caps: func() awg.Caps { return awg.Caps{} },
		AWG: func() map[string]any {
			return map[string]any{"tools": true, "kmod": true, "loaded": true, "handler": true, "missing": []any{}}
		}}
	held := func(server string) (file, read string) {
		t.Helper()
		got, _ := os.ReadFile(dir + "/dawnline")
		if strings.Contains(string(got), "option mesh 'own'") {
			t.Fatalf("the file holds a word an older build reads as «everyone»:\n%s", got)
		}
		c, err := uci.Parse(string(got))
		if err != nil {
			t.Fatal(err)
		}
		file, _ = c.Section(server).Get("mesh")
		return file, model.Load(c, nil).Servers[server].Mesh
	}
	// «open» lets everyone reach everyone; «cabin» nobody
	if file, read := held("open"); file != "all" || read != "all" {
		t.Fatalf("the fixture: %s, read %s", file, read)
	}
	for _, word := range []string{"own", "circles"} {
		if res := ask(t, d, "server_update", map[string]any{"id": "open", "values": map[string]any{"mesh": "all"}}); res["error"] != nil {
			t.Fatal(res["error"])
		}
		if res := ask(t, d, "server_update", map[string]any{"id": "open", "values": map[string]any{"mesh": word}}); res["error"] != nil {
			t.Fatalf("server_update with %q: %v", word, res["error"])
		}
		if file, read := held("open"); file != "circles" || read != "own" {
			t.Errorf("server_update with %q: the file says %q, read %q", word, file, read)
		}
	}
	for _, word := range []string{"own", "circles"} {
		args := map[string]any{"id": "cabin", "auto_wan": true, "auto_lan": false, "lan_devices": []any{"dlhome"}, "mesh": word}
		if res := ask(t, d, "server_interfaces", args); res["error"] != nil {
			t.Fatalf("server_interfaces with %q: %v", word, res["error"])
		}
		if file, read := held("cabin"); file != "circles" || read != "own" {
			t.Errorf("server_interfaces with %q: the file says %q, read %q", word, file, read)
		}
		args["mesh"] = "off"
		ask(t, d, "server_interfaces", args)
	}
	// what a page is told is the new word
	res := ask(t, d, "server_update", map[string]any{"id": "open", "values": map[string]any{"mesh": "own"}})
	if res["error"] != nil {
		t.Fatal(res["error"])
	}
	if _, read := held("open"); read != "own" {
		t.Fatalf("read %q", read)
	}
}
