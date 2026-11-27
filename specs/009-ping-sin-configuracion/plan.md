# Plan 009 - Ping sin configuración

## Enfoque
- **Portable en `internal/probe`**, Win32 solo en `arp_windows.go` y `dialer_windows.go` (LazyDLL de iphlpapi/ws2_32, structs a mano con test de tamaño), como §19.
- **Contrato fijo** (lo usan tareas paralelas):
  ```go
  type Method string  // "icmp" | "tcp" | "arp" | "none"
  type ARPState string // "present" | "absent" | "not_applicable"
  type ARPer interface { Probe(ctx context.Context, dst netip.Addr, ifIndex uint32) (bool, error) } // true = confirmado ahora
  // Env: + ARP ARPer; + CleanRefused bool (el Dialer da tiempos de RST limpios)
  type Presence struct { Method Method; TCPPort int; TCPRefused bool; ARP ARPState; RTTClean bool }
  type FallbackResult struct { Presence; TCP *Stats; Note string }
  func Fallback(ctx, env Env, dst netip.Addr, rte Route, firstPort int) FallbackResult        // ping: presencia + 5 medidas
  func CheckPresence(ctx, env Env, dst netip.Addr, rte Route, firstPort int) Presence         // trace/mtu: sin medidas
  ```
- **Búsqueda de puerto** (`tcpping.go`): lista `FallbackPorts` con `firstPort` en cabeza sin duplicados; semáforo de 4; cada intento 1 s; el primero en responder (aceptación o `isRefused`) cancela el resto y no se lanzan más. Medidas: 5 `DialContext` al puerto elegido cada 500 ms (`env.Clock`), RTT = tiempo hasta conectar o RST; timeout = pérdida. Con RST y `!env.CleanRefused` o RST ≥ 450 ms → `RTTClean=false`, stats sin RTT (`rtt_status` no disponible).
- **Orquestación** (`fallback.go`): ARP y TCP en paralelo; ARP solo si `!rte.NextHop.IsValid()` (3 intentos, 1 s entre ellos); tope 8 s medido con `env.Clock`; ctx cancelado → vuelve ≤ 1 s. Prioridad del método: tcp > arp > none. Mensajes en constantes (texto exacto de la spec).
- **ARP real**: `SendARP` y luego `GetIpNetEntry2`; presente solo si `State == NlnsReachable` y la confirmación es posterior al inicio del intento (`ReachabilityTime`). La MAC no sale de la función.
- **Dialer real**: `NewProbeDialer() (Dialer, clean bool)`: `net.Dialer.Control` aplica `WSAIoctl(SIO_TCP_INITIAL_RTO, {Rtt: 0 (por defecto), MaxSynRetransmissions: 0xFFFE})`; si falla, `clean=false`. `System()` lo usa también en `ports` (sin efecto práctico con plazo 1 s).
- **Diagnóstico combinado**: `CombinedInput.Method`; con `tcp` añade " (medido por TCP)" a los mensajes de tramo 1. `Combined.Level` (`ok|warn|err`): ARP → warn "presente por ARP, latencia no medible"; none → err. `app.CombinedState.Level` (omitempty).
- **JSON**: `PingJSON` queda como envoltorio de `PingReportJSON(w, t, s, replies, fb *FallbackResult)` (fb nil = salida de hoy). `TraceResult.Presence` y `MTUResult.Presence` (`*Presence`, nil = hoy) → `icmp_blocked`, `presence{method,tcp_port}`. Campos `tcp` con `statsJSON`. Texto: líneas actuales + bloque de respaldo.
- **App**: ping con 0 respuestas y `env.Dialer` presente → `Fallback`; primer puerto = `Announce.Port` si el id está en `Table`, si no 5300. El tramo 1 usa `fb.TCP` si `method=tcp`.
- **Export/historial**: `result` de `csv.go` lee `method`, `tcp_port`, `tcp`; CSV usa TCP si `method=tcp`. HTML y `history.js` muestran método y puerto. Registros viejos: campos ausentes = ICMP.

## Archivos / paquetes
- `internal/probe`: `env.go`, `presence.go` (nuevo, tipos y constantes), `tcpping.go`, `fallback.go`, `arp_windows.go`/`arp_other.go`, `dialer_windows.go`/`dialer_other.go`, `env_system.go`, `combined.go`, `report.go`, `trace.go`, `mtu.go` (+ tests).
- `cmd/nperf/probe.go` (+ `probe_test.go`, `e2e_test.go`); `internal/app/probe.go` (+ `probe_test.go`).
- `internal/export/csv.go`, `html.go` (+ tests); `internal/server` (test nuevo).
- `internal/ui/web/panel.js`, `history.js`, `mock.js`.
- `docs/validacion-ping-sin-icmp.md`.

## Riesgos
- **RST inflado en Windows**: ante un RST la pila reintenta el SYN (≈ 0,5 s + 1 s), así que el tiempo hasta el rechazo no es latencia. Mitigación: ioctl sin reintentos de SYN, comprobado en CI (puerto cerrado en loopback: < 200 ms con el ioctl). Si no se aplica o el rechazo tarda ≥ 450 ms, el RST prueba presencia sin latencia. Efecto aceptado: con el ioctl, un SYN perdido cuenta como pérdida (igual que un eco ICMP).
- **Caché ARP caducada**: `SendARP` puede devolver una entrada vieja sin preguntar a la red. Mitigación: solo cuenta `Reachable` confirmado durante el intento; Stale/Probe/Delay/Unreachable = ausente. El runner de CI es administrador: la falta de admin se valida a mano.
- Antivirus/IDS ajenos pueden ver la búsqueda de 10 puertos como un escaneo: lista corta, un solo destino, parada en el primero.
- Conectar al 5300 sin handshake: el servidor ya lo cierra sin turno (test con `server` real).
