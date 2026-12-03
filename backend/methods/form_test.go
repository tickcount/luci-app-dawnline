package methods

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/handout"
	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/netview"
	"github.com/tickcount/luci-app-dawnline/backend/store"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
	"github.com/tickcount/luci-app-dawnline/backend/view"
)

// household is access's made-up household in a directory of its own, on the router the goldens ran on.
func household(t *testing.T) (Deps, string) {
	t.Helper()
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
	return Deps{World: func() *view.World { return &view.World{} }, Store: &store.Store{Config: dir + "/dawnline", RunDir: dir},
		Snapshot: func() *netview.Snapshot {
			return netview.Take(netview.Sources{Routes: func() []byte { return router.Routes }, Addrs: func() []byte { return router.Addrs },
				Links: func() map[string]netview.Link { return router.Links }, Zones: func() netview.Zones { return netview.ZonesOf(fw) }})
		},
		Config: dir + "/dawnline", RunDir: dir, DataDir: dir + "/data", Caps: func() awg.Caps { return awg.Caps{} },
		AWG: func() map[string]any {
			return map[string]any{"tools": true, "kmod": true, "loaded": true, "handler": true, "missing": []any{}}
		}}, dir
}

// What a person reaches, written in the form that says how much of the home outright. A page gives `home`
// ("all", or "places": the picked networks and the home services together); from then on the person stays
// in that form, a page from before it included, until they are given none of the home. Somebody whose
// settings never had the form is written as always by a page that does not give it.
func TestWhatAPersonReachesInTheHomeForm(t *testing.T) {
	d, dir := household(t)
	held := func(id string) (access, home string, services, nets []string, pt model.Permit) {
		t.Helper()
		raw, _ := os.ReadFile(dir + "/dawnline")
		c, err := uci.Parse(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		s := c.Section(id)
		access, _ = s.Get("access")
		home, _ = s.Get("home")
		return access, home, s.Values["service"].List, s.Values["home_net"].List, model.Load(c, nil).People[id].Permit()
	}
	update := func(a map[string]any) any {
		t.Helper()
		return ask(t, d, "person_update", a)["error"]
	}
	// Anna has the internet and the whole home. One address of it, with the internet: written "internet", which
	// an older build reads as none of the home, never as all of it
	if err := update(map[string]any{"id": "anna", "home": "places", "services": []any{"nas"}}); err != nil {
		t.Fatal(err)
	}
	access, home, services, nets, pt := held("anna")
	if access != "internet" || home != "places" || !reflect.DeepEqual(services, []string{"nas"}) || len(nets) != 0 {
		t.Errorf("the internet and one address is written access %q, home %q, services %v, networks %v", access, home, services, nets)
	}
	if !pt.Internet || !pt.Home || pt.Member || !reflect.DeepEqual(pt.Hosts, []string{"nas"}) || pt.Word() != "both" {
		t.Errorf("and read as %+v, told as %q", pt, pt.Word())
	}
	// a page from before the form takes the internet away: she stays in the form, with what of the home she had
	if err := update(map[string]any{"id": "anna", "access": "lan"}); err != nil {
		t.Fatal(err)
	}
	if access, home, services, _, pt := held("anna"); access != "lan" || home != "places" || len(services) != 1 || pt.Internet || pt.Member {
		t.Errorf("without the internet: access %q, home %q, services %v, %+v", access, home, services, pt)
	}
	// a network beside the address: part of home on it, and the address still by itself
	if err := update(map[string]any{"id": "anna", "home_nets": []any{"br-lan"}}); err != nil {
		t.Fatal(err)
	}
	if _, home, services, nets, pt := held("anna"); home != "places" || len(services) != 1 || !reflect.DeepEqual(nets, []string{"br-lan"}) || !pt.Member || pt.Whole || len(pt.Hosts) != 1 {
		t.Errorf("a network beside the address: home %q, services %v, networks %v, %+v", home, services, nets, pt)
	}
	// the whole home: the lists go, they would say less than is given
	if err := update(map[string]any{"id": "anna", "home": "all"}); err != nil {
		t.Fatal(err)
	}
	if access, home, services, nets, pt := held("anna"); access != "lan" || home != "all" || len(services)+len(nets) != 0 || !pt.Whole {
		t.Errorf("the whole home: access %q, home %q, services %v, networks %v, %+v", access, home, services, nets, pt)
	}
	// a page from before the form picks a service for her: it is all of the home she reaches, as that page means
	// it, and its pick is not dropped for a word it never sent; unpicked, she has the whole home again
	if err := update(map[string]any{"id": "anna", "services": []any{"cam"}}); err != nil {
		t.Fatal(err)
	}
	if _, home, services, nets, pt := held("anna"); home != "places" || !reflect.DeepEqual(services, []string{"cam"}) || len(nets) != 0 || pt.Member {
		t.Errorf("a service picked by a page from before: home %q, services %v, networks %v, %+v", home, services, nets, pt)
	}
	if err := update(map[string]any{"id": "anna", "services": []any{}}); err != nil {
		t.Fatal(err)
	}
	if _, home, services, _, pt := held("anna"); home != "all" || len(services) != 0 || !pt.Whole {
		t.Errorf("the last service unpicked by a page from before: home %q, services %v, %+v", home, services, pt)
	}
	// nothing to pick from, and a word that is none
	if update(map[string]any{"id": "anna", "home": "places"}) == nil || update(map[string]any{"id": "anna", "home": "some"}) == nil {
		t.Error("places with nothing picked, or an unknown word, was taken")
	}
	if _, home, _, _, _ := held("anna"); home != "all" {
		t.Errorf("a refusal changed the settings: home %q", home)
	}
	// the internet alone: none of the home, said the old way; and from there she is written as always
	if err := update(map[string]any{"id": "anna", "access": "internet"}); err != nil {
		t.Fatal(err)
	}
	if access, home, _, _, pt := held("anna"); access != "internet" || home != "" || pt.Home || pt.Exact {
		t.Errorf("the internet alone: access %q, home %q, %+v", access, home, pt)
	}
	if err := update(map[string]any{"id": "anna", "access": "both"}); err != nil {
		t.Fatal(err)
	}
	if access, home, _, _, pt := held("anna"); access != "both" || home != "" || !pt.Whole || pt.Exact {
		t.Errorf("back to both by a page from before: access %q, home %q, %+v", access, home, pt)
	}
	// Eva has the home alone with two home services, in settings from before the form: a page that does not
	// give it changes her as it always did
	if err := update(map[string]any{"id": "eva", "services": []any{"nas"}}); err != nil {
		t.Fatal(err)
	}
	if access, home, services, _, pt := held("eva"); access != "lan" || home != "" || len(services) != 1 || pt.Exact || pt.Member {
		t.Errorf("Eva by a page from before: access %q, home %q, services %v, %+v", access, home, services, pt)
	}
}

// The set-up's choice of what a device sends into the tunnel, as a call gives it: `route` names one of
// three, `lan_bypass` is the same choice from a page that knows two, and what a call does not give stays.
func TestTheRouteAsACallGivesIt(t *testing.T) {
	d, _ := household(t)
	for _, c := range []struct {
		a    map[string]any
		want handout.Offer
	}{
		{map[string]any{}, handout.Offer{}},
		{map[string]any{"route": "home", "target": "apple"}, handout.Offer{Home: true, Target: "apple"}},
		{map[string]any{"route": "local"}, handout.Offer{Bypass: true}},
		{map[string]any{"route": "all"}, handout.Offer{}},
		{map[string]any{"route": "everything"}, handout.Offer{}},
		{map[string]any{"lan_bypass": true}, handout.Offer{Bypass: true}},
		// the newer word wins where a call gives both
		{map[string]any{"lan_bypass": true, "route": "home"}, handout.Offer{Home: true}},
	} {
		if got := offerOf(d, "phone", c.a); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v makes %+v, want %+v", c.a, got, c.want)
		}
	}
}
