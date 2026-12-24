package fakepeer

import (
	"encoding/binary"
	"net"
	"sort"
	"time"
)

// MWLClass is the Modality Worklist Information Model - FIND.
const MWLClass = "1.2.840.10008.5.1.4.31"

// Pending is the C-FIND status of a response that carries an item.
const Pending = 0xFF00

// FindResponse is one scripted C-FIND-RSP.
type FindResponse struct {
	Status     uint16
	Identifier []byte // nil: no data set
	Comment    string // Error Comment (0000,0902)
}

// FindScript makes the peer answer C-FIND.
type FindScript struct {
	Responses []FindResponse
	Endless   bool // repeat the first response until C-CANCEL
	Deaf      bool // with Endless: also after C-CANCEL
	Abort     bool // A-ABORT after the responses
}

// Elem is one data set element for test identifiers, implicit VR little
// endian. Items, when not nil, makes it a sequence.
type Elem struct {
	Tag   uint32
	Value string
	Items [][]Elem
}

// Dataset encodes elements in tag order. The peer has its own encoder so
// the worker's reader is not checked against itself.
func Dataset(es []Elem) []byte {
	es = append([]Elem{}, es...)
	sort.Slice(es, func(i, j int) bool { return es[i].Tag < es[j].Tag })
	out := []byte{}
	for _, e := range es {
		v := []byte(e.Value)
		for _, it := range e.Items {
			v = append(v, elem(0xFFFEE000, Dataset(it))...)
		}
		if len(v)%2 == 1 {
			v = append(v, ' ')
		}
		out = append(out, elem(e.Tag, v)...)
	}
	return out
}

// writePDV sends one command (ctrl 0x03) or data set (ctrl 0x02) fragment,
// split so that no PDU is larger than 16 KiB.
func writePDV(c net.Conn, pcid, ctrl byte, b []byte) error {
	const chunk = 16000
	for {
		part, flag := b, ctrl
		if len(b) > chunk {
			part, flag = b[:chunk], ctrl&^0x02
		}
		h := make([]byte, 4)
		binary.BigEndian.PutUint32(h, uint32(len(part)+2)) // #nosec G115 -- at most chunk bytes
		if _, err := c.Write(pdu(PDUData, append(append(h, pcid, flag), part...))); err != nil {
			return err
		}
		if b = b[len(part):]; len(b) == 0 {
			return nil
		}
	}
}

func (p *Peer) writeFind(c net.Conn, pcid byte, msgID uint16, r FindResponse) error {
	kind := uint16(0x0101)
	if r.Identifier != nil {
		kind = 0x0001
	}
	es := [][]byte{elem(0x00000002, uidVal(MWLClass)), elem(0x00000100, us(0x8020)), elem(0x00000120, us(msgID)),
		elem(0x00000800, us(kind)), elem(0x00000900, us(r.Status))}
	if r.Comment != "" {
		v := []byte(r.Comment)
		if len(v)%2 == 1 {
			v = append(v, ' ')
		}
		es = append(es, elem(0x00000902, v))
	}
	if err := writePDV(c, pcid, 0x03, encodeCmd(es...)); err != nil {
		return err
	}
	if r.Identifier == nil {
		return nil
	}
	return writePDV(c, pcid, 0x02, r.Identifier)
}

// find answers a C-FIND-RQ. An endless answer runs in its own goroutine so
// the peer still reads the C-CANCEL. It returns false when the connection
// should end.
func (p *Peer) find(c net.Conn, pcid byte, msgID uint16, st *connState) bool {
	s := p.script.Find
	if s.Endless {
		st.cancel = make(chan struct{})
		p.wg.Add(1)
		go func(cancel chan struct{}) {
			defer p.wg.Done()
			for {
				select {
				case <-cancel:
					_ = p.writeFind(c, pcid, msgID, FindResponse{Status: 0xFE00})
					return
				case <-time.After(5 * time.Millisecond):
				}
				if p.writeFind(c, pcid, msgID, s.Responses[0]) != nil {
					return
				}
			}
		}(st.cancel)
		return true
	}
	for _, r := range s.Responses {
		if p.writeFind(c, pcid, msgID, r) != nil {
			return false
		}
	}
	if s.Abort {
		_, _ = c.Write(Abort(0, 0))
		return false
	}
	return true
}
