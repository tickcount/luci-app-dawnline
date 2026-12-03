package handout

import (
	"encoding/xml"
	"io"
	"reflect"
	"strings"
	"testing"
)

// plist reads a property list into Go values: a dict a map, an array a slice, the rest text.
func plist(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(string(raw)))
	// the DOCTYPE names no entities this needs
	d.Strict = false
	var value func(start xml.StartElement) any
	value = func(start xml.StartElement) any {
		switch start.Name.Local {
		case "dict":
			out := map[string]any{}
			key := ""
			for {
				tok, err := d.Token()
				if err != nil {
					t.Fatalf("a dict cut short: %v", err)
				}
				switch e := tok.(type) {
				case xml.StartElement:
					if e.Name.Local == "key" {
						var k string
						d.DecodeElement(&k, &e)
						key = k
					} else {
						out[key] = value(e)
					}
				case xml.EndElement:
					return out
				}
			}
		case "array":
			out := []any{}
			for {
				tok, err := d.Token()
				if err != nil {
					t.Fatalf("an array cut short: %v", err)
				}
				switch e := tok.(type) {
				case xml.StartElement:
					out = append(out, value(e))
				case xml.EndElement:
					return out
				}
			}
		}
		var s string
		d.DecodeElement(&s, &start)
		return s
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			t.Fatal("no dict in the profile")
		}
		if err != nil {
			t.Fatalf("the profile is no XML: %v", err)
		}
		if e, is := tok.(xml.StartElement); is && e.Name.Local == "dict" {
			return value(e).(map[string]any)
		}
	}
}

// A profile carries the configuration whole (its tags and all), names the AmneziaWG app, and is the same
// profile to iOS each time it is made for a device.
func TestProfileCarriesTheConfiguration(t *testing.T) {
	_, m := fixture(t)
	_, _, dev := person(t, m, "both")
	cfg := ClientConfig(m, dev, []string{"192.168.50.0/24"}, Offer{Bypass: true, Target: "apple"})
	// the fixture's device may keep its key to itself: this one's is the router's to hand out
	cfg.HasPrivateKey = true
	// the server's name goes in as it was written: its letters, its spaces, whatever marks it has
	cfg.Server = "Дом на море & <сад>"
	// a signature packet's tags, an ampersand: whatever a configuration may hold comes back as it went in
	cfg.Conf += "# I1 = <b 0x01><r 2> & more\n"
	raw := Profile(cfg, dev.ID, Auto{Wifi: true, Cell: true, Home: []string{"Home", "Home <5G> & guests"}}, "Сам на Wi-Fi & <дома> нет.")
	top := plist(t, raw)
	if top["PayloadType"] != "Configuration" || top["PayloadVersion"] != "1" || top["PayloadIdentifier"] == "" || len(top["PayloadUUID"].(string)) != 36 {
		t.Fatalf("the profile's own keys: %v", top)
	}
	// what it is about is the caller's words as they were given; with none, whose device it is
	if top["PayloadDescription"] != "Сам на Wi-Fi & <дома> нет." {
		t.Errorf("the profile's description: %v", top["PayloadDescription"])
	}
	if bare := plist(t, Profile(cfg, dev.ID, Auto{Wifi: true}, " ")); bare["PayloadDescription"] != cfg.Name+" · "+cfg.Person {
		t.Errorf("a profile nobody described: %v", bare["PayloadDescription"])
	}
	vpn := top["PayloadContent"].([]any)[0].(map[string]any)
	if vpn["PayloadType"] != "com.apple.vpn.managed" || vpn["VPNType"] != "VPN" || vpn["VPNSubType"] != "org.amnezia.awg" ||
		vpn["UserDefinedName"] != "Дом на море & <сад>" || top["PayloadDisplayName"] != "Дом на море & <сад>" {
		t.Errorf("the tunnel's keys: %v, the profile's name %v", vpn, top["PayloadDisplayName"])
	}
	// a server nobody named: the file's name, never an empty one (the app takes no tunnel without a name)
	cfg.Server = "  "
	if bare := plist(t, Profile(cfg, dev.ID, Auto{Wifi: true}, "")); bare["PayloadDisplayName"] != strings.TrimSuffix(cfg.Filename, ".conf") {
		t.Errorf("a profile of a server with no name is called %v", bare["PayloadDisplayName"])
	}
	cfg.Server = "Дом на море & <сад>"
	// when it turns on by itself is said inside the VPN dictionary, beside the server's address, and nowhere
	// else: at the payload's own level iOS reads none of it
	inner := vpn["VPN"].(map[string]any)
	if inner["OnDemandEnabled"] != "1" || inner["OnDemandRules"] == nil || vpn["OnDemandEnabled"] != nil || vpn["OnDemandRules"] != nil {
		t.Fatalf("where the on-demand keys are: in the VPN dictionary %v, beside it %v", inner["OnDemandEnabled"], vpn["OnDemandEnabled"])
	}
	if got := vpn["VendorConfig"].(map[string]any)["WgQuickConfig"]; got != cfg.Conf {
		t.Errorf("the configuration did not come back as it went in:\n%q\n%q", got, cfg.Conf)
	}
	if addr := vpn["VPN"].(map[string]any); addr["AuthenticationMethod"] != "Password" || !strings.Contains(addr["RemoteAddress"].(string), ":") {
		t.Errorf("the server's line: %v", addr)
	}
	rules := inner["OnDemandRules"].([]any)
	if first := rules[0].(map[string]any); first["Action"] != "Disconnect" || first["InterfaceTypeMatch"] != "WiFi" || len(rules) != 3 {
		t.Errorf("the rules: %v", rules)
	}
	if home := rules[0].(map[string]any)["SSIDMatch"]; !reflect.DeepEqual(home, []any{"Home", "Home <5G> & guests"}) {
		t.Errorf("the home networks: %v", home)
	}
	// made again, it is the same profile; another device's is another
	again := plist(t, Profile(cfg, dev.ID, Auto{Wifi: true}, ""))
	if again["PayloadIdentifier"] != top["PayloadIdentifier"] || again["PayloadUUID"] != top["PayloadUUID"] {
		t.Error("the same device's profile made again is another profile to iOS")
	}
	if other := plist(t, Profile(cfg, "d_0000beef", Auto{Wifi: true}, "")); other["PayloadIdentifier"] == top["PayloadIdentifier"] || other["PayloadUUID"] == top["PayloadUUID"] {
		t.Error("two devices share a profile's name")
	}
	for _, c := range top["PayloadIdentifier"].(string) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
			t.Fatalf("the identifier %q has %q in it", top["PayloadIdentifier"], c)
		}
	}
	// nothing by itself is the file's job, and a key the router does not hold cannot be carried
	if Profile(cfg, dev.ID, Auto{}, "") != nil || Profile(cfg, dev.ID, Auto{Home: []string{"Home"}}, "") != nil {
		t.Error("a profile that turns nothing on by itself")
	}
	cfg.HasPrivateKey = false
	if Profile(cfg, dev.ID, Auto{Wifi: true}, "") != nil || Profile(nil, dev.ID, Auto{Wifi: true}, "") != nil {
		t.Error("a profile without the device's key")
	}
}

// The on-demand rules are the ones the app itself writes for each choice (ActivateOnDemandOption.swift,
// apply): its own screen reads them back by these very shapes.
func TestRulesAsTheAppWritesThem(t *testing.T) {
	home := []string{"Home"}
	for name, c := range map[string]struct {
		a    Auto
		want []rule
	}{
		// anyInterface(.exceptSpecificSSIDs)
		"Wi-Fi but home, and mobile": {Auto{Wifi: true, Cell: true, Home: home}, []rule{{"Disconnect", "WiFi", home}, {"Connect", "WiFi", nil}, {"Connect", "Cellular", nil}}},
		// wiFiInterfaceOnly(.exceptSpecificSSIDs)
		"Wi-Fi but home, not mobile": {Auto{Wifi: true, Home: home}, []rule{{"Disconnect", "WiFi", home}, {"Connect", "WiFi", nil}, {"Disconnect", "Cellular", nil}}},
		// anyInterface(.anySSID)
		"every Wi-Fi, and mobile": {Auto{Wifi: true, Cell: true}, []rule{{"Connect", "", nil}}},
		// wiFiInterfaceOnly(.anySSID)
		"every Wi-Fi, not mobile": {Auto{Wifi: true}, []rule{{"Connect", "WiFi", nil}, {"Disconnect", "Cellular", nil}}},
		// nonWiFiInterfaceOnly: home or not, Wi-Fi is left alone
		"mobile alone": {Auto{Cell: true, Home: home}, []rule{{"Connect", "Cellular", nil}, {"Disconnect", "WiFi", nil}}},
		"neither":      {Auto{Home: home}, nil},
		// the Mac app: a cable where mobile data stands (nonWiFiInterfaceType = .ethernet)
		"Mac, every Wi-Fi, not a cable": {Auto{Wifi: true, Mac: true}, []rule{{"Connect", "WiFi", nil}, {"Disconnect", "Ethernet", nil}}},
		"Mac, a cable alone":            {Auto{Cell: true, Mac: true}, []rule{{"Connect", "Ethernet", nil}, {"Disconnect", "WiFi", nil}}},
		"Mac, both":                     {Auto{Wifi: true, Cell: true, Mac: true}, []rule{{"Connect", "", nil}}},
	} {
		if got := c.a.rules(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, not %v", name, got, c.want)
		}
	}
}
