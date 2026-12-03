package migrate

import (
	"os"
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/issued"
	"github.com/tickcount/luci-app-dawnline/backend/store"
)

// LAN Bypass moves from a device's settings to what the device was given: the choice is kept, the fingerprint
// and the moment of a record that was there stay as they were, and a second run changes nothing.
func TestBypassMovesToWhatWasGiven(t *testing.T) {
	dir := t.TempDir()
	conf := dir + "/dawnline"
	os.WriteFile(conf, []byte(`
config settings 'settings'
	list migrated 'auto_mtu'

config person 'anna'
	option code 'abcdef-ghijkl-mnopqr'

config device 'phone'
	option person 'anna'
	option lan_bypass '1'

config device 'laptop'
	option person 'anna'
	option lan_bypass '1'

config device 'tablet'
	option person 'anna'
	option lan_bypass '0'

config device 'tv'
	option person 'anna'
`), 0o600)
	data := dir + "/data"
	os.MkdirAll(data, 0o700)
	// the phone was given a configuration (a record from before moments were kept is the fingerprint alone);
	// the laptop's was never noted
	os.WriteFile(issued.File(data), []byte(`{"phone":{"fp":"0a0b0c0d","ts":1794459539},"tv":"deadbeef"}`), 0o600)
	r := Router{Store: store.Store{Config: conf, RunDir: dir + "/run"}, NewCode: func() string { return "kamiro-telosu-bavine" },
		Uhttpd: dir + "/uhttpd", CGI: dir + "/cgi", DataDir: data, RunDir: dir + "/run"}
	check := func(run string) {
		raw, _ := os.ReadFile(conf)
		if strings.Contains(string(raw), "lan_bypass") {
			t.Errorf("%s: the setting stays:\n%s", run, raw)
		}
		all := issued.Read(issued.File(data))
		if e := all["phone"]; !e.Bypass || e.FP != "0a0b0c0d" || e.TS != 1794459539 || e.Target != "" || e.Wire != "" {
			t.Errorf("%s: the phone's record: %+v", run, e)
		}
		if e := all["laptop"]; !e.Bypass || e.FP != "" {
			t.Errorf("%s: the laptop's record: %+v", run, e)
		}
		if e, kept := all["tablet"]; kept {
			t.Errorf("%s: the tablet never had it: %+v", run, e)
		}
		if e := all["tv"]; e.Bypass || e.FP != "deadbeef" {
			t.Errorf("%s: the television's record: %+v", run, e)
		}
	}
	r.Run()
	check("the first run")
	before, _ := os.ReadFile(issued.File(data))
	r.Run()
	check("the second run")
	if after, _ := os.ReadFile(issued.File(data)); string(after) != string(before) {
		t.Errorf("the second run wrote the records again:\n%s\n%s", before, after)
	}
}
