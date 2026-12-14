package ae_test

// RWS fork change 3 (ANOM-015): after an A-ASSOCIATE-RJ the SCP leaves the
// connection open until the requestor closes it, or until ARTIM expires
// (PS3.8 Sta13, AE-8). Upstream closed at once.

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/godicom-dev/gonetdicom/ae"
	"github.com/godicom-dev/gonetdicom/pdu"
)

// rejectedConn sends an RQ the SCP rejects and returns the connection after
// the RJ has been read.
func rejectedConn(t *testing.T, addr string, rq *pdu.AAssociateRQ) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := pdu.Write(conn, rq); err != nil {
		t.Fatalf("write RQ: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	raw, err := pdu.Read(conn)
	if err != nil {
		t.Fatalf("read RJ: %v", err)
	}
	if _, ok := raw.(*pdu.AAssociateRJ); !ok {
		t.Fatalf("expected A-ASSOCIATE-RJ, got %T", raw)
	}
	return conn
}

// closedWithin reports whether the SCP closes conn within d: true on EOF or
// reset, false when the read times out with the connection still open.
func closedWithin(t *testing.T, conn net.Conn, d time.Duration) bool {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(d))
	n, err := conn.Read(make([]byte, 1))
	if n != 0 {
		t.Fatalf("SCP sent %d more byte(s) after the RJ", n)
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}
	return true // io.EOF or a reset: the SCP closed
}

// The SCP keeps the connection open after the RJ while ARTIM runs, and then
// closes it itself, for each rejection path.
func TestSCPWaitsForPeerCloseAfterReject(t *testing.T) {
	t.Parallel()
	const artim = 1500 * time.Millisecond
	for _, tc := range []struct {
		name string
		rq   func() *pdu.AAssociateRQ
	}{
		{"wrong called AE title", func() *pdu.AAssociateRQ { return associateRQ("WRONG_AE") }},
		{"unsupported protocol version", func() *pdu.AAssociateRQ {
			rq := associateRQ("REAL_SCP")
			rq.ProtocolVersion = 0x0002
			return rq
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			addr := serveSCP(t, ae.ServerConfig{AETitle: "REAL_SCP", ARTIMTimeout: artim})
			conn := rejectedConn(t, addr, tc.rq())
			start := time.Now()
			if closedWithin(t, conn, 500*time.Millisecond) {
				t.Fatal("SCP closed the connection straight after the RJ; it must wait for the requestor (ARTIM)")
			}
			if !closedWithin(t, conn, 5*time.Second) {
				t.Fatal("SCP never closed the connection after ARTIM expired")
			}
			if took := time.Since(start); took < artim-100*time.Millisecond {
				t.Fatalf("SCP closed after %v, before ARTIM (%v)", took, artim)
			}
		})
	}
}

// When the requestor closes first, the SCP's handler ends right away (it does
// not sit out ARTIM): the next association is served immediately even with a
// one-slot limit.
func TestSCPRejectEndsWhenPeerCloses(t *testing.T) {
	t.Parallel()
	addr := serveSCP(t, ae.ServerConfig{AETitle: "REAL_SCP", ARTIMTimeout: time.Minute, MaxConcurrentAssociations: 1})
	conn := rejectedConn(t, addr, associateRQ("WRONG_AE"))
	_ = conn.Close()
	time.Sleep(200 * time.Millisecond)
	got := associate(t, addr, associateRQ("REAL_SCP"))
	if _, ok := got.(*pdu.AAssociateAC); !ok {
		t.Fatalf("association after the rejected one: got %T, want A-ASSOCIATE-AC (the rejected handler still holds the slot)", got)
	}
}

// A negative ARTIMTimeout keeps the old behaviour: close straight after the RJ.
func TestSCPNegativeARTIMClosesAtOnce(t *testing.T) {
	t.Parallel()
	addr := serveSCP(t, ae.ServerConfig{AETitle: "REAL_SCP", ARTIMTimeout: -1})
	conn := rejectedConn(t, addr, associateRQ("WRONG_AE"))
	if !closedWithin(t, conn, 2*time.Second) {
		t.Fatal("ARTIMTimeout < 0: SCP did not close at once")
	}
}

// Data a rejected peer keeps sending is discarded, at most 64 KiB, and does
// not extend the wait beyond ARTIM: the SCP closes after the cap or ARTIM,
// whichever comes first.
func TestSCPRejectDiscardsLateDataWithinARTIM(t *testing.T) {
	t.Parallel()
	const artim = time.Second
	addr := serveSCP(t, ae.ServerConfig{AETitle: "REAL_SCP", ARTIMTimeout: artim})
	conn := rejectedConn(t, addr, associateRQ("WRONG_AE"))
	start := time.Now()
	stop := make(chan struct{})
	go func() {
		buf := make([]byte, 1024)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := conn.Write(buf); err != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	defer close(stop)
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.Copy(io.Discard, conn); err != nil && errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("SCP kept the connection open while the peer kept sending")
	}
	if took := time.Since(start); took > artim+3*time.Second {
		t.Fatalf("SCP closed after %v; late data must not extend ARTIM (%v)", took, artim)
	}
}

// The overload rejection (MaxConcurrentAssociations) waits for the peer too.
func TestSCPOverloadRejectWaitsForPeerClose(t *testing.T) {
	t.Parallel()
	addr := serveSCP(t, ae.ServerConfig{AETitle: "REAL_SCP", ARTIMTimeout: 1500 * time.Millisecond, MaxConcurrentAssociations: 1})
	hold, err := net.Dial("tcp", addr) // occupies the only slot
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Close() }()
	if err := pdu.Write(hold, associateRQ("REAL_SCP")); err != nil {
		t.Fatal(err)
	}
	_ = hold.SetReadDeadline(time.Now().Add(5 * time.Second))
	if raw, err := pdu.Read(hold); err != nil {
		t.Fatal(err)
	} else if _, ok := raw.(*pdu.AAssociateAC); !ok {
		t.Fatalf("first association: got %T", raw)
	}
	conn := rejectedConn(t, addr, associateRQ("REAL_SCP"))
	if closedWithin(t, conn, 500*time.Millisecond) {
		t.Fatal("overload RJ: SCP closed straight after the RJ")
	}
	if !closedWithin(t, conn, 5*time.Second) {
		t.Fatal("overload RJ: SCP never closed after ARTIM")
	}
}
