package probe

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

var tcpDst = netip.MustParseAddr("192.0.2.9")

// scriptDialer responde según el puerto: "open", "refused" o (resto) bloquea
// hasta que expira el contexto. Cada conexión abierta tarda lat en el reloj.
type scriptDialer struct {
	ports map[int]string
	lat   time.Duration
	clock *FakeClock

	cur, max atomic.Int32
	mu       sync.Mutex
	addrs    []string
	dialed   []int
}

func (s *scriptDialer) DialContext(ctx context.Context, _, addr string) (net.Conn, error) {
	host, ps, _ := net.SplitHostPort(addr)
	var port int
	for _, c := range ps {
		port = port*10 + int(c-'0')
	}
	s.mu.Lock()
	s.addrs = append(s.addrs, host)
	s.dialed = append(s.dialed, port)
	s.mu.Unlock()
	n := s.cur.Add(1)
	defer s.cur.Add(-1)
	for {
		m := s.max.Load()
		if n <= m || s.max.CompareAndSwap(m, n) {
			break
		}
	}
	switch s.ports[port] {
	case "open":
		if s.clock != nil {
			s.clock.Sleep(context.Background(), s.lat)
		}
		c, _ := net.Pipe()
		return c, nil
	case "refused":
		if s.clock != nil {
			s.clock.Sleep(context.Background(), s.lat)
		}
		return nil, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestFindTCPPortFirstRefused(t *testing.T) {
	d := &scriptDialer{ports: map[int]string{445: "refused"}}
	port, refused, ok := findTCPPort(context.Background(), Env{Dialer: d}, tcpDst, 5300)
	if !ok || port != 445 || !refused {
		t.Fatalf("port=%d refused=%v ok=%v", port, refused, ok)
	}
	if d.max.Load() > FallbackMaxParallel {
		t.Errorf("simultáneas %d > %d", d.max.Load(), FallbackMaxParallel)
	}
	for _, h := range d.addrs {
		if h != tcpDst.String() {
			t.Errorf("host inesperado %s", h)
		}
	}
}

func TestFindTCPPortStopsAfterFirst(t *testing.T) {
	// 5300 y 445 abren a la vez; los de más allá de la 1.ª tanda (4) no se lanzan.
	d := &scriptDialer{ports: map[int]string{5300: "open"}}
	port, refused, ok := findTCPPort(context.Background(), Env{Dialer: d}, tcpDst, 5300)
	if !ok || port != 5300 || refused {
		t.Fatalf("port=%d refused=%v ok=%v", port, refused, ok)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.dialed) > FallbackMaxParallel {
		t.Errorf("se lanzaron %d intentos tras responder el primero: %v", len(d.dialed), d.dialed)
	}
}

func TestFindTCPPortNone(t *testing.T) {
	d := &scriptDialer{}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, _, ok := findTCPPort(ctx, Env{Dialer: d}, tcpDst, 5300); ok {
		t.Fatal("no debería encontrar puerto")
	}
	if d.max.Load() > FallbackMaxParallel {
		t.Errorf("simultáneas %d", d.max.Load())
	}
	if _, _, ok := findTCPPort(context.Background(), Env{}, tcpDst, 5300); ok {
		t.Fatal("sin Dialer no hay puerto")
	}
}

func TestMeasureTCPOpen(t *testing.T) {
	fc := NewFakeClock(time.Unix(0, 0))
	d := &scriptDialer{ports: map[int]string{5300: "open"}, lat: 18 * time.Millisecond, clock: fc}
	st, clean, err := measureTCP(context.Background(), Env{Dialer: d, Clock: fc}, tcpDst, 5300, false)
	if err != nil || !clean {
		t.Fatalf("err=%v clean=%v", err, clean)
	}
	if st.Sent != 5 || st.Received != 5 || !st.RTTOK || st.AvgMs < 17.9 || st.AvgMs > 18.1 {
		t.Errorf("stats: %+v", st)
	}
	// 4 esperas de 500 ms - 18 ms entre medidas.
	var n int
	for _, s := range fc.Sleeps() {
		if s == FallbackInterval-18*time.Millisecond {
			n++
		}
	}
	if n != 4 {
		t.Errorf("esperas: %v", fc.Sleeps())
	}
}

func TestMeasureTCPTimeoutIsLoss(t *testing.T) {
	fc := NewFakeClock(time.Unix(0, 0))
	env := Env{Dialer: timeoutDialer{}, Clock: fc}
	st, _, err := measureTCP(context.Background(), env, tcpDst, 5300, false)
	if err != nil || st.Sent != 5 || st.Received != 0 || st.LossPct != 100 || st.RTTOK {
		t.Fatalf("err=%v stats=%+v", err, st)
	}
}

type timeoutDialer struct{}

func (timeoutDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, context.DeadlineExceeded
}

func TestMeasureTCPRefusedClean(t *testing.T) {
	fc := NewFakeClock(time.Unix(0, 0))
	d := &scriptDialer{ports: map[int]string{445: "refused"}, lat: 2 * time.Millisecond, clock: fc}
	st, clean, err := measureTCP(context.Background(), Env{Dialer: d, Clock: fc, CleanRefused: true}, tcpDst, 445, true)
	if err != nil || !clean || !st.RTTOK || st.Received != 5 {
		t.Fatalf("err=%v clean=%v stats=%+v", err, clean, st)
	}
}

func TestMeasureTCPRefusedNotClean(t *testing.T) {
	for name, tc := range map[string]struct {
		cleanEnv bool
		lat      time.Duration
	}{
		"sin limpiar": {false, 2 * time.Millisecond},
		"lento":       {true, CleanRefusedMax},
	} {
		fc := NewFakeClock(time.Unix(0, 0))
		d := &scriptDialer{ports: map[int]string{445: "refused"}, lat: tc.lat, clock: fc}
		st, clean, err := measureTCP(context.Background(), Env{Dialer: d, Clock: fc, CleanRefused: tc.cleanEnv}, tcpDst, 445, true)
		if err != nil || clean || st.RTTOK || st.AvgMs != 0 {
			t.Errorf("%s: err=%v clean=%v stats=%+v", name, err, clean, st)
		}
	}
}

func TestMeasureTCPCanceled(t *testing.T) {
	fc := NewFakeClock(time.Unix(0, 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &scriptDialer{ports: map[int]string{5300: "open"}, clock: fc}
	if _, _, err := measureTCP(ctx, Env{Dialer: d, Clock: fc}, tcpDst, 5300, false); err == nil {
		t.Fatal("esperaba error de cancelación")
	}
}
