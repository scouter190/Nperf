package probe

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
)

// fallbackTotalTimeout es el tope real del respaldo; variable para poder probarlo.
var fallbackTotalTimeout = FallbackTotalTimeout

// Fallback comprueba la presencia del destino sin ICMP y mide por TCP si puede.
// ARP solo se usa en enlace directo (rte.NextHop vacío) y corre en paralelo con
// TCP. Tope total FallbackTotalTimeout; ctx cancelado vuelve en cuanto los
// Dialer y ARPer respetan el contexto. Prioridad: tcp > arp > none.
func Fallback(ctx context.Context, env Env, dst netip.Addr, rte Route, firstPort int) FallbackResult {
	return runFallback(ctx, env, dst, rte, firstPort, true)
}

// CheckPresence es Fallback sin las 5 medidas (traceroute y MTU).
func CheckPresence(ctx context.Context, env Env, dst netip.Addr, rte Route, firstPort int) Presence {
	return runFallback(ctx, env, dst, rte, firstPort, false).Presence
}

func runFallback(ctx context.Context, env Env, dst netip.Addr, rte Route, firstPort int, measure bool) FallbackResult {
	ctx, cancel := context.WithTimeout(ctx, fallbackTotalTimeout)
	defer cancel()
	local := !rte.NextHop.IsValid()
	res := FallbackResult{Presence: Presence{Method: MethodNone, ARP: ARPNotApplicable}}

	var (
		wg         sync.WaitGroup
		arpPresent bool
	)
	actx, acancel := context.WithCancel(ctx)
	defer acancel()
	if local && env.ARP != nil {
		res.ARP = ARPAbsent
		wg.Add(1)
		go func() {
			defer wg.Done()
			arpPresent = probeARP(actx, env, dst, rte.IfIndex)
		}()
	}

	var st *Stats
	port, refused, found := findTCPPort(ctx, env, dst, firstPort)
	if found {
		res.Method, res.TCPPort, res.TCPRefused = MethodTCP, port, refused
		res.RTTClean = true
		if measure {
			s, clean, _ := measureTCP(ctx, env, dst, port, refused)
			st, res.RTTClean = &s, clean
			res.TCP = st
		}
	}
	if found {
		acancel() // TCP ya demostró la presencia: ARP no aporta tiempo
	}
	wg.Wait()
	if arpPresent {
		res.ARP = ARPPresent
		if !found {
			res.Method = MethodARP
		}
	}
	if measure {
		res.Note = fallbackNote(res, st, local)
	}
	return res
}

// probeARP hace hasta ARPAttempts intentos separados ARPInterval (reloj de env).
func probeARP(ctx context.Context, env Env, dst netip.Addr, ifIndex uint32) bool {
	for i := 0; i < ARPAttempts; i++ {
		if ctx.Err() != nil {
			return false
		}
		if ok, err := env.ARP.Probe(ctx, dst, ifIndex); err == nil && ok {
			return true
		}
		if i < ARPAttempts-1 {
			if env.Clock.Sleep(ctx, ARPInterval) != nil {
				return false
			}
		}
	}
	return false
}

func fallbackNote(r FallbackResult, st *Stats, local bool) string {
	switch r.Method {
	case MethodTCP:
		if r.TCPRefused && !r.RTTClean || st == nil || !st.RTTOK {
			return fmt.Sprintf(MsgTCPRefused, r.TCPPort)
		}
		return fmt.Sprintf(MsgTCPPresent, r.TCPPort, fmt.Sprintf("%.1f ms", st.AvgMs))
	case MethodARP:
		return MsgARPPresent
	}
	if local {
		return MsgNoneLocal
	}
	return MsgNoneRemote
}
