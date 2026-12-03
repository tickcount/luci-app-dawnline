package daemon

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/store"
)

const keys = `config server 'home'
	option name 'Home'
	option ifname 'awg0'
	option port '51820'
	option subnet '10.8.0.0/24'
	option private_key 'c2VydmVyc2VydmVyc2VydmVyc2VydmVyc2VydmVyc2U='
	option public_key 'U0VSVkVSU0VSVkVSU0VSVkVSU0VSVkVSU0VSVkVSU0U='

config person 'anna'
	option name 'Anna'
	option server 'home'

config device 'phone'
	option person 'anna'
	option name 'Phone'
	option address '10.8.0.2'
	option private_key 'cGhvbmVwaG9uZXBob25lcGhvbmVwaG9uZXBob25lcGg='
	option public_key 'UEhPTkVQSE9ORVBIT05FUEhPTkVQSE9ORVBIT05FUEg='

config device 'laptop'
	option person 'anna'
	option name 'Laptop'
	option address '10.8.0.3'
	option private_key 'bGFwdG9wbGFwdG9wbGFwdG9wbGFwdG9wbGFwdG9wbGE='
	option public_key 'TEFQVE9QTEFQVE9QTEFQVE9QTEFQVE9QTEFQVE9QTEE='
	option key_forgotten '1795000000'
`

// A device that connected with the key the router made for it keeps it alone: the router lets go of it in
// one write and notes when. A device given new keys meanwhile keeps them, a server's key is never touched,
// and a second look with nothing left to do writes nothing.
func TestForgetKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/dawnline", []byte(keys), 0o600); err != nil {
		t.Fatal(err)
	}
	st := store.Store{Config: dir + "/dawnline", RunDir: dir}
	now := time.Unix(1_796_000_000, 0)
	gone := forgetKeys(st, nil, map[string]string{
		"phone": "UEhPTkVQSE9ORVBIT05FUEhPTkVQSE9ORVBIT05FUEg=",
		// seen with a key it no longer has: new keys were given between the look and the write
		"laptop": "b2xkb2xkb2xkb2xkb2xkb2xkb2xkb2xkb2xkb2xkb2w=",
		// a server's section by the same name as nothing here
		"home": "U0VSVkVSU0VSVkVSU0VSVkVSU0VSVkVSU0VSVkVSU0U=",
	}, now)
	if len(gone) != 1 || gone[0] != "phone" {
		t.Fatalf("let go of %v", gone)
	}
	_, m, err := st.Read()
	if err != nil {
		t.Fatal(err)
	}
	if d := m.Devices["phone"]; d.PrivateKey != "" || d.KeyForgotten != 1_796_000_000 || d.PublicKey == "" {
		t.Errorf("the phone: key %q, forgotten %d", d.PrivateKey, d.KeyForgotten)
	}
	// a mark beside a key that is there says nothing: the key is held
	if d := m.Devices["laptop"]; d.PrivateKey == "" || d.KeyForgotten != 0 {
		t.Errorf("the laptop's new key went, or its old mark is read: %+v", d.KeyForgotten)
	}
	if m.Servers["home"].PrivateKey == "" {
		t.Error("the server's key went")
	}
	raw, _ := os.ReadFile(dir + "/dawnline")
	if strings.Contains(string(raw), "cGhvbmVw") {
		t.Error("the phone's key is still in the file")
	}
	// again: nothing to do, nothing written
	info, _ := os.Stat(dir + "/dawnline")
	if again := forgetKeys(st, nil, map[string]string{"phone": "UEhPTkVQSE9ORVBIT05FUEhPTkVQSE9ORVBIT05FUEg="}, now.Add(time.Minute)); again != nil {
		t.Errorf("let go of %v twice", again)
	}
	if after, _ := os.Stat(dir + "/dawnline"); !after.ModTime().Equal(info.ModTime()) {
		t.Error("the settings were written for nothing")
	}
}
