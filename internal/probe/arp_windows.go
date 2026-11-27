//go:build windows

package probe

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procSendARP       = modIphlpapi.NewProc("SendARP")
	procGetIpNetEntry = modIphlpapi.NewProc("GetIpNetEntry2")
	procGetTickCount  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
)

// nlnsReachable es NlnsReachable de NL_NEIGHBOR_STATE.
const nlnsReachable = 5

// mibIPNetRow2 es MIB_IPNET_ROW2 (88 B en amd64). La MAC se declara solo para
// respetar el diseño; nunca se lee ni sale de este archivo.
type mibIPNetRow2 struct {
	Address          sockaddrInet
	InterfaceIndex   uint32
	InterfaceLuid    uint64
	PhysicalAddress  [32]byte
	PhysicalAddrLen  uint32
	State            int32
	Flags            uint8
	_                [3]byte
	ReachabilityTime uint32 // LastReachable / LastUnreachable (ms de GetTickCount)
}

type systemARP struct{}

// NewSystemARP devuelve el ARPer real de Windows (sin administrador).
func NewSystemARP() ARPer { return systemARP{} }

func tickCount() uint32 {
	r, _, _ := procGetTickCount.Call()
	return uint32(r)
}

// Probe envía un ARP con SendARP y consulta la caché con GetIpNetEntry2. Solo
// devuelve true si la entrada está Reachable y se confirmó después de empezar
// el intento (una entrada vieja de la caché no cuenta). La MAC se descarta.
func (systemARP) Probe(ctx context.Context, dst netip.Addr, ifIndex uint32) (bool, error) {
	if !dst.Is4() {
		return false, fmt.Errorf("ARP solo IPv4: %v", dst)
	}
	if ifIndex == 0 {
		return false, errors.New("ARP: interfaz desconocida")
	}
	type res struct {
		ok  bool
		err error
	}
	ch := make(chan res, 1)
	start := tickCount()
	go func() {
		b := dst.As4()
		ip := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
		var mac [2]uint32
		macLen := uint32(6)
		r, _, _ := procSendARP.Call(uintptr(ip), 0, uintptr(unsafe.Pointer(&mac[0])), uintptr(unsafe.Pointer(&macLen)))
		mac = [2]uint32{} // la MAC se descarta
		if r != 0 {
			ch <- res{false, nil} // sin respuesta: ausente
			return
		}
		var row mibIPNetRow2
		row.Address = newSockaddrInet4(dst)
		row.InterfaceIndex = ifIndex
		r, _, _ = procGetIpNetEntry.Call(uintptr(unsafe.Pointer(&row)))
		if r != 0 {
			ch <- res{false, fmt.Errorf("GetIpNetEntry2: código %d", r)}
			return
		}
		ok := row.State == nlnsReachable && int32(row.ReachabilityTime-start) >= 0
		ch <- res{ok, nil}
	}()
	select {
	case r := <-ch:
		return r.ok, r.err
	case <-ctx.Done():
		return false, ctx.Err()
	}
}
