package watch

import (
	"os"
	"strings"
	"testing"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/model"
)

// Only a handshake the tunnel shows now, by the device's own public key, says the device holds the key the
// router keeps for it: no peer, a peer that never shook hands, or a device whose key the router never had
// is left alone.
func TestKeyHeld(t *testing.T) {
	m := &model.Model{Devices: map[string]*model.Device{
		"on":     {ID: "on", PrivateKey: "p1", PublicKey: "k1"},
		"silent": {ID: "silent", PrivateKey: "p2", PublicKey: "k2"},
		"away":   {ID: "away", PrivateKey: "p3", PublicKey: "k3"},
		"own":    {ID: "own", PublicKey: "k4"},
	}}
	peers := map[string]awg.Peer{"k1": {Handshake: 1_796_000_000}, "k2": {}, "k4": {Handshake: 1_796_000_000}}
	got := keyHeld(m, peers)
	if len(got) != 1 || got["on"] != "k1" {
		t.Errorf("held: %v", got)
	}
}

// The look finds the held keys whatever else it finds, also on a tick that has nothing to save (the
// common case, which once went out before the keys were read), and hands each find on once.
func TestLookFindsHeldKeysOnAQuietTick(t *testing.T) {
	s := newStand(t)
	withKey := strings.Replace(settings, "option public_key '"+keyPhone+"'", "option public_key '"+keyPhone+"'\n\toption private_key 'cGhvbmU='", 1)
	os.WriteFile(s.dir+"/config", []byte(withKey), 0o600)
	s.w.Start()
	s.peers[keyPhone] = awg.Peer{Handshake: s.now - 5}
	s.look()
	s.look()
	if got := s.w.takeHeld(); len(got) != 1 || got["phone"] != keyPhone {
		t.Errorf("held after a quiet tick: %v", got)
	}
	if again := s.w.takeHeld(); again != nil {
		t.Errorf("handed on twice: %v", again)
	}
}
