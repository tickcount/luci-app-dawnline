package genl

import (
	"reflect"
	"testing"
)

// u16 and u32 are numbers as the machine writes them; nest an attribute made of attributes.
func u16(v uint16) []byte { b := make([]byte, 2); order.PutUint16(b, v); return b }
func u32(v uint32) []byte { b := make([]byte, 4); order.PutUint32(b, v); return b }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// reply is a message as the kernel sends one.
func reply(typ uint16, cmd uint8, attrs []byte) []byte {
	b := request(typ, cmd, 7, attrs)
	order.PutUint16(b[6:8], 0)
	return b
}

func TestAFamilyAsTheKernelTellsIt(t *testing.T) {
	// what `amneziawg` 3.1 answers: its number, version 3, 34 attributes, one group called auth
	groups := attr(1|0x8000, cat(attr(ctrlGroupName, []byte("auth\x00")), attr(ctrlGroupID, u32(9))))
	raw := reply(ctrl, 1, cat(
		attr(ctrlFamilyName, []byte("amneziawg\x00")), attr(ctrlFamilyID, u16(31)), attr(ctrlVersion, u32(3)),
		attr(4, u32(0)), attr(ctrlMaxAttr, u32(34)), attr(ctrlGroups|0x8000, groups)))
	msgs, err := messages(raw)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("the answer: %v, %v", msgs, err)
	}
	got := familyOf(msgs[0])
	want := Family{ID: 31, Version: 3, MaxAttr: 34, Groups: map[string]uint32{"auth": 9}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the family: %+v, not %+v", got, want)
	}
	// the question names the family, NUL and all, padded to four
	q := getFamily("amneziawg", 1)
	if len(q)%4 != 0 || int(order.Uint32(q[0:4])) != len(q) || order.Uint16(q[4:6]) != ctrl || q[headerLen] != ctrlGetFamily {
		t.Errorf("the question: % x", q)
	}
	if as := Attrs(q[headerLen+genlHeaderLen:]); len(as) != 1 || as[0].Type != ctrlFamilyName || as[0].String() != "amneziawg" {
		t.Errorf("the question's attributes: %+v", as)
	}
}

func TestRefusalsAndWhatIsCutShort(t *testing.T) {
	// no such family: errno 2, as NLMSG_ERROR carries it (negative)
	no := request(typeError, 0, 1, nil)[:headerLen]
	no = append(no, u32(uint32(0xfffffffe))...)
	order.PutUint32(no[0:4], uint32(len(no)))
	if _, err := messages(no); err != ErrNo(2) {
		t.Errorf("a refusal: %v", err)
	}
	// an acknowledgement is no refusal, and two messages in one read are two
	ack := request(typeError, 0, 1, nil)[:headerLen]
	ack = append(ack, u32(0)...)
	order.PutUint32(ack[0:4], uint32(len(ack)))
	two := cat(ack, reply(31, 2, attr(1, u32(5))), reply(31, 2, attr(2, []byte("dawn0\x00"))))
	msgs, err := messages(two)
	if err != nil || len(msgs) != 2 || msgs[0].Cmd != 2 || msgs[1].Family != 31 {
		t.Errorf("two messages after an acknowledgement: %+v, %v", msgs, err)
	}
	if as := Attrs(msgs[1].Attrs); len(as) != 1 || as[0].String() != "dawn0" {
		t.Errorf("the second one's attributes: %+v", as)
	}
	// a message that says it is longer than what came
	if _, err := messages(two[:len(two)-3]); err == nil {
		t.Error("a message cut short was taken")
	}
	// attributes cut short: what came whole is kept, nothing is read past the end
	whole := cat(attr(1, u32(5)), attr(2, []byte("abc\x00")))
	for cut := 0; cut <= len(whole); cut++ {
		as := Attrs(whole[:cut])
		if cut < 8 && len(as) != 0 || cut >= 8 && cut < len(whole) && len(as) != 1 || cut == len(whole) && len(as) != 2 {
			t.Errorf("cut at %d: %d attributes", cut, len(as))
		}
	}
	if a := (Attr{Data: []byte{1}}); a.U16() != 0 || a.U32() != 0 {
		t.Error("a number read from too few bytes")
	}
}
