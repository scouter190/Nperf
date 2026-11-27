package probe

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// findTCPPort busca el primer puerto de FallbackPorts que responde (acepta o
// rechaza con RST): máx. FallbackMaxParallel intentos a la vez, cada uno con
// FallbackDialTimeout. Al responder el primero se cancela el resto y no se
// lanzan más. Solo se conecta a la IP del destino.
func findTCPPort(ctx context.Context, env Env, dst netip.Addr, firstPort int) (port int, refused, found bool) {
	if env.Dialer == nil {
		return 0, false, false
	}
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, FallbackMaxParallel)
	)
	record := func(p int, ref bool) {
		mu.Lock()
		defer mu.Unlock()
		if !found {
			port, refused, found = p, ref, true
			cancel()
		}
	}
loop:
	for _, p := range FallbackPorts(firstPort) {
		select {
		case sem <- struct{}{}:
		case <-sctx.Done():
			break loop
		}
		if sctx.Err() != nil {
			<-sem
			break
		}
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			defer func() { <-sem }()
			dctx, dcancel := context.WithTimeout(sctx, FallbackDialTimeout)
			defer dcancel()
			conn, err := env.Dialer.DialContext(dctx, "tcp4", net.JoinHostPort(dst.String(), strconv.Itoa(p)))
			if err == nil {
				conn.Close()
				record(p, false)
				return
			}
			if sctx.Err() == nil && isRefused(err) {
				record(p, true)
			}
		}(p)
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	return port, refused, found
}

// measureTCP hace FallbackSamples conexiones al puerto elegido, una cada
// FallbackInterval (env.Clock). El RTT es el tiempo hasta conectar o recibir
// el RST; un timeout es pérdida. Con RST solo es RTT válido si env.CleanRefused
// y tarda menos de CleanRefusedMax; si no, clean=false y las estadísticas
// no llevan RTT (RTTOK false).
func measureTCP(ctx context.Context, env Env, dst netip.Addr, port int, refused bool) (st Stats, clean bool, err error) {
	addr := net.JoinHostPort(dst.String(), strconv.Itoa(port))
	replies := make([]Reply, 0, FallbackSamples)
	clean = true
	for i := 0; i < FallbackSamples; i++ {
		start := env.Clock.Now()
		dctx, cancel := context.WithTimeout(ctx, FallbackDialTimeout)
		conn, derr := env.Dialer.DialContext(dctx, "tcp4", addr)
		cancel()
		elapsed := env.Clock.Now().Sub(start)
		if ctx.Err() != nil {
			return NewStats(replies), false, ctx.Err()
		}
		switch {
		case derr == nil:
			conn.Close()
			replies = append(replies, Reply{Status: StatusOK, RTTms: tcpMs(elapsed)})
		case isRefused(derr):
			if !env.CleanRefused || elapsed >= CleanRefusedMax {
				clean = false
			}
			replies = append(replies, Reply{Status: StatusOK, RTTms: tcpMs(elapsed)})
		default:
			replies = append(replies, Reply{Status: StatusTimeout, Reason: "sin respuesta (timeout)"})
		}
		if i < FallbackSamples-1 {
			wait := FallbackInterval - env.Clock.Now().Sub(start)
			if serr := env.Clock.Sleep(ctx, wait); serr != nil {
				return NewStats(replies), false, serr
			}
		}
	}
	st = NewStats(replies)
	if refused && !clean {
		st.RTTOK, st.JitterOK = false, false
		st.MinMs, st.AvgMs, st.MaxMs, st.JitterMs = 0, 0, 0, 0
	}
	if !refused {
		clean = true
	}
	return st, clean, nil
}

func tcpMs(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
