package model

// Permit is what a person is allowed to reach: the one reading of what the settings say about it. The
// firewall's sets (nft), what a configuration sends into the tunnel (handout), «Check access» (access) and
// what the pages are told (view) all ask it, and none of them reads the person's `access`, home services
// or picked networks on its own: a rule said in one place cannot disagree with itself.
//
// A list that comes to nothing is not a list that was never set: somebody limited to a home service that
// was since removed has nothing at home, and somebody limited to a network the router no longer has is part
// of home with no network (access/traps_test.go). So what was given (Home, Member, Whole) is told apart from
// what it comes to (Nets, Hosts).
type Permit struct {
	// Internet: their devices leave to the internet through the tunnel. Without it a device sends only the
	// home into the tunnel and keeps its own connection for the rest.
	Internet bool
	// Home: something of the home was given (it may come to nothing).
	Home bool
	// Member: part of home. They reach the router and home's networks (all, or the picked ones), their
	// devices and other members' reach each other where the server lets them, and home's devices reach
	// theirs. Somebody given single addresses alone is no part of it: the way to those is one-way.
	Member bool
	// Whole: every home network of the server, those added later too (a member's).
	Whole bool
	// Nets is the home interfaces a member is limited to, by name as picked, there or not (not Whole).
	Nets []string
	// Hosts is the single addresses given, as the ids of home services, there or not.
	Hosts []string
	// Names: home names answered by the plain resolver through the tunnel (a choice of the past, kept for
	// who has it: somebody without the internet whose devices were told to ask the router).
	Names bool
	// Sent is the home interfaces a configuration names as home, by name as picked; SentAll: all of them.
	// In settings from before `home` it is the picked networks whoever has them, a person given single
	// addresses too: their configuration always named the networks while the firewall let the addresses
	// through, and it is kept so, so that nobody's configuration changes under them. Where the settings say
	// `home` (Exact) a configuration names what the person reaches and nothing else: their networks, and
	// each single address by itself.
	Sent    []string
	SentAll bool
	Exact   bool
}

// Permit reads what a person is allowed from their settings.
//
// Two forms are read, and neither is ever taken for the other. Settings from before the `home` option say
// it with `access` and two lists whose meaning depends on it: home services count only for somebody with
// the home alone, and then they are all of it, picked networks or not. Settings with `home` say how much of
// the home outright, and both lists count together ("places": the picked networks, which make somebody part
// of home, and the single addresses). `access` there says only whether the internet goes through the tunnel
// (WriteForm says why it is written as it is).
func (p *Person) Permit() Permit {
	pt := Permit{Internet: p.Access != "lan"}
	if p.HomeForm != "" {
		pt.Exact = true
		switch p.HomeForm {
		case "all":
			pt.Home, pt.Member, pt.Whole, pt.SentAll = true, true, true, true
		case "places":
			pt.Home, pt.Member = true, len(p.HomeNets) > 0
			pt.Nets, pt.Sent, pt.Hosts = p.HomeNets, p.HomeNets, p.Services
		}
		pt.Names = !pt.Internet && p.DNSMode == "home"
		return pt
	}
	pt.Home, pt.Sent, pt.SentAll = p.Access != "internet", p.HomeNets, len(p.HomeNets) == 0
	switch {
	case !pt.Home:
	case p.Access == "lan" && len(p.Services) > 0:
		// home services apply to somebody with the home alone, and then they are all of it
		pt.Hosts = p.Services
	default:
		pt.Member, pt.Whole = true, len(p.HomeNets) == 0
		if !pt.Whole {
			pt.Nets = p.HomeNets
		}
	}
	pt.Names = !pt.Internet && p.DNSMode == "home"
	return pt
}

// WriteForm is how a permission is written where the settings say `home`: the `access` word and the `home`
// word, beside the networks and the services as they are. home is "none", "all" or "places"; hosts tells
// whether single addresses are among the places.
//
// A build from before `home` reads `access` and the lists its own way and skips the word it does not know,
// so `access` is always the nearest thing that build reads as no more than was given. One case has no
// such word of its own: the internet with single addresses at home. Written "both", that build would give
// the whole home (it counts services only for the home alone); so it is written "internet", which there is
// the internet and nothing at home, and `home` holds the rest.
func WriteForm(internet bool, home string, hosts bool) (access, form string) {
	switch {
	case home == "none":
		return "internet", ""
	case !internet:
		return "lan", home
	case home == "places" && hosts:
		return "internet", home
	}
	return "both", home
}

// Word is a permission in the three words the settings and the pages have for it: "internet", "lan" (the
// home alone) or "both".
func (pt Permit) Word() string {
	switch {
	case pt.Internet && pt.Home:
		return "both"
	case pt.Internet:
		return "internet"
	}
	return "lan"
}
