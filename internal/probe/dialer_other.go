//go:build !windows

package probe

import "net"

// NewProbeDialer devuelve un dialer normal; clean=false: fuera de Windows no
// se controlan los reintentos de SYN.
func NewProbeDialer() (Dialer, bool) { return &net.Dialer{}, false }
