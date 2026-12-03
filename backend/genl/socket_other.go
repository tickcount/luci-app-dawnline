//go:build !linux

package genl

import (
	"errors"
	"time"
)

// Conn is a generic netlink socket: there is none outside Linux.
type Conn struct{}

var errNone = errors.New("netlink: only on Linux")

func Dial() (*Conn, error)                               { return nil, errNone }
func (c *Conn) Close()                                   {}
func (c *Conn) Family(string) (Family, error)            { return Family{}, errNone }
func (c *Conn) Join(uint32) error                        { return errNone }
func (c *Conn) Receive(time.Duration) ([]Message, error) { return nil, errNone }
