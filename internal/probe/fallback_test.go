package probe

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeARP struct {
	calls   atomic.Int32
	okAt    int // intento (1-based) en que responde; 0 = nunca
	blockOn bool
}

func (f *fakeARP) Probe(ctx context.Context, _ netip.Addr, _ uint32) (bool, error) {
	n := int(f.calls.Add(1))
	if f.blockOn {
		<-ctx.Done()
		return false, ctx.Err()
	}
	return f.okAt != 0 && n >= f.okAt, nil
}

var (
	directRoute = Route{IfIndex: 3}
	viaGateway  = Route{IfIndex: 3, NextHop: netip.MustParseAddr("192.0.2.1")}
)

func newFbEnv(d Dialer, a ARPer) (Env, *FakeClock) {
	fc := NewFakeClock(time.Unix(0, 0))
	return Env{Dialer: d, ARP: a, Clock: fc, CleanRefused: true}, fc
}

func TestFallbackTCPOpen(t *testing.T) {
	fc0 := NewFakeClock(time.Unix(0, 0))
	d := &scriptDialer{ports: map[int]string{445: "open"}, lat: 5 * time.Millisecond, clock: fc0}
	env, _ := newFbEnv(d, &fakeARP{})
	env.Clock = fc0
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodTCP || r.TCPPort != 445 || r.TCP == nil || r.TCP.Sent != 5 || r.TCP.Received != 5 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Note, "responde por TCP 445") || !strings.Contains(r.Note, "latencia media") {
		t.Errorf("nota: %q", r.Note)
	}
}

func TestFallbackRefusedDirty(t *testing.T) {
	fc := NewFakeClock(time.Unix(0, 0))
	d := &scriptDialer{ports: map[int]string{445: "refused"}, lat: time.Second, clock: fc}
	env, _ := newFbEnv(d, nil)
	env.Clock, env.CleanRefused = fc, false
	r := Fallback(context.Background(), env, tcpDst, viaGateway, 5300)
	if r.Method != MethodTCP || !r.TCPRefused || r.RTTClean || r.TCP.RTTOK {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Note, "latencia no medible") {
		t.Errorf("nota: %q", r.Note)
	}
}

func TestFallbackARPOnly(t *testing.T) {
	env, _ := newFbEnv(&scriptDialer{}, &fakeARP{okAt: 3})
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodARP || r.ARP != ARPPresent || r.Note != MsgARPPresent {
		t.Fatalf("%+v", r)
	}
}

func TestFallbackARPThirdAttemptSpacing(t *testing.T) {
	a := &fakeARP{okAt: 3}
	env, fc := newFbEnv(timeoutDialer{}, a)
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodARP || a.calls.Load() != 3 {
		t.Fatalf("%+v llamadas=%d", r, a.calls.Load())
	}
	var n int
	for _, s := range fc.Sleeps() {
		if s == ARPInterval {
			n++
		}
	}
	if n != 2 {
		t.Errorf("esperas ARP: %v", fc.Sleeps())
	}
}

func TestFallbackNoneLocalAndRemote(t *testing.T) {
	a := &fakeARP{}
	env, fc := newFbEnv(timeoutDialer{}, a)
	start := fc.Now()
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodNone || r.ARP != ARPAbsent || r.Note != MsgNoneLocal || a.calls.Load() != 3 {
		t.Fatalf("%+v", r)
	}
	if fc.Now().Sub(start) > FallbackTotalTimeout {
		t.Errorf("tardó %v", fc.Now().Sub(start))
	}

	a2 := &fakeARP{okAt: 1}
	env, _ = newFbEnv(timeoutDialer{}, a2)
	r = Fallback(context.Background(), env, tcpDst, viaGateway, 5300)
	if r.Method != MethodNone || r.ARP != ARPNotApplicable || r.Note != MsgNoneRemote || a2.calls.Load() != 0 {
		t.Fatalf("%+v llamadas=%d", r, a2.calls.Load())
	}
}

func TestCheckPresenceNoMeasures(t *testing.T) {
	d := &scriptDialer{ports: map[int]string{445: "open"}}
	env, _ := newFbEnv(d, &fakeARP{})
	p := CheckPresence(context.Background(), env, tcpDst, directRoute, 5300)
	if p.Method != MethodTCP || p.TCPPort != 445 {
		t.Fatalf("%+v", p)
	}
	// Solo se probó la búsqueda: ningún puerto más allá de los intentos previos al 445.
	d.mu.Lock()
	defer d.mu.Unlock()
	var n445 int
	for _, port := range d.dialed {
		if port == 445 {
			n445++
		}
	}
	if n445 != 1 {
		t.Errorf("445 conectado %d veces (sin medidas)", n445)
	}
}

func TestFallbackCancelFast(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	d := &scriptDialer{} // todos bloquean hasta el contexto
	a := &fakeARP{blockOn: true}
	env, _ := newFbEnv(d, a)
	env.Clock = RealClock{}
	done := make(chan FallbackResult, 1)
	go func() { done <- Fallback(ctx, env, tcpDst, directRoute, 5300) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case r := <-done:
		if r.Method != MethodNone {
			t.Errorf("%+v", r)
		}
	case <-time.After(time.Second):
		t.Fatal("la cancelación tardó más de 1 s")
	}
	d.mu.Lock()
	n := len(d.dialed)
	d.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.dialed) != n {
		t.Errorf("diales tras cancelar: %d -> %d", n, len(d.dialed))
	}
}

func TestFallbackARPErrorIsAbsent(t *testing.T) {
	env, _ := newFbEnv(timeoutDialer{}, errARP{})
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodNone || r.ARP != ARPAbsent {
		t.Fatalf("%+v", r)
	}
}

type errARP struct{}

func (errARP) Probe(context.Context, netip.Addr, uint32) (bool, error) {
	return false, errors.New("fallo")
}

func TestFallbackWaitsARPWhenTCPFindsNothing(t *testing.T) {
	a := &fakeARP{okAt: 3}
	env, _ := newFbEnv(timeoutDialer{}, a)
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodARP || r.ARP != ARPPresent || a.calls.Load() != 3 {
		t.Fatalf("%+v llamadas=%d", r, a.calls.Load())
	}
}

func TestFallbackRealTotalTimeout(t *testing.T) {
	old := fallbackTotalTimeout
	fallbackTotalTimeout = 100 * time.Millisecond
	defer func() { fallbackTotalTimeout = old }()
	env, _ := newFbEnv(&scriptDialer{}, &fakeARP{blockOn: true})
	env.Clock = RealClock{}
	start := time.Now()
	r := Fallback(context.Background(), env, tcpDst, directRoute, 5300)
	if r.Method != MethodNone || time.Since(start) > time.Second {
		t.Fatalf("%+v en %v", r, time.Since(start))
	}
}
