package access

import "github.com/tickcount/luci-app-dawnline/backend/model"

// Row is one kind of permission on a server as its settings page says it: how many people have it, and what
// it comes to. Made from the same reading the firewall's sets are made from (model.Permit), so the page
// cannot say what the firewall does not do.
type Row struct {
	// Access is the kind in the settings' three words: "internet", "lan" (the home alone) or "both".
	Access string `json:"access"`
	People int    `json:"people"`
	// Internet: through the tunnel straight out ("direct") or like a home device ("home"), or on the
	// device's own connection ("own").
	Internet string `json:"internet"`
	// Home: every home network ("all"), the picked ones ("some"), single addresses ("services"); null: none.
	Home *string `json:"home"`
	// Router: the router itself ("all"), on the picked networks' addresses ("some"), or its DNS and the
	// portal alone ("dns").
	Router string `json:"router"`
	// Each: their devices and other people's: never ("no"), each person's own ("own"), everyone's ("yes").
	Each string `json:"each"`
}

// Summary is who reaches what on a server, a row for each kind of permission its people have, in the
// order internet, the home alone, both. A kind nobody has is still a row (the whole home, for the two that
// have a home), so the page says what a new person would get.
func Summary(m *model.Model, srv *model.Server) []Row {
	net := "direct"
	if srv.LanLike {
		net = "home"
	}
	each := map[string]string{"off": "no", "own": "own", "all": "yes"}[srv.Mesh]
	row := func(word, home string) Row {
		r := Row{Access: word, Internet: net, Router: "dns", Each: "no"}
		if word == "lan" {
			r.Internet = "own"
		}
		if home != "" {
			r.Home = &home
		}
		switch home {
		case "all":
			r.Router, r.Each = "all", each
		case "some":
			r.Router, r.Each = "some", each
		}
		return r
	}
	kinds := map[string][]string{"internet": {""}, "lan": {"all", "some", "services"}, "both": {"all", "some", "services"}}
	count := map[[2]string]int{}
	for _, id := range m.PersonIDs() {
		p := m.People[id]
		if p.Server != srv.ID {
			continue
		}
		pt := p.Permit()
		home := ""
		switch {
		case pt.Member && pt.Whole:
			home = "all"
		case pt.Member:
			home = "some"
		case pt.Home:
			home = "services"
		}
		count[[2]string{pt.Word(), home}]++
	}
	var out []Row
	for _, word := range []string{"internet", "lan", "both"} {
		had := false
		for _, home := range kinds[word] {
			if n := count[[2]string{word, home}]; n > 0 {
				r := row(word, home)
				r.People, had = n, true
				out = append(out, r)
			}
		}
		if !had {
			out = append(out, row(word, kinds[word][0]))
		}
	}
	return out
}
