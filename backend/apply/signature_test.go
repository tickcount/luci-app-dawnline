package apply

import (
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/model"
)

// The signature packets and DisableCookies are the devices' alone: the server's interface is given neither,
// and what it shares with them (the packet types, the paddings, the header protection key) it is given.
func TestTheInterfaceTakesOnlyWhatItShares(t *testing.T) {
	srv := &model.Server{ID: "home", Subnet: "10.9.0.0/24", Port: 4500, PrivateKey: "k", Enabled: true, Obf: map[string]string{
		"jc": "5", "s1": "12", "h1": "7", "i1": "<r 20>", "i5": "<b 0x01>", "header_protection_key": "hpk", "disable_cookies": "on", "random_trailers": "on",
	}}
	got := map[string]string{}
	for _, o := range options(srv) {
		got[o.key] = o.val
	}
	for key, want := range map[string]string{"awg_s1": "12", "awg_h1": "7", "awg_header_protection_key": "hpk", "awg_random_trailers": "on", "awg_jc": "5"} {
		if got[key] != want {
			t.Errorf("%s: %q, not %q", key, got[key], want)
		}
	}
	for _, key := range []string{"awg_i1", "awg_i2", "awg_i5", "awg_disable_cookies"} {
		if v, there := got[key]; !there || v != "" {
			t.Errorf("%s: %q (listed: %v); it is taken off the interface, never set", key, v, there)
		}
	}
}
