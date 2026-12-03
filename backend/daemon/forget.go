package daemon

import (
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/model"
	"github.com/tickcount/luci-app-dawnline/backend/servicelog"
	"github.com/tickcount/luci-app-dawnline/backend/store"
	"github.com/tickcount/luci-app-dawnline/backend/uci"
)

// errKept: nothing to let go of, the settings are not written.
var errKept = errors.New("nothing to forget")

// forgetKeys lets go of the private keys of the devices that connected with them (watch.Watcher.Forget): from
// then on only the device holds its key, and a backup or a look at the settings no longer carries it. In one
// write, each device checked again inside it: still a device, still the public key it connected with (new keys
// given meanwhile are kept until they connect in turn), and a key still there. The time is kept beside it
// (key_forgotten), so the pages tell a key let go of from one the router never had. Returns who it was done for.
func forgetKeys(st store.Store, logs *servicelog.Log, seen map[string]string, now time.Time) []string {
	var gone []string
	who := map[string]string{}
	err := st.Transact(func(c *uci.Config, m *model.Model) error {
		for id, pub := range seen {
			s := c.Section(id)
			if s == nil || s.Type != "device" {
				continue
			}
			if v, _ := s.Get("public_key"); v != pub {
				continue
			}
			if v, _ := s.Get("private_key"); v == "" {
				continue
			}
			c.Delete(id, "private_key")
			c.Set(id, "key_forgotten", strconv.FormatInt(now.Unix(), 10))
			gone = append(gone, id)
			if d := m.Devices[id]; d != nil {
				who[id] = d.Name
				if p := m.People[d.Person]; p != nil {
					who[id] = p.Name + " · " + d.Name
				}
			}
		}
		if len(gone) == 0 {
			return errKept
		}
		return nil
	})
	if err != nil {
		return nil
	}
	sort.Strings(gone)
	for _, id := range gone {
		if logs != nil {
			logs.Write("people", "info", "the router no longer keeps its private key: it connected with it", "", who[id], servicelog.Extra{})
		}
	}
	return gone
}
