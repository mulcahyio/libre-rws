package fakepeer

import (
	"encoding/binary"
	"errors"
	"net"
	"strings"
)

// MPPSClass is the Modality Performed Procedure Step SOP Class.
const MPPSClass = "1.2.840.10008.3.1.2.3.3"

// NMessage is one N-CREATE or N-SET request the peer received.
type NMessage struct {
	Create     bool
	ID         uint16
	Class, UID string
	Data       []byte
}

// NReply is the answer. The zero value is Success without optional fields.
type NReply struct {
	Status     uint16
	Class, UID string // Affected SOP Class and Instance UID, when not ""
	Comment    string
	ErrorID    uint16
	Command    uint16 // 0: the right one
	ID         uint16 // 0: the request's
	NoStatus   bool
}

// Flat is one element of a data set, with the elements of items after their
// sequence.
type Flat struct {
	Tag   uint32
	Value string
}

var mppsSequences = map[uint32]bool{0x00400270: true, 0x00081110: true, 0x00081120: true, 0x00321064: true, 0x00400008: true,
	0x00081032: true, 0x00400260: true, 0x00400340: true, 0x00081140: true, 0x00400220: true}

// Flatten reads an implicit VR little endian MPPS data set.
func Flatten(b []byte) ([]Flat, error) {
	var out []Flat
	for len(b) > 0 {
		if len(b) < 8 {
			return nil, errors.New("truncated element")
		}
		tag := uint32(binary.LittleEndian.Uint16(b))<<16 | uint32(binary.LittleEndian.Uint16(b[2:]))
		n := binary.LittleEndian.Uint32(b[4:])
		b = b[8:]
		if tag>>16 == 0xFFFE {
			continue
		}
		if mppsSequences[tag] {
			out = append(out, Flat{Tag: tag})
			continue
		}
		if uint64(n) > uint64(len(b)) {
			return nil, errors.New("element runs past the data set")
		}
		out = append(out, Flat{tag, strings.TrimRight(string(b[:n]), " \x00")})
		b = b[n:]
	}
	return out, nil
}

// Values are the values of a tag, in order.
func Values(fs []Flat, tag uint32) []string {
	var out []string
	for _, f := range fs {
		if f.Tag == tag {
			out = append(out, f.Value)
		}
	}
	return out
}

// MPPSSCP returns a handler that behaves as PS3.4 F.7.2 asks of an SCP. It
// keeps the state of each instance in state (UID to status).
func MPPSSCP(state map[string]string) func(NMessage) *NReply {
	return func(m NMessage) *NReply {
		fs, err := Flatten(m.Data)
		st := Values(fs, 0x00400252)
		old, known := state[m.UID]
		switch {
		case err != nil || len(st) != 1:
			return &NReply{Status: 0x0110}
		case m.Create && st[0] != "IN PROGRESS":
			return &NReply{Status: 0x0106}
		case m.Create && known:
			return &NReply{Status: 0x0111, UID: m.UID}
		case !m.Create && !known:
			return &NReply{Status: 0x0112, UID: m.UID}
		case !m.Create && old != "IN PROGRESS":
			return &NReply{Status: 0x0110, Comment: "Performed Procedure Step Object may no longer be updated", ErrorID: 0xA710}
		}
		state[m.UID] = st[0]
		return &NReply{Class: m.Class, UID: m.UID}
	}
}

// mpps answers an N-CREATE-RQ or N-SET-RQ. A nil reply sends nothing; it
// returns false when the connection should end.
func (p *Peer) mpps(c net.Conn, pcid byte, cs cmdSet, rec *Conn, st *connState) bool {
	m := NMessage{Create: cs.us(0x00000100) == 0x0140, ID: cs.us(0x00000110), Data: append([]byte{}, st.data...)}
	class, uid := uint32(0x00000003), uint32(0x00001001) // Requested SOP Class and Instance UID
	cmd := uint16(0x8120)
	if m.Create {
		class, uid, cmd = 0x00000002, 0x00001000, 0x8140
	}
	m.Class, m.UID = uidText(cs[class]), uidText(cs[uid])
	var r *NReply
	p.update(func() {
		rec.NMessages = append(rec.NMessages, m)
		if p.script.MPPS != nil {
			r = p.script.MPPS(m)
		}
	})
	if r == nil {
		return !p.script.MPPSAbort
	}
	if r.Command != 0 {
		cmd = r.Command
	}
	id := m.ID
	if r.ID != 0 {
		id = r.ID
	}
	var es [][]byte
	if r.Class != "" {
		es = append(es, elem(0x00000002, uidVal(r.Class)))
	}
	es = append(es, elem(0x00000100, us(cmd)), elem(0x00000120, us(id)), elem(0x00000800, us(0x0101)))
	if !r.NoStatus {
		es = append(es, elem(0x00000900, us(r.Status)))
	}
	if r.Comment != "" {
		v := []byte(r.Comment)
		if len(v)%2 == 1 {
			v = append(v, ' ')
		}
		es = append(es, elem(0x00000902, v))
	}
	if r.ErrorID != 0 {
		es = append(es, elem(0x00000903, us(r.ErrorID)))
	}
	if r.UID != "" {
		es = append(es, elem(0x00001000, uidVal(r.UID)))
	}
	return writePDV(c, pcid, 0x03, encodeCmd(es...)) == nil
}
