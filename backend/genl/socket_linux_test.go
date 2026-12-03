//go:build linux

package genl

import (
	"testing"
	"time"
)

// The socket against the kernel the test runs on: every Linux has the family that tells about families,
// with its group, and none called as nothing is.
func TestTheKernelAnswers(t *testing.T) {
	c, err := Dial()
	if err != nil {
		t.Skipf("no netlink socket here: %v", err)
	}
	defer c.Close()
	f, err := c.Family("nlctrl")
	if err != nil {
		t.Fatalf("nlctrl: %v", err)
	}
	// (it tells no highest attribute of its own on today's kernels: each of its commands has one)
	if f.ID != ctrl || f.Version == 0 || f.Groups["notify"] == 0 {
		t.Errorf("nlctrl: %+v", f)
	}
	if _, err := c.Family("dl-no-such"); err != ErrNo(2) {
		t.Errorf("a family that is not there: %v", err)
	}
	// its group can be joined, and a quiet group gives nothing within the wait, without an error
	if err := c.Join(f.Groups["notify"]); err != nil {
		t.Fatalf("joining a group: %v", err)
	}
	began := time.Now()
	if msgs, err := c.Receive(200 * time.Millisecond); err != nil || len(msgs) != 0 || time.Since(began) > 2*time.Second {
		t.Errorf("a quiet group: %v, %v, after %v", msgs, err, time.Since(began))
	}
}
