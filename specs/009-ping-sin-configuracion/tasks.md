# Tareas 009 - Ping sin configuración

Olas: las tareas de una ola tocan archivos disjuntos y pueden ir en paralelo; cada ola necesita la anterior. Contrato de tipos en plan.md (Enfoque).

## Ola 1
- [x] T1 Tipos y constantes: `Method`, `ARPState`, `ARPer`, `Presence`, `FallbackResult`, `FallbackPorts(first int) []int`, plazos (8 s, 1 s, 500 ms, 5 medidas, 3 ARP, 450 ms), mensajes de la spec; `Env.ARP`, `Env.CleanRefused` (internal/probe/presence.go, env.go, presence_test.go) — test: orden de puertos con first=5300 y first=5301 sin duplicados; `go vet ./internal/probe`.
- [x] T2 Dialer sin reintentos de SYN: `NewProbeDialer() (Dialer, bool)` con `SIO_TCP_INITIAL_RTO` en `Control`; en otros sistemas `&net.Dialer{}`, false (internal/probe/dialer_windows.go, dialer_other.go, dialer_windows_test.go) — CI windows-latest: puerto cerrado en loopback rechazado en < 200 ms con el ioctl (se registra el tiempo sin él); clean=true.
- [ ] T3 ARP Win32: tipo que cumple `ARPer` con `SendARP` + `GetIpNetEntry2` (Reachable confirmado en el intento; MAC descartada); stub en otros sistemas (internal/probe/arp_windows.go, arp_other.go, arp_windows_test.go) — test de tamaño de `MIB_IPNET_ROW2`; CI windows-latest: contra la puerta de enlace y 127.0.0.1 devuelve resultado o error controlado, sin pánico.
- [ ] T4 Conectar al puerto de medida sin handshake no ocupa turno ni cola (internal/server/bare_connect_test.go) — test con server real en loopback: tras 5 conexiones cerradas al instante, `Status()` sin cola y un cliente mide a continuación; `go test -race ./internal/server`.
- [ ] T5 CSV: `result` lee `method`, `tcp_port`, `tcp`; columnas `method` y `tcp_port` al final de `SummaryHeader`; con `method=tcp`, `loss_pct` y RTT de `tcp` (internal/export/csv.go, csv_test.go) — tests: registro ping viejo (columnas nuevas vacías), ping tcp, ping arp, ping none; ambos formatos.
- [ ] T6 Escenarios `icmp-bloqueado-tcp`, `solo-arp`, `inalcanzable` (estado del panel, combinado con `level` y registros de historial) (internal/ui/web/mock.js) — `tools/uipreview` `/app?escenario=…` carga sin errores en consola.
- [ ] T7 Guía de validación manual: Windows con firewall por defecto (TCP 445/135), móvil dormido (ARP al 1.º/3.er intento), IP inexistente en la subred y fuera de ella, `-icmp-only`, cuenta sin admin (docs/validacion-ping-sin-icmp.md) — revisión: cubre los criterios 2, 3, 5, 6, 14 y 15.

## Ola 2
- [ ] T8 Búsqueda de puerto y medidas TCP: máx. 4 a la vez, parada en el primero que responde, 5 medidas cada 500 ms, RST limpio según `CleanRefused` y < 450 ms (internal/probe/tcpping.go, tcpping_test.go) — tests con Dialer falso y FakeClock: contador de simultáneas ≤ 4, ningún dial tras el primero que responde, solo la IP del destino, RST en 445 + nada en 5300 → 445, RST sin limpiar → sin RTT.
- [ ] T9 Combinado: `CombinedInput.Method`, sufijo " (medido por TCP)", `Combined.Level` (ARP → warn, none → err) (internal/probe/combined.go, combined_test.go) — tests: TCP pérdida 0 y 18 ms → sano y ok; 25 ms o pérdida > 0 → degradado; ICMP sin cambios.
- [ ] T10 Informe de ping: `PingReportJSON`/`PingReportText` con `fb`; `PingJSON`/`PingText` = fb nil (internal/probe/report.go, report_test.go) — test de regresión byte a byte del JSON y texto de hoy; JSON con `method`, `tcp_port`, `tcp`, `arp`, `note` para tcp/arp/none.
- [ ] T11 Cablear `System()`: `NewProbeDialer`, ARP real y `CleanRefused` (internal/probe/env_system.go, env_system_windows_test.go) — CI windows-latest: `System()` con ARP no nil y `CleanRefused` = resultado de T2.
- [ ] T12 Informe HTML: ping con método, puerto y latencia TCP; aviso "bloquea ICMP" (internal/export/html.go, html_test.go) — tests: registro viejo igual que hoy; ping tcp/arp/none con el texto esperado, todo escapado.
- [ ] T13 Panel: método, puerto y tabla TCP; aviso "bloquea ICMP"; color por `combined.level` (sin `level`, el de hoy) (internal/ui/web/panel.js) — `go test ./internal/ui/...` (test sin innerHTML) y los 3 escenarios de T6 en uipreview.
- [ ] T14 Historial: resumen de la lista (TCP/ARP/sin respuesta) y detalle con método y puerto (internal/ui/web/history.js) — `go test ./internal/ui/...` y escenarios de T6 en uipreview.

## Ola 3
- [ ] T15 Orquestación: `Fallback` (ARP solo en enlace directo, en paralelo con TCP, tope 8 s, nota y método) y `CheckPresence` (sin medidas) (internal/probe/fallback.go, fallback_test.go) — tests con Env falso: criterios 2, 3, 5 (presente, ausente, al 3.er intento), 6 (ARP no llamado), 7 (≤ 8 s con FakeClock; cancelación ≤ 1 s sin más diales).
- [ ] T16 Trace y MTU: `TraceResult.Presence`, `MTUResult.Presence`; JSON `icmp_blocked`/`presence` y texto "no concluyente: el destino bloquea ICMP" (internal/probe/trace.go, mtu.go, report.go, report_test.go) — tests: Presence nil = salida de hoy byte a byte; presente → `icmp_blocked: true` y texto.

## Ola 4
- [ ] T17 CLI ping: respaldo con 0 respuestas, `-icmp-only`, código 0 con presencia y 1 sin nada, primer puerto 5300 (cmd/nperf/probe.go, probe_test.go) — tests con `probeSystem` falso: códigos de salida, `-json` con campos nuevos, `-icmp-only` sin respaldo; `-save` guarda el JSON nuevo.
- [ ] T18 App ping: `Fallback` con 0 respuestas, puerto anunciado del par desde `Table`, tramo 1 con `fb.TCP`, `CombinedState.Level` (internal/app/probe.go, probe_test.go) — tests: State con resultado tcp/arp/none, combinado "medido por TCP", par con puerto 5310 probado primero, cancelación con respaldo en curso.

## Ola 5
- [ ] T19 CLI trace/mtu con `CheckPresence` si no hay respuesta del destino; `-icmp-only` también en ambos (cmd/nperf/probe.go, probe_test.go) — tests: destino mudo presente → no concluyente; mudo ausente → salida de hoy.
- [ ] T20 App trace/mtu con `CheckPresence` (internal/app/probe.go, probe_test.go) — tests: `icmp_blocked` en el resultado y combinado warn.
- [ ] T21 e2e: `nperf ping -icmp-only` contra 127.0.0.1 igual byte a byte a la salida de hoy (sin RTT variables: se comparan las líneas fijas y el código) (cmd/nperf/e2e_test.go) — `go test ./cmd/nperf` en CI windows-latest.

## Cierre
- [ ] T22 Comprobar criterios 1-14: `go vet ./...`, `go test ./...`, CI windows-latest y ubuntu `-race` en verde (sin archivos nuevos) — CI verde en `wip/actual`.
