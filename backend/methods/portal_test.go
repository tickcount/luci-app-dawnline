package methods

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/issued"
	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/store"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
	"github.com/tickcount/luci-app-dawnline/backend/usage"
	"github.com/tickcount/luci-app-dawnline/backend/view"
)

// What a person does through their link: each change lands in the settings as theirs, within their
// limits, and never on what is not theirs.
func TestPortalChanges(t *testing.T) {
	dir := t.TempDir()
	text, _ := os.ReadFile("../access/testdata/access.uci")
	c, _ := uci.Parse(string(text))
	var who, code, mine, theirs string
	for _, s := range c.OfType("device") {
		p, _ := s.Get("person")
		if who == "" {
			who, mine = p, s.Name
		} else if p != who && theirs == "" {
			theirs = s.Name
		}
	}
	code = "kamiro-telosu-bavine"
	c.Set(who, "code", code)
	c.Set(who, "device_limit", "5")
	c.Set("settings", "portal_enabled", "1")
	os.WriteFile(dir+"/dawnline", []byte(c.Format()), 0o600)
	st := &store.Store{Config: dir + "/dawnline", RunDir: dir}
	var later []string
	d := Deps{Store: st, Config: dir + "/dawnline", RunDir: dir, DataDir: dir + "/data",
		World: func() *view.World {
			_, m, _ := st.Read()
			return &view.World{M: m, Usage: usage.Empty(), Now: time.Now().Unix()}
		},
		AWG:        func() map[string]any { return map[string]any{"tools": true, "kmod": true} },
		Background: func(script string) { later = append(later, script) }}
	load := func() *model.Model { _, m, _ := st.Read(); return m }
	n := len(load().People[who].Devices)
	ask := func(method, path, body, remote string, https bool) (int, map[string]any) {
		q := PortalRequest{Method: method, Path: "/" + code + path, Host: "vpn.example.org:4500", HTTPS: https, Remote: remote}
		if !https {
			q.Host = "203.0.113.7:4501"
		}
		if method == "POST" {
			q.ContentType, q.Origin, q.Body, q.ContentLength = "application/json", "https://"+q.Host, strings.NewReader(body), int64(len(body))
			if !https {
				q.Origin = "http://" + q.Host
			}
		}
		a := Portal(d, q)
		var out map[string]any
		json.Unmarshal(a.Body, &out)
		return a.Status, out
	}
	// a new device: theirs, made by the portal, its configuration in the answer and the state after
	status, res := ask("POST", "/api/devices", `{"name":"Tablet","kind":"tablet","lan_bypass":true,"target":"android"}`, "198.51.100.9", true)
	id, _ := res["id"].(string)
	dev := load().Devices[id]
	if status != 200 || dev == nil || dev.Person != who || dev.CreatedBy != "portal" || dev.Kind != "tablet" {
		t.Fatalf("a new device: %d %v", status, res["error"])
	}
	cfg, _ := res["config"].(map[string]any)
	// LAN Bypass is the set-up's choice: the configuration is made by it, for the app's system, and it is
	// kept with what was given, never as a setting of the device
	given := func() issued.Entry { return issued.Read(issued.File(dir + "/data"))[id] }
	if e := given(); !e.Bypass || e.Target != "android" || e.FP == "" || e.Wire == "" || !strings.Contains(cfg["conf"].(string), " 0.0.0.0/5,") {
		t.Errorf("a device set up with LAN Bypass on Android: kept %+v, given %v", e, cfg["conf"])
	}
	if kept, _, _ := st.Read(); kept.Section(id) == nil || len(kept.Section(id).Values["lan_bypass"].Str) > 0 {
		t.Error("LAN Bypass was written into the device's settings")
	}
	state, _ := res["state"].(map[string]any)
	person, _ := state["person"].(map[string]any)
	if !strings.Contains(cfg["conf"].(string), "[Interface]") || len(person["devices"].([]any)) != n+1 {
		t.Errorf("the answer to a new device: %v", res)
	}
	// with the browser's own key the private key never reaches the router
	const pub = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbA="
	status, res = ask("POST", "/api/devices", `{"name":"Desk","kind":"computer","public_key":"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzA="}`, "198.51.100.9", true)
	laptop, _ := res["id"].(string)
	if dev := load().Devices[laptop]; status != 200 || dev == nil || dev.PublicKey != "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzA=" || dev.PrivateKey != "" {
		t.Fatalf("a device with the browser's key: %d %v", status, res["error"])
	}
	_ = pub
	// the limit holds the portal (the admin is not held to it)
	if n != 3 {
		t.Fatalf("the household changed: %d devices", n)
	}
	if status, res = ask("POST", "/api/devices", `{"name":"One more","kind":"phone"}`, "198.51.100.9", true); status != 400 || res["error"] != "Device limit reached (5)." {
		t.Errorf("over the limit: %d %v", status, res)
	}
	if state, _ := ask("GET", "/api/state", "", "198.51.100.9", true); state != 200 {
		t.Errorf("the state: %d", state)
	}
	// a rename, LAN Bypass, and what is somebody else's
	if status, _ = ask("POST", "/api/devices/"+id, `{"action":"rename","name":"Big tablet"}`, "198.51.100.9", true); status != 200 || load().Devices[id].Name != "Big tablet" {
		t.Errorf("a rename: %d", status)
	}
	// it is not switched afterwards: the device holds the configuration it was given
	if status, _ = ask("POST", "/api/devices/"+id, `{"action":"bypass","on":false}`, "198.51.100.9", true); status != 400 || !given().Bypass {
		t.Errorf("LAN Bypass switched after the set-up: %d", status)
	}
	// fetched again from a Windows computer, the same choice is written the Windows app's way: asked as the
	// page asks, through the web server's own handler, with the system in the address after a question mark
	req := httptest.NewRequest("GET", "https://vpn.example.org:4500/"+code+"/api/devices/"+id+"/config?target=windows", nil)
	req.RemoteAddr = "198.51.100.9:50000"
	rec := httptest.NewRecorder()
	PortalHandler(d, false).ServeHTTP(rec, req)
	var again map[string]any
	json.Unmarshal(rec.Body.Bytes(), &again)
	if rec.Code != 200 {
		t.Fatalf("the configuration through the handler: %d %s", rec.Code, rec.Body.String())
	}
	if conf, _ := again["conf"].(string); !strings.Contains(conf, "AllowedIPs = 0.0.0.0/1, 128.0.0.0/1, ::/1, 8000::/1") || given().Target != "windows" || !given().Bypass {
		t.Errorf("the configuration for Windows: %v, kept %+v", again["conf"], given())
	}
	if theirs != "" {
		if status, res = ask("POST", "/api/devices/"+theirs, `{"action":"delete"}`, "198.51.100.9", true); status != 404 || load().Devices[theirs] == nil {
			t.Errorf("another person's device: %d %v", status, res)
		}
	}
	// set up again from the device itself: the keys change now, and are loaded a moment after the answer
	was := load().Devices[id].PublicKey
	later = nil
	status, res = ask("POST", "/api/devices/"+id, `{"action":"reconnect","kind":"phone"}`, load().Devices[id].Address, true)
	now := load().Devices[id]
	if status != 200 || now.PublicKey == was || now.Kind != "phone" || len(later) != 1 || !strings.Contains(later[0], "dawnline sync") || res["config"] == nil {
		t.Errorf("set up again: %d, later %v, %v", status, later, res["error"])
	}
	// what the sheet did not ask again stays as it was made last
	if e := given(); !e.Bypass || e.Target != "windows" {
		t.Errorf("set up again without a word on LAN Bypass: %+v", e)
	}
	// as a profile that turns the tunnel on by itself: a file for Settings, made the Apple app's way, on every
	// Wi-Fi network: the router's own is not the reader's home
	profile := func(query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "https://vpn.example.org:4500/"+code+"/api/devices/"+id+"/profile?"+query, nil)
		req.RemoteAddr = "198.51.100.9:50000"
		rec := httptest.NewRecorder()
		PortalHandler(d, false).ServeHTTP(rec, req)
		return rec
	}
	got := profile("wifi=1&cell=0")
	body := got.Body.String()
	if got.Code != 200 || got.Header().Get("Content-Type") != "application/x-apple-aspen-config" || got.Header().Get("Content-Disposition") != "" ||
		!strings.Contains(body, "<string>org.amnezia.awg</string>") || strings.Contains(body, "SSIDMatch") || !strings.Contains(body, "[Interface]") ||
		// what it says of itself: where it turns on, as its rules have it
		!strings.Contains(body, ". Turns on by itself on Wi-Fi.</string>") || strings.Contains(body, "router") {
		t.Errorf("the profile: %d %v\n%s", got.Code, got.Header(), body)
	}
	if e := given(); e.Target != "apple" || !e.Bypass {
		t.Errorf("a profile is a hand-out made the Apple way: %+v", e)
	}
	// a Mac: a file to save and open, by the server's own name, with a cable where mobile data stands
	mac := profile("wifi=0&cell=1&mac=1")
	if cd := mac.Header().Get("Content-Disposition"); mac.Code != 200 || !strings.HasPrefix(cd, "attachment; filename=\"") || !strings.Contains(cd, ".mobileconfig") ||
		!strings.Contains(mac.Body.String(), "<string>Ethernet</string>") || strings.Contains(mac.Body.String(), "Cellular") ||
		!strings.Contains(mac.Body.String(), ". Turns on by itself on a wired network.</string>") {
		t.Errorf("the Mac's profile: %d %q\n%s", mac.Code, cd, mac.Body.String())
	}
	if got := profile("wifi=0&cell=0"); got.Code != 400 {
		t.Errorf("a profile that turns nothing on: %d", got.Code)
	}
	// a device whose key the router let go of once it connected: no configuration and no profile, nothing
	// marked as handed out; new keys give it one again, and the mark goes with them
	before := given()
	st.Transact(func(c *uci.Config, _ *model.Model) error {
		c.Delete(id, "private_key")
		c.Set(id, "key_forgotten", "1796000000")
		return nil
	})
	if load().Devices[id].KeyForgotten != 1796000000 {
		t.Fatal("the mark is not read")
	}
	if status, _ := ask("GET", "/api/devices/"+id+"/config", "", "198.51.100.9", true); status != 409 {
		t.Errorf("the configuration of a key let go of: %d", status)
	}
	if got := profile("wifi=1&cell=0"); got.Code != 409 {
		t.Errorf("the profile of a key let go of: %d", got.Code)
	}
	if after := given(); after.FP != before.FP || after.TS != before.TS {
		t.Errorf("a refusal was marked as handed out: %+v, was %+v", after, before)
	}
	if status, res := ask("POST", "/api/devices/"+id, `{"action":"reconnect"}`, "198.51.100.9", true); status != 200 {
		t.Errorf("new keys for it: %d %v", status, res["error"])
	}
	if dv := load().Devices[id]; dv.PrivateKey == "" || dv.KeyForgotten != 0 {
		t.Errorf("after new keys: key %v, mark %d", dv.PrivateKey != "", dv.KeyForgotten)
	}
	if kept, _, _ := st.Read(); len(kept.Section(id).Values["key_forgotten"].Str) > 0 {
		t.Error("the mark stayed in the settings beside new keys")
	}
	// nor is anybody told the names of the router's Wi-Fi
	if _, st := ask("GET", "/api/state", "", "198.51.100.9", true); st["server"].(map[string]any)["wifi"] != nil {
		t.Errorf("the router's Wi-Fi in the state: %v", st["server"])
	}
	// keys never travel in the clear: the answer names the HTTPS link
	status, res = ask("GET", "/api/devices/"+id+"/config", "", "198.51.100.9", false)
	if status != 403 || res["https_url"] != "https://203.0.113.7:4500/"+code {
		t.Errorf("a configuration over plain HTTP: %d %v", status, res)
	}
	if status, res = ask("GET", "/api/state", "", "198.51.100.9", false); status != 200 || res["https_url"] != "https://203.0.113.7:4500/"+code {
		t.Errorf("the state over plain HTTP: %d %v", status, res["https_url"])
	}
	// a device the admin turned off is not the portal's to change
	c2, _, _ := st.Read()
	c2.Set(id, "disabled", "1")
	os.WriteFile(dir+"/dawnline", []byte(c2.Format()), 0o600)
	if status, res = ask("POST", "/api/devices/"+id, `{"action":"rename","name":"Mine again"}`, "198.51.100.9", true); status != 400 || res["error"] != "The admin has turned this device off." {
		t.Errorf("a device turned off: %d %v", status, res)
	}
	// a person the admin paused sees their page and changes nothing
	c2.Set(who, "paused", "1")
	os.WriteFile(dir+"/dawnline", []byte(c2.Format()), 0o600)
	if status, res = ask("POST", "/api/devices/"+laptop, `{"action":"delete"}`, "198.51.100.9", true); status != 403 || res["error"] != "Your access is paused." || load().Devices[laptop] == nil {
		t.Errorf("a paused person's change: %d %v", status, res)
	}
	if status, res = ask("GET", "/api/state", "", "198.51.100.9", true); status != 200 || res["locked"] != true {
		t.Errorf("a paused person's page: %d %v", status, res["locked"])
	}
	c2.Delete(who, "paused")
	os.WriteFile(dir+"/dawnline", []byte(c2.Format()), 0o600)
	if status, _ = ask("POST", "/api/devices/"+laptop, `{"action":"delete"}`, "198.51.100.9", true); status != 200 || load().Devices[laptop] != nil {
		t.Errorf("a delete: %d", status)
	}
	// the activity log says who did it
	raw, _ := os.ReadFile(dir + "/events.json")
	if !strings.Contains(string(raw), `"by":"portal"`) || !strings.Contains(string(raw), "device_removed") || strings.Contains(string(raw), `"by":"admin"`) {
		t.Errorf("the activity log: %.300s", raw)
	}
	_ = mine
}

// Wrong codes are counted a client, and a client over the limit is told nothing new; a link is held to
// forty changes a quarter hour; a valid link always opens.
func TestPortalLimits(t *testing.T) {
	dir := t.TempDir()
	text, _ := os.ReadFile("../access/testdata/access.uci")
	c, _ := uci.Parse(string(text))
	who := c.OfType("person")[0].Name
	c.Set(who, "code", "kamiro-telosu-bavine")
	var dev string
	for _, s := range c.OfType("device") {
		if p, _ := s.Get("person"); p == who && dev == "" {
			dev = s.Name
		}
	}
	os.WriteFile(dir+"/dawnline", []byte(c.Format()), 0o600)
	st := &store.Store{Config: dir + "/dawnline", RunDir: dir}
	d := Deps{Store: st, Config: dir + "/dawnline", RunDir: dir, DataDir: dir + "/data", World: func() *view.World {
		_, m, _ := st.Read()
		return &view.World{M: m, Usage: usage.Empty(), Now: time.Now().Unix()}
	}}
	get := func(path, remote, cf string) PortalAnswer {
		return Portal(d, PortalRequest{Method: "GET", Path: path, Host: "vpn.example.org:4500", HTTPS: true, Remote: remote, CFConnectingIP: cf})
	}
	for i := 0; i < 20; i++ {
		if a := get("/zzzzzz-zzzzzz-zzzzzz", "2001:db8:1:2:3:4:5:"+string(rune('a'+i%6)), ""); a.Status != 404 || string(a.Body) != "Not found\n" {
			t.Fatalf("a wrong code: %d %q", a.Status, a.Body)
		}
	}
	var rates map[string]struct{ Count int }
	raw, _ := os.ReadFile(dir + "/portal-rate.json")
	json.Unmarshal(raw, &rates)
	// one /64 is one client; counted to the limit and no further
	if len(rates) != 1 || rates["2001:db8:1:2::/64"].Count != portalFailLimit {
		t.Errorf("the count of wrong codes: %s", raw)
	}
	log, _ := os.ReadFile(dir + "/events.json")
	if strings.Count(string(log), "portal_blocked") != 1 || !strings.Contains(string(log), "2001:db8:1:2::/64") {
		t.Errorf("a blocked client is told once: %.300s", log)
	}
	// the link's owner opens it from that very address all the same
	if a := get("/kamiro-telosu-bavine", "2001:db8:1:2::9", ""); a.Status != 200 || !strings.Contains(string(a.Body), `data-base="/kamiro-telosu-bavine"`) {
		t.Errorf("a valid link from a blocked address: %d", a.Status)
	}
	// behind Cloudflare the visitor is who it says, and only then
	get("/zzzzzz-zzzzzz-zzzzzz", "173.245.48.5", "198.51.100.77")
	get("/zzzzzz-zzzzzz-zzzzzz", "198.51.100.200", "198.51.100.78")
	raw, _ = os.ReadFile(dir + "/portal-rate.json")
	json.Unmarshal(raw, &rates)
	if rates["198.51.100.77"].Count != 1 || rates["cloudflare"].Count != 1 || rates["198.51.100.200"].Count != 1 || rates["198.51.100.78"].Count != 0 {
		t.Errorf("the buckets: %s", raw)
	}
	// what is no link at all is not counted, and files never become a redirect
	c.Set("settings", "portal_redirect", "https://example.org/")
	os.WriteFile(dir+"/dawnline", []byte(c.Format()), 0o600)
	if a := get("/", "203.0.113.50", ""); a.Status != 302 {
		t.Errorf("the redirect: %d", a.Status)
	}
	if a := get("/favicon.ico", "203.0.113.50", ""); a.Status != 404 {
		t.Errorf("a file: %d", a.Status)
	}
	raw, _ = os.ReadFile(dir + "/portal-rate.json")
	if strings.Contains(string(raw), "203.0.113.50") {
		t.Error("a path that is no link was counted")
	}
	// plain HTTP only for an address chosen in Settings
	plain := func(host string) int {
		return Portal(d, PortalRequest{Method: "GET", Path: "/kamiro-telosu-bavine", Host: host, Remote: "203.0.113.50"}).Status
	}
	if plain("203.0.113.7:4501") != 200 || plain("vpn.example.org:4501") != 302 || plain("198.51.100.1:4501") != 302 {
		t.Error("plain HTTP is open for more than the chosen address, or closed for it")
	}
	// forty changes a quarter hour through one link
	last := 0
	for i := 0; i <= portalActionLimit; i++ {
		body := `{"action":"rename","name":"` + map[bool]string{true: "One", false: "Other"}[i%2 == 0] + `"}`
		last = Portal(d, PortalRequest{Method: "POST", Path: "/kamiro-telosu-bavine/api/devices/" + dev, Host: "vpn.example.org:4500", HTTPS: true, Remote: "203.0.113.60",
			ContentType: "application/json", Origin: "https://vpn.example.org:4500", Body: strings.NewReader(body), ContentLength: int64(len(body))}).Status
		if i < portalActionLimit && last != 200 {
			t.Fatalf("change %d: %d", i, last)
		}
	}
	if last != 429 {
		t.Errorf("the forty-first change: %d", last)
	}
}

// The shell tells Safari what the page is on an iPhone: the app to offer in its banner, the ground's colour in
// each scheme, and the home-screen icon, which comes from the link's own assets. The icon Safari looks for at
// the root is no link: a bare 404, not counted as a wrong code.
func TestPortalShell(t *testing.T) {
	dir := t.TempDir()
	text, _ := os.ReadFile("../access/testdata/access.uci")
	c, _ := uci.Parse(string(text))
	c.Set(c.OfType("person")[0].Name, "code", "kamiro-telosu-bavine")
	os.WriteFile(dir+"/dawnline", []byte(c.Format()), 0o600)
	st := &store.Store{Config: dir + "/dawnline", RunDir: dir}
	d := Deps{Store: st, Config: dir + "/dawnline", RunDir: dir, DataDir: dir + "/data", World: func() *view.World {
		_, m, _ := st.Read()
		return &view.World{M: m, Usage: usage.Empty(), Now: time.Now().Unix()}
	}}
	was := PortalAssets
	PortalAssets = dir + "/assets"
	t.Cleanup(func() { PortalAssets = was })
	os.MkdirAll(PortalAssets, 0o755)
	icon := []byte("\x89PNG\r\n\x1a\nicon")
	os.WriteFile(PortalAssets+"/touch-icon.png", icon, 0o644)
	get := func(path string) PortalAnswer {
		return Portal(d, PortalRequest{Method: "GET", Path: path, Host: "vpn.example.org:4500", HTTPS: true, Remote: "203.0.113.70"})
	}
	page := string(get("/kamiro-telosu-bavine").Body)
	for _, want := range []string{
		`<meta name="apple-itunes-app" content="app-id=6478942365">`,
		`<meta name="theme-color" content="#080808" media="(prefers-color-scheme: dark)">`,
		`<meta name="theme-color" content="#f2f2f1" media="(prefers-color-scheme: light)">`,
		`<meta name="apple-mobile-web-app-capable" content="yes">`,
		`<meta name="format-detection" content="telephone=no">`,
		`<link rel="apple-touch-icon" href="/kamiro-telosu-bavine/assets/touch-icon.png?v=`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the shell has no %s:\n%s", want, page)
		}
	}
	if strings.Contains(page, `rel="manifest"`) {
		t.Error("the shell links a manifest: Chrome would hand the link to Google to install it")
	}
	a := get("/kamiro-telosu-bavine/assets/touch-icon.png")
	head := map[string]string{}
	for _, kv := range a.Header {
		head[kv[0]] = kv[1]
	}
	if a.Status != 200 || string(a.Body) != string(icon) || head["Content-Type"] != "image/png" || !strings.Contains(head["Cache-Control"], "immutable") {
		t.Errorf("the icon: %d %v", a.Status, head)
	}
	if a := get("/apple-touch-icon.png"); a.Status != 404 || string(a.Body) != "Not found\n" {
		t.Errorf("the icon at the root: %d %q", a.Status, a.Body)
	}
	if raw, _ := os.ReadFile(dir + "/portal-rate.json"); strings.Contains(string(raw), "203.0.113.70") {
		t.Errorf("the icon at the root was counted as a wrong code: %s", raw)
	}
}
