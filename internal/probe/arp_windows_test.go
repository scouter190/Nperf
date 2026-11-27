//go:build windows

package probe

import (
	"context"
	"net/netip"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestIPNetRowSize(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("tamaños verificados para amd64")
	}
	if n := unsafe.Sizeof(mibIPNetRow2{}); n != 88 {
		t.Errorf("mibIPNetRow2=%d, quiero 88", n)
	}
	var r mibIPNetRow2
	if o := unsafe.Offsetof(r.PhysicalAddress); o != 40 {
		t.Errorf("offset PhysicalAddress=%d, quiero 40", o)
	}
	if o := unsafe.Offsetof(r.State); o != 76 {
		t.Errorf("offset State=%d, quiero 76", o)
	}
	if o := unsafe.Offsetof(r.Flags); o != 80 {
		t.Errorf("offset Flags=%d, quiero 80", o)
	}
	if o := unsafe.Offsetof(r.ReachabilityTime); o != 84 {
		t.Errorf("offset ReachabilityTime=%d, quiero 84", o)
	}
}

func TestSystemARPNoPanic(t *testing.T) {
	a := NewSystemARP()
	targets := []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	if gw, err := NewSystemRouter().Gateway(); err == nil && gw.IsValid() {
		targets = append(targets, gw)
	}
	for _, ip := range targets {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ok, err := a.Probe(ctx, ip, 1)
		cancel()
		t.Logf("%v: ok=%v err=%v", ip, ok, err)
	}
	if ok, err := a.Probe(context.Background(), netip.MustParseAddr("127.0.0.1"), 0); ok || err == nil {
		t.Errorf("ifIndex 0 debe dar error controlado: %v %v", ok, err)
	}
}
