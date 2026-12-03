// Package genl is the kernel's generic netlink, as far as Dawnline needs it: what a family says of itself
// (its number, its version, how many attributes it knows, its multicast groups) and the messages of one of
// its groups. It knows nothing of AmneziaWG: package awg asks it about that family.
//
// This file is the wire format, pure: messages and attributes as bytes, in the machine's own byte order (a
// netlink socket is between the kernel and a program on the same machine). The socket is socket_linux.go.
// No dependency: the few structures needed are written out here rather than brought in with a library.
package genl

import (
	"encoding/binary"
	"errors"
)

var order = binary.NativeEndian

const (
	headerLen     = 16 // struct nlmsghdr
	genlHeaderLen = 4  // struct genlmsghdr
	attrHeaderLen = 4  // struct nlattr

	typeError = 2  // NLMSG_ERROR
	typeDone  = 3  // NLMSG_DONE
	ctrl      = 16 // GENL_ID_CTRL, the family that tells about families

	flagRequest = 1 // NLM_F_REQUEST

	ctrlGetFamily = 3 // CTRL_CMD_GETFAMILY

	ctrlFamilyID   = 1 // CTRL_ATTR_FAMILY_ID
	ctrlFamilyName = 2 // CTRL_ATTR_FAMILY_NAME
	ctrlVersion    = 3 // CTRL_ATTR_VERSION
	ctrlMaxAttr    = 5 // CTRL_ATTR_MAXATTR
	ctrlGroups     = 7 // CTRL_ATTR_MCAST_GROUPS
	ctrlGroupName  = 1 // CTRL_ATTR_MCAST_GRP_NAME
	ctrlGroupID    = 2 // CTRL_ATTR_MCAST_GRP_ID

	// The two top bits of an attribute's type are flags (nested, network byte order), not part of it.
	typeMask = 0x3fff
)

// Attr is one attribute of a message.
type Attr struct {
	Type uint16
	Data []byte
}

// Attrs reads a run of attributes. What is cut short ends the run: the attributes before it are kept.
func Attrs(b []byte) []Attr {
	var out []Attr
	for len(b) >= attrHeaderLen {
		n := int(order.Uint16(b[0:2]))
		if n < attrHeaderLen || n > len(b) {
			break
		}
		out = append(out, Attr{Type: order.Uint16(b[2:4]) & typeMask, Data: b[attrHeaderLen:n]})
		b = b[min(len(b), align(n)):]
	}
	return out
}

// U16 and U32 are an attribute's number (0 when it is not that long); String its text without the NUL.
func (a Attr) U16() uint16 {
	if len(a.Data) < 2 {
		return 0
	}
	return order.Uint16(a.Data)
}

func (a Attr) U32() uint32 {
	if len(a.Data) < 4 {
		return 0
	}
	return order.Uint32(a.Data)
}

func (a Attr) String() string {
	for i, c := range a.Data {
		if c == 0 {
			return string(a.Data[:i])
		}
	}
	return string(a.Data)
}

func align(n int) int { return (n + 3) &^ 3 }

// attr writes one attribute, padded.
func attr(typ uint16, data []byte) []byte {
	b := make([]byte, align(attrHeaderLen+len(data)))
	order.PutUint16(b[0:2], uint16(attrHeaderLen+len(data)))
	order.PutUint16(b[2:4], typ)
	copy(b[attrHeaderLen:], data)
	return b
}

// request is a generic netlink request: the message header, the family's own header, the attributes.
func request(family uint16, cmd uint8, seq uint32, attrs []byte) []byte {
	b := make([]byte, headerLen+genlHeaderLen, headerLen+genlHeaderLen+len(attrs))
	order.PutUint32(b[0:4], uint32(headerLen+genlHeaderLen+len(attrs)))
	order.PutUint16(b[4:6], family)
	order.PutUint16(b[6:8], flagRequest)
	order.PutUint32(b[8:12], seq)
	b[headerLen] = cmd
	b[headerLen+1] = 1
	return append(b, attrs...)
}

// Message is one generic netlink message as it came: which family sent it, its command, its attributes.
type Message struct {
	Family uint16
	Cmd    uint8
	Attrs  []byte
}

// ErrNo is the kernel's refusal of a request, as its errno (2: there is no such family).
type ErrNo int

func (e ErrNo) Error() string { return "netlink: errno " + itoa(int(e)) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

var errShort = errors.New("netlink: a message cut short")

// messages reads what one read of the socket brought: the generic messages in it, and the kernel's refusal
// when one of them is that. An acknowledgement (a refusal with errno 0) and the end of a dump are skipped.
func messages(b []byte) ([]Message, error) {
	var out []Message
	for len(b) >= headerLen {
		n := int(order.Uint32(b[0:4]))
		if n < headerLen || n > len(b) {
			return out, errShort
		}
		typ, body := order.Uint16(b[4:6]), b[headerLen:n]
		b = b[min(len(b), align(n)):]
		switch {
		case typ == typeError:
			if len(body) < 4 {
				return out, errShort
			}
			if code := int32(order.Uint32(body[0:4])); code != 0 {
				return out, ErrNo(-code)
			}
		case typ == typeDone:
		case typ >= ctrl && len(body) >= genlHeaderLen:
			out = append(out, Message{Family: typ, Cmd: body[0], Attrs: body[genlHeaderLen:]})
		}
	}
	return out, nil
}

// Family is what the kernel says of a generic netlink family.
type Family struct {
	// ID is the number its messages carry (given when the family is registered: another one each boot).
	ID uint16
	// Version is the family's own version number, MaxAttr the highest attribute it knows: together they say
	// which generation of a module answers.
	Version, MaxAttr uint32
	// Groups are its multicast groups, by name.
	Groups map[string]uint32
}

// getFamily is the question about a family by its name.
func getFamily(name string, seq uint32) []byte {
	return request(ctrl, ctrlGetFamily, seq, attr(ctrlFamilyName, append([]byte(name), 0)))
}

// familyOf reads the answer to it.
func familyOf(m Message) Family {
	f := Family{Groups: map[string]uint32{}}
	for _, a := range Attrs(m.Attrs) {
		switch a.Type {
		case ctrlFamilyID:
			f.ID = a.U16()
		case ctrlVersion:
			f.Version = a.U32()
		case ctrlMaxAttr:
			f.MaxAttr = a.U32()
		case ctrlGroups:
			for _, g := range Attrs(a.Data) {
				name, id := "", uint32(0)
				for _, x := range Attrs(g.Data) {
					switch x.Type {
					case ctrlGroupName:
						name = x.String()
					case ctrlGroupID:
						id = x.U32()
					}
				}
				if name != "" && id != 0 {
					f.Groups[name] = id
				}
			}
		}
	}
	return f
}
