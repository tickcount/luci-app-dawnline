package model

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/uci"
)

// before is what a build from before the `home` option reads from a person's settings: `access` and the two
// lists, the option itself skipped. Frozen here as that build has it (the internet, part of home, the whole
// of it, the picked networks, the single addresses), so that what is written now can be held to it.
func before(access string, nets, services []string) (internet, member, whole bool, picked, hosts []string) {
	internet = access != "lan"
	switch {
	case access == "internet":
	case access == "lan" && len(services) > 0:
		hosts = services
	default:
		member, whole = true, len(nets) == 0
		if !whole {
			picked = nets
		}
	}
	return
}

func within(part, all []string) bool {
	for _, x := range part {
		if !slices.Contains(all, x) {
			return false
		}
	}
	return true
}

// Every permission the `home` form can say, written and read back: the same permission comes back, and a
// build from before the form reads the same file as that much or less, never as more. The one case with no
// word of its own in the old form (the internet, with single addresses at home) is the one that would open
// the whole home there if it were written "both".
func TestTheHomeFormIsNeverMoreOnAnOlderBuild(t *testing.T) {
	lists := [][2][]string{{nil, nil}, {{"br-lan"}, nil}, {nil, {"nas"}}, {{"br-lan"}, {"nas"}}}
	cases := 0
	for _, internet := range []bool{true, false} {
		for _, home := range []string{"none", "all", "places"} {
			for _, l := range lists {
				nets, hosts := l[0], l[1]
				if home != "places" {
					if nets != nil || hosts != nil {
						continue
					}
				} else if nets == nil && hosts == nil {
					continue
				}
				if !internet && home == "none" {
					continue
				}
				cases++
				name := fmt.Sprintf("internet=%v home=%s nets=%v services=%v", internet, home, nets, hosts)
				access, form := WriteForm(internet, home, len(hosts) > 0)
				text := "config server 's'\n\toption subnet '10.77.0.0/24'\n\nconfig service 'nas'\n\toption address '192.168.1.5'\n\nconfig person 'p'\n\toption server 's'\n\toption access '" + access + "'\n"
				if form != "" {
					text += "\toption home '" + form + "'\n"
				}
				for _, n := range nets {
					text += "\tlist home_net '" + n + "'\n"
				}
				for _, h := range hosts {
					text += "\tlist service '" + h + "'\n"
				}
				c, err := uci.Parse(text)
				if err != nil {
					t.Fatal(err)
				}
				got := Load(c, nil).People["p"].Permit()
				// read back: what was given
				want := Permit{Internet: internet, Home: home != "none", Exact: form != ""}
				switch home {
				case "all":
					want.Member, want.Whole, want.SentAll = true, true, true
				case "places":
					want.Member, want.Nets, want.Sent, want.Hosts = len(nets) > 0, nets, nets, hosts
				case "none":
					// the old form says it whole: nothing of the home, and the networks a configuration would name
					want.SentAll = true
				}
				if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", normal(want)) {
					t.Errorf("%s reads back as\n %+v\nwant\n %+v", name, got, normal(want))
				}
				// an older build: never more
				oi, om, ow, on, oh := before(access, nets, hosts)
				if (oi && !got.Internet) || (om && !got.Member) || (ow && !got.Whole) || !within(on, got.Nets) && !got.Whole || !within(oh, got.Hosts) {
					t.Errorf("%s, written as access %q, is more on an older build: internet %v, member %v, whole %v, networks %v, addresses %v", name, access, oi, om, ow, on, oh)
				}
			}
		}
	}
	if cases != 9 {
		t.Fatalf("%d permissions tried", cases)
	}
	// and the word it is told to the pages by
	for _, c := range []struct {
		internet bool
		home     string
		hosts    bool
		access   string
	}{
		{true, "none", false, "internet"}, {true, "all", false, "both"}, {true, "places", false, "both"}, {true, "places", true, "internet"},
		{false, "all", false, "lan"}, {false, "places", false, "lan"}, {false, "places", true, "lan"},
	} {
		if a, _ := WriteForm(c.internet, c.home, c.hosts); a != c.access {
			t.Errorf("internet %v, home %s, addresses %v is written %q, want %q", c.internet, c.home, c.hosts, a, c.access)
		}
	}
	p := &Person{Access: "internet", HomeForm: "places", Services: []string{"nas"}}
	if w := p.Permit().Word(); w != "both" {
		t.Errorf("the internet with single addresses is told as %q", w)
	}
}

// normal is a permission as Load gives its lists: empty, never nil.
func normal(pt Permit) Permit {
	for _, l := range []*[]string{&pt.Nets, &pt.Sent, &pt.Hosts} {
		if *l == nil && pt.Exact && pt.Home && !pt.Whole {
			*l = []string{}
		}
	}
	return pt
}
