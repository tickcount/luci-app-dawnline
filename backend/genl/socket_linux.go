//go:build linux

package genl

import (
	"errors"
	"syscall"
	"time"
)

const (
	solNetlink    = 270 // SOL_NETLINK
	addMembership = 1   // NETLINK_ADD_MEMBERSHIP
)

// Conn is a generic netlink socket. Not for two goroutines at once.
type Conn struct {
	fd  int
	seq uint32
	buf []byte
}

// Dial opens one.
func Dial() (*Conn, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_GENERIC)
	if err != nil {
		return nil, err
	}
	if err := syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return &Conn{fd: fd, buf: make([]byte, 16384)}, nil
}

// Close closes it.
func (c *Conn) Close() { syscall.Close(c.fd) }

// Family asks the kernel about a family by its name. ErrNo(2): no such family (its module is not loaded).
func (c *Conn) Family(name string) (Family, error) {
	c.seq++
	if err := syscall.Sendto(c.fd, getFamily(name, c.seq), 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return Family{}, err
	}
	// the answer comes at once: a kernel that says nothing within the wait is not waited for
	msgs, err := c.Receive(2 * time.Second)
	if err != nil {
		return Family{}, err
	}
	for _, m := range msgs {
		if m.Family == ctrl {
			if f := familyOf(m); f.ID != 0 {
				return f, nil
			}
		}
	}
	return Family{}, errors.New("netlink: no answer about the family")
}

// Join has the socket get what the kernel sends to a multicast group (a Family's Groups).
func (c *Conn) Join(group uint32) error {
	return syscall.SetsockoptInt(c.fd, solNetlink, addMembership, int(group))
}

// Receive is the messages of the next read, or none when nothing came within the wait.
func (c *Conn) Receive(wait time.Duration) ([]Message, error) {
	tv := syscall.NsecToTimeval(wait.Nanoseconds())
	if err := syscall.SetsockoptTimeval(c.fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv); err != nil {
		return nil, err
	}
	n, _, err := syscall.Recvfrom(c.fd, c.buf, 0)
	if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK || err == syscall.EINTR {
		return nil, nil
	}
	// the socket's buffer overflowed: messages were lost, the socket is still good
	if err == syscall.ENOBUFS {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return messages(c.buf[:n])
}
