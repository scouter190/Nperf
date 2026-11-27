//go:build !windows

package probe

import (
	"context"
	"errors"
	"net/netip"
)

// ErrARPUnsupported indica que ARP solo está disponible en Windows.
var ErrARPUnsupported = errors.New("ARP no soportado en este sistema")

type systemARP struct{}

// NewSystemARP devuelve un ARPer que informa "no soportado" fuera de Windows.
func NewSystemARP() ARPer { return systemARP{} }

func (systemARP) Probe(context.Context, netip.Addr, uint32) (bool, error) {
	return false, ErrARPUnsupported
}
