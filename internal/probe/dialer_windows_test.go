//go:build windows

package probe

import (
	"context"
	"net"
	"testing"
	"time"
	"unsafe"
)

func TestInitialRTOStructSize(t *testing.T) {
	if n := unsafe.Sizeof(tcpInitialRTOParameters{}); n != 4 {
		t.Errorf("tcpInitialRTOParameters=%d, quiero 4", n)
	}
}

func closedLoopbackAddr(t *testing.T) string {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := l.Addr().String()
	l.Close()
	return a
}

func refusedTime(t *testing.T, d Dialer, addr string) time.Duration {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp4", addr)
	el := time.Since(start)
	if err == nil {
		c.Close()
		t.Fatalf("conexión inesperada a %s", addr)
	}
	return el
}

func TestProbeDialerRefusedFast(t *testing.T) {
	d, clean := NewProbeDialer()
	if !clean {
		t.Fatal("clean=false: SIO_TCP_INITIAL_RTO no se aplicó")
	}
	t.Logf("sin ioctl: %v", refusedTime(t, &net.Dialer{}, closedLoopbackAddr(t)))
	el := refusedTime(t, d, closedLoopbackAddr(t))
	t.Logf("con ioctl: %v", el)
	if el >= 200*time.Millisecond {
		t.Errorf("rechazo en %v, quiero < 200 ms", el)
	}
}
