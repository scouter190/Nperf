//go:build windows

package probe

import (
	"net"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sioTCPInitialRTO es SIO_TCP_INITIAL_RTO (_WSAIOW(IOC_VENDOR, 17)).
const sioTCPInitialRTO = 0x98000011

// noSynRetransmissions es TCP_INITIAL_RTO_NO_SYN_RETRANSMISSIONS ((UCHAR)-2).
const noSynRetransmissions = 0xFE

// tcpInitialRTOParameters es TCP_INITIAL_RTO_PARAMETERS (4 B con relleno).
type tcpInitialRTOParameters struct {
	Rtt                   uint16 // 0 = valor por defecto
	MaxSynRetransmissions uint8
	_                     uint8
}

func setNoSynRetry(h windows.Handle) error {
	p := tcpInitialRTOParameters{MaxSynRetransmissions: noSynRetransmissions}
	var ret uint32
	return windows.WSAIoctl(h, sioTCPInitialRTO, (*byte)(unsafe.Pointer(&p)),
		uint32(unsafe.Sizeof(p)), nil, 0, &ret, nil, 0)
}

// NewProbeDialer devuelve un dialer cuyos sockets no reintentan el SYN, de modo
// que el tiempo hasta un RST es latencia real. clean=false si el ioctl falla
// (se comprueba con un socket de prueba). Sin administrador.
func NewProbeDialer() (Dialer, bool) {
	clean := false
	if s, err := windows.Socket(windows.AF_INET, windows.SOCK_STREAM, windows.IPPROTO_TCP); err == nil {
		clean = setNoSynRetry(s) == nil
		_ = windows.Closesocket(s)
	}
	d := &net.Dialer{}
	if clean {
		d.Control = func(_, _ string, c syscall.RawConn) error {
			var ierr error
			if err := c.Control(func(fd uintptr) { ierr = setNoSynRetry(windows.Handle(fd)) }); err != nil {
				return err
			}
			return ierr
		}
	}
	return d, clean
}
