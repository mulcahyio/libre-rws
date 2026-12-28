//go:build engines

package engine

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// answerOnce answers one A-ASSOCIATE-RQ with the bytes and closes.
func answerOnce(t *testing.T, answer []byte) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		if _, _, err := readAssociateRQ(conn); err == nil {
			_, _ = conn.Write(answer)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// A refusal that arrives before the requesting thread looks at the connection
// is reported as what it is. The slow worker makes this order certain; the
// normal worker is the control.
//
// Verifies: DVT-SRS-143, DVT-SRS-196
func TestFastRefusalReportedAsReceived(t *testing.T) {
	reject := []byte{0x03, 0, 0, 0, 0, 4, 0, 1, 1, 7} // called AE title not recognised
	abort := []byte{0x07, 0, 0, 0, 0, 4, 0, 0, 2, 1}  // by the service provider
	normal := RealConfig(t)
	slow := normal
	slow.Worker = "../../worker/testdata/slow_requestor.py"
	for name, c := range map[string]Config{"normal": normal, "slow": slow} {
		t.Run(name, func(t *testing.T) {
			peer := func(answer []byte) Peer {
				return Peer{Host: "127.0.0.1", Port: answerOnce(t, answer), CalledAET: "PROBE", CallingAET: "LIBREDVT", Timeout: 5 * time.Second}
			}
			if r, raw, err := c.Echo(context.Background(), peer(reject)); err != nil || !r.Rejected || r.Error != "association rejected" {
				t.Errorf("echo, rejected: %v %+v\n%s", err, r, raw)
			}
			if r, raw, err := c.Echo(context.Background(), peer(abort)); err != nil || r.Rejected || r.Error != "association aborted" {
				t.Errorf("echo, aborted: %v %+v\n%s", err, r, raw)
			}

			mwl := func(answer []byte) (string, string) {
				r, raw, err := c.MWL(context.Background(), peer(answer), MwlRequest{MaxItems: 10})
				if err != nil || r.Associated || len(r.Exchanges) != 1 || r.Exchanges[0].Association == nil {
					t.Fatalf("mwl: %v %+v\n%s", err, r, raw)
				}
				a := r.Exchanges[0].Association
				if a.Reject != nil && (a.Reject.Result != 1 || a.Reject.Source != 1 || a.Reject.Reason != 7) {
					t.Errorf("mwl: reject values %+v", a.Reject)
				}
				return a.Result, raw
			}
			if got, raw := mwl(reject); got != "rejected" {
				t.Errorf("mwl, rejected: %q\n%s", got, raw)
			}
			if got, raw := mwl(abort); got != "aborted" {
				t.Errorf("mwl, aborted: %q\n%s", got, raw)
			}

			// Nobody listens: neither rejected nor accepted.
			p := peer(reject)
			p.Port = freeTCPPort(t)
			if r, _, err := c.Echo(context.Background(), p); err != nil || r.Rejected || r.Associated || strings.Contains(r.Error, "reject") {
				t.Errorf("echo, no server: %v %+v", err, r)
			}
		})
	}
}
