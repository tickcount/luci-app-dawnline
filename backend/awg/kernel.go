package awg

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/netip"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/genl"
)

// What the module that runs says of itself over generic netlink (amneziawg-linux-kernel-module,
// src/uapi/wireguard.h and netlink.c): its family, the family's version and the highest attribute it knows.
// This is the running module's own word, where the package's version only says what is installed.

const (
	family = "amneziawg" // WG_GENL_NAME
	// The family's version is 3 from AmneziaWG 3.0 on (2 before it, for 2.0 and for what came earlier).
	familyV3 = 3
	// The highest attribute 3.1 added (WGDEVICE_A_DISABLE_COOKIES); 3.0 ends at WGDEVICE_A_MAX_HANDSHAKE_ATTEMPTS
	// (32), 2.0 at WGDEVICE_A_I5 (25). Counted from enum wgdevice_attribute at the tags v3.0.20260730,
	// v3.1.20260812 and v3.1.20261113-02.
	attrs31 = 34
	// The group a module sends its unknown peers to (WG_MULTICAST_GROUP_AUTH) and that message (WG_CMD_UNKNOWN_PEER).
	authGroup   = "auth"
	unknownPeer = 2

	deviceIfname = 2  // WGDEVICE_A_IFNAME
	devicePeer   = 18 // WGDEVICE_A_PEER
	peerKey      = 1  // WGPEER_A_PUBLIC_KEY
	peerEndpoint = 4  // WGPEER_A_ENDPOINT

	afInet, afInet6 = 2, 10
)

// Kernel is the running module's word on itself.
type Kernel struct {
	Version, MaxAttr uint32
	// Knocks: it tells who knocked with a key it does not hold (Knocks).
	Knocks bool
	// id is the family's number, another one each time the module is loaded.
	id uint16
}

// Gen is the generation that runs, when the module can tell: "3.1", or "3.0" (protected headers and timers,
// none of 3.1's trailers and cookies). "" when it cannot: a module from before 3.0 (2.0 and older answer
// alike), or one that names no highest attribute (a family may leave that out: then nothing is concluded,
// and what is installed decides as before).
func (k Kernel) Gen() string {
	switch {
	case k.Version < familyV3 || k.MaxAttr == 0:
		return ""
	case k.MaxAttr >= attrs31:
		return "3.1"
	}
	return "3.0"
}

// Old tells a module that says itself it is from before 3.0.
func (k Kernel) Old() bool { return k.Version != 0 && k.Version < familyV3 }

func kernelOf(f genl.Family) Kernel {
	return Kernel{Version: f.Version, MaxAttr: f.MaxAttr, Knocks: f.Groups[authGroup] != 0, id: f.ID}
}

// AskKernel asks the running module; nil when none is loaded, or it cannot be asked.
func AskKernel() *Kernel {
	c, err := genl.Dial()
	if err != nil {
		return nil
	}
	defer c.Close()
	f, err := c.Family(family)
	if err != nil {
		return nil
	}
	k := kernelOf(f)
	return &k
}

// Knock is a device that tried to connect with a key no tunnel holds: the module read its handshake (so it
// has this server's key and disguise), found no peer with its key, and said so.
type Knock struct {
	Ifname string
	// PublicKey is the key it knocked with, as the settings write keys.
	PublicKey string
	// Endpoint is where it knocked from ("203.0.113.7:41821"), empty when the module did not say.
	Endpoint string
}

// knockOf reads a message of the group: a knock, or not one.
func knockOf(m genl.Message) (Knock, bool) {
	if m.Cmd != unknownPeer {
		return Knock{}, false
	}
	var k Knock
	for _, a := range genl.Attrs(m.Attrs) {
		switch a.Type {
		case deviceIfname:
			k.Ifname = a.String()
		case devicePeer:
			for _, p := range genl.Attrs(a.Data) {
				switch p.Type {
				case peerKey:
					if len(p.Data) == 32 {
						k.PublicKey = base64.StdEncoding.EncodeToString(p.Data)
					}
				case peerEndpoint:
					k.Endpoint = sockaddr(p.Data)
				}
			}
		}
	}
	return k, k.PublicKey != "" && k.Ifname != ""
}

// sockaddr is a struct sockaddr_in or sockaddr_in6 as an address and a port, "" for anything else. The
// family is in the machine's byte order, the port in the network's.
func sockaddr(b []byte) string {
	if len(b) < 8 {
		return ""
	}
	port := binary.BigEndian.Uint16(b[2:4])
	switch binary.NativeEndian.Uint16(b[0:2]) {
	case afInet:
		return netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[4:8])), port).String()
	case afInet6:
		if len(b) < 24 {
			return ""
		}
		return netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[8:24])).Unmap(), port).String()
	}
	return ""
}

// ErrNoKnocks: the module that runs does not tell who knocked (it is from before that was added).
// ErrReloaded: the module that was listened to is gone, or another one took its place.
var (
	ErrNoKnocks = errors.New("this AmneziaWG module does not tell of unknown keys")
	ErrReloaded = errors.New("the AmneziaWG module was reloaded")
)

// Knocks tells fn of every knock until ctx ends. It comes back only then, or with why it cannot listen: no
// module loaded, or one that does not tell (Kernel.Knocks). fn runs on the listener: it must not wait.
func Knocks(ctx context.Context, fn func(Knock)) error {
	c, err := genl.Dial()
	if err != nil {
		return err
	}
	defer c.Close()
	f, err := c.Family(family)
	if err != nil {
		return err
	}
	if !kernelOf(f).Knocks {
		return ErrNoKnocks
	}
	if err := c.Join(f.Groups[authGroup]); err != nil {
		return err
	}
	// A module taken out and put in again (an update) is a new family under a new number, and this socket
	// would wait on the old one for ever: the family is asked for again each minute, on a socket of its own
	// (an answer on this one could be taken for a knock's message, and the other way round).
	asked := time.Now()
	for ctx.Err() == nil {
		if time.Since(asked) > time.Minute {
			asked = time.Now()
			if now := AskKernel(); now == nil || now.id != f.ID {
				return ErrReloaded
			}
		}
		msgs, err := c.Receive(time.Second)
		if err != nil {
			return err
		}
		for _, m := range msgs {
			if m.Family != f.ID {
				continue
			}
			if k, ok := knockOf(m); ok {
				fn(k)
			}
		}
	}
	return nil
}
