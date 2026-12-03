package awg

import (
	"encoding/base64"
	"encoding/binary"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/genl"
)

var native = binary.NativeEndian

// attr is one netlink attribute as the kernel writes it, padded to four.
func attr(typ uint16, data []byte) []byte {
	b := make([]byte, (4+len(data)+3)&^3)
	native.PutUint16(b[0:2], uint16(4+len(data)))
	native.PutUint16(b[2:4], typ)
	copy(b[4:], data)
	return b
}

func join(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestTheRunningModulesGeneration(t *testing.T) {
	for _, c := range []struct {
		k    Kernel
		want string
	}{
		{Kernel{Version: 3, MaxAttr: 34}, "3.1"},
		{Kernel{Version: 3, MaxAttr: 40}, "3.1"},
		// 3.0 ends at MaxHandshakeAttempts
		{Kernel{Version: 3, MaxAttr: 32}, "3.0"},
		// a family that names no highest attribute says nothing of its generation
		{Kernel{Version: 3, MaxAttr: 0}, ""},
		// before 3.0 the family's version was 2, for 2.0 and for what came before it
		{Kernel{Version: 2, MaxAttr: 25}, ""},
		{Kernel{Version: 1, MaxAttr: 17}, ""},
	} {
		if got := c.k.Gen(); got != c.want {
			t.Errorf("%+v: %q, not %q", c.k, got, c.want)
		}
	}
	if k := kernelOf(genl.Family{Version: 3, MaxAttr: 34, Groups: map[string]uint32{"auth": 9}}); !k.Knocks || k.Gen() != "3.1" {
		t.Errorf("a 3.1 module with its group: %+v", k)
	}
	if k := kernelOf(genl.Family{Version: 2, Groups: map[string]uint32{}}); k.Knocks {
		t.Error("a module without the group is said to tell of knocks")
	}
}

// What is installed is not always what runs: the module that runs says which it is.
func TestCapsByTheRunningModule(t *testing.T) {
	v31, v30, v20 := "6.12.74.3.1.20261113-r1", "6.12.74.3.0.20260805-r1", "6.12.74.1.0.20260223-r1"
	script := "awg_s3 awg_i1 awg_header_protection_key"
	found := func(version *string, k *Kernel) Found {
		return Found{Script: script, Tool: true, Tool3: true, Version: version, Kernel: k}
	}
	for name, c := range map[string]struct {
		f       Found
		kmod    any
		v3, v2  bool
		pending bool
	}{
		// nobody asked the kernel, or no module is loaded: as before, by the package
		"not asked": {found(&v31, nil), "3.1", true, true, false},
		// installed and running agree
		"3.1 runs": {found(&v31, &Kernel{Version: 3, MaxAttr: 34}), "3.1", true, true, false},
		// 3.1 put in by hand, the old module still loaded: no record says so, the module does
		"3.1 waits for a reboot": {found(&v31, &Kernel{Version: 2, MaxAttr: 25}), "2.0", false, true, true},
		// a 3.0 module under a 3.1 package: no trailers yet
		"3.0 runs": {found(&v31, &Kernel{Version: 3, MaxAttr: 32}), "3.0", false, true, true},
		// 3.1 runs while the package says 2.0 (a module loaded by hand): it is what runs
		"newer than the package": {found(&v20, &Kernel{Version: 3, MaxAttr: 34}), "3.1", true, true, true},
		// a 3.0 module of a 3.0 package waits for nothing: it is what is installed
		"3.0 installed and running": {found(&v30, &Kernel{Version: 3, MaxAttr: 32}), "3.0", false, true, false},
		// 3.1 installed over a running 3.0
		"3.1 over a running 3.0": {found(&v31, &Kernel{Version: 3, MaxAttr: 32}), "3.0", false, true, true},
		// a module that does not name its highest attribute: nothing is concluded, the package decides
		"a module that does not say": {found(&v31, &Kernel{Version: 3, MaxAttr: 0}), "3.1", true, true, false},
		// an old module that says nothing new leaves the package's word
		"2.0 runs": {found(&v20, &Kernel{Version: 2, MaxAttr: 25}), "2.0", false, true, false},
	} {
		got := CapsOf(c.f)
		if got.Kmod != c.kmod || got.V3 != c.v3 || got.V2 != c.v2 || got.Pending != c.pending {
			t.Errorf("%s: kmod %v, v3 %v, v2 %v, pending %v", name, got.Kmod, got.V3, got.V2, got.Pending)
		}
	}
	// the record of Dawnline's own install names the generation that stayed loaded
	prev, no, boot, core := "1.0", false, "b", int64(7)
	f := found(&v31, &Kernel{Version: 2})
	f.Record, f.Boot, f.Core = &Record{Reloaded: &no, Boot: &boot, PrevCore: &core, PrevGen: &prev}, boot, core
	if got := CapsOf(f); got.Kmod != "1.0" || got.V2 || !got.Pending {
		t.Errorf("with the install's record: %+v", got)
	}
}

func TestAKnockAsTheModuleTellsIt(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	// struct sockaddr_in: the family as the machine writes it, the port and the address as the network does
	in4 := make([]byte, 16)
	native.PutUint16(in4[0:2], afInet)
	binary.BigEndian.PutUint16(in4[2:4], 41821)
	copy(in4[4:8], []byte{203, 0, 113, 7})
	peer := join(attr(peerKey, key), attr(peerEndpoint, in4), attr(11, nil))
	m := genl.Message{Family: 31, Cmd: unknownPeer, Attrs: join(attr(1, []byte{4, 0, 0, 0}), attr(deviceIfname, []byte("dawn0\x00")), attr(devicePeer|0x8000, peer))}
	k, ok := knockOf(m)
	if !ok || k.Ifname != "dawn0" || k.PublicKey != base64.StdEncoding.EncodeToString(key) || k.Endpoint != "203.0.113.7:41821" {
		t.Errorf("a knock: %+v, %v", k, ok)
	}
	// from an IPv6 address, and an IPv4 one written as IPv6
	in6 := make([]byte, 28)
	native.PutUint16(in6[0:2], afInet6)
	binary.BigEndian.PutUint16(in6[2:4], 500)
	copy(in6[8:24], []byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1})
	if got := sockaddr(in6); got != "[2001:db8::1]:500" {
		t.Errorf("an IPv6 endpoint: %q", got)
	}
	copy(in6[8:24], []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 198, 51, 100, 9})
	if got := sockaddr(in6); got != "198.51.100.9:500" {
		t.Errorf("an IPv4 address inside IPv6: %q", got)
	}
	// what is no knock: another command, no key, a key of the wrong length, an endpoint cut short
	if _, ok := knockOf(genl.Message{Cmd: 0, Attrs: m.Attrs}); ok {
		t.Error("an answer to a read was taken for a knock")
	}
	if _, ok := knockOf(genl.Message{Cmd: unknownPeer, Attrs: attr(deviceIfname, []byte("dawn0\x00"))}); ok {
		t.Error("a knock without a key")
	}
	short := genl.Message{Cmd: unknownPeer, Attrs: join(attr(deviceIfname, []byte("dawn0\x00")), attr(devicePeer, join(attr(peerKey, key[:31]), attr(peerEndpoint, in4[:5]))))}
	if _, ok := knockOf(short); ok {
		t.Error("a key of 31 bytes was taken")
	}
	if sockaddr(in4[:5]) != "" || sockaddr(in6[:20]) != "" || sockaddr(make([]byte, 16)) != "" {
		t.Error("an endpoint cut short, or of no family, was read")
	}
}
