# Spec 009 - Ping sin configuración en los otros equipos

## Objetivo
Que los diagnósticos funcionen contra cualquier equipo sin tocar nada en él (sin admin, sin abrir el firewall). Hoy `probe.Ping` (ICMP con `IcmpSendEcho2`) da 100 % de pérdida contra equipos Windows que bloquean ICMP por defecto, y CLI y GUI lo presentan como fallo aunque el equipo esté presente (caso real: TCP 5300 del par NPerf respondía y el ping no). Si ICMP no responde, NPerf debe demostrar la presencia por otros medios, medir la latencia si se puede y decir claramente qué pasa.

## Alcance
**Incluye**
- **Respaldo del ping**: se activa solo si ICMP termina con 0 respuestas (con alguna respuesta, el resultado ICMP queda como hoy). Se lanzan en paralelo:
  - **ARP** (`SendARP` de iphlpapi, sin admin), solo si el destino está en una subred local en enlace directo (`Route.NextHop` vacío). Fuera de la subred, ARP no aplica. Hasta 3 intentos separados 1 s (móviles dormidos). Una entrada caducada de la caché ARP no cuenta como presencia (el plan decide cómo asegurarlo). La MAC no se guarda ni se muestra.
  - **Ping TCP**: conexión normal (`Dialer`), cerrada al conectar sin enviar datos. Puertos en este orden: 5300 (o el puerto anunciado si el destino es un par NPerf), 445, 135, 139, 80, 443, 22, 3389, 53, 62078. Máx. 4 conexiones a la vez, 1 s de plazo cada una, y se para en el **primer puerto que responda**: aceptación o rechazo (RST). Con ese puerto se miden 5 conexiones seguidas, cada 500 ms, igual que el ping (mín/media/máx, jitter, pérdida = conexiones sin respuesta en el plazo).
  - Tope total del respaldo: 8 s. Cancelable (vuelve en ≤ 1 s, como §19). Nunca se toca un destino distinto del elegido ni rangos de puertos.
- **Latencia del rechazo**: un RST prueba la presencia. Su tiempo vale como latencia solo si la pila de Windows no lo infla con reintentos de SYN. El plan lo comprueba y, si no se puede medir limpio, el resultado es "presente (rechazo TCP), latencia no medible".
- **Mensajes** (CLI y GUI, en español):
  - "No responde al ping (lo bloquea su firewall), pero el equipo está presente: responde por TCP 445, latencia media X ms".
  - "No responde al ping (lo bloquea su firewall), pero el equipo está presente por ARP (latencia no medible)".
  - Sin respuesta a nada, en la subred: "Sin respuesta por ICMP, TCP ni ARP: apagado, dormido (móviles), desconectado o filtrando todo". Fuera de la subred: "Sin respuesta por ICMP ni TCP (ARP solo funciona en la red local)".
- **Veredicto y semáforo**: con TCP se usan las estadísticas TCP con la regla del usuario (sano = pérdida 0 y RTT medio ≤ 20 ms, §19), con la nota "medido por TCP". El diagnóstico combinado (`probe.Diagnose`, tramo 1) recibe esas estadísticas y el método. Con solo ARP: presente sin veredicto de latencia, semáforo ámbar (aviso). Solo es error/rojo si no responde nada.
- **Traceroute y MTU**: si el destino no responde a ICMP, se ejecuta la misma comprobación de presencia. Si está presente, el resultado es "no concluyente: el destino bloquea ICMP" (traceroute con los saltos obtenidos; MTU sin valor). Si no lo está, se queda como hoy ("destino no alcanzado" / "no disponible").
- **JSON (`format_version` 1, solo campos opcionales nuevos)**: ping → `method` (`icmp`|`tcp`|`arp`|`none`), `tcp_port`, `tcp` (las mismas estadísticas que el ping ICMP, o null), `arp` (`present`|`absent`|`not_applicable`), `note`. Trace y MTU → `icmp_blocked` (bool) y `presence` (mismo `method`/`tcp_port`). Los campos actuales (`sent`, `received`, `loss_pct`…, `reached`, `status`) **siguen siendo ICMP** y no cambian de significado. Si el respaldo no se ejecuta (ICMP respondió o `-icmp-only`), los campos nuevos se omiten (ausente = `icmp`), para cumplir el criterio 1.
- **CLI `nperf ping|trace|mtu`**: salida legible con los mensajes de arriba; flag `-icmp-only` (comportamiento actual, sin respaldo).
- **GUI**: panel de diagnósticos (`panel.js`), diagnóstico combinado, historial (`history.js`, resumen de la lista y detalle) y exportación CSV/HTML (`internal/export`) muestran método, puerto y latencia alternativa. "Bloquea ICMP" se muestra como aviso, no como error.
- Tests deterministas con `Env` falso: Echoer sin respuesta, Dialer que acepta/rechaza/agota el plazo por puerto, ARP falso (presente, ausente, intermitente), reloj falso.

**Excluye**
- Barridos de subred o de puertos, y el descubrimiento de equipos desde la tabla ARP (§19: spec posterior).
- Sockets raw, SYN a medias, UDP o NetBIOS/mDNS como sondas.
- IPv6.
- Latencia a internet (`internal/inet`, ya tiene TCP 443) y el juicio de la puerta de enlace de §21: sin cambios.
- Cambios en el puerto `ports` (lista por defecto de §19) y en el protocolo NPerf.

## Criterios de aceptación
1. ICMP con alguna respuesta: resultado, JSON y veredicto idénticos a los actuales (test de regresión con el JSON de hoy).
2. ICMP 0/10 y Dialer que acepta en 445: `method: "tcp"`, `tcp_port: 445`, `tcp` con 5 intentos; mensaje "responde por TCP 445"; sin error.
3. Rechazo (RST) en 445 y nada en 5300: se elige 445 y cuenta como presencia. La latencia solo se informa si se mide limpia (si no, `rtt_status` no disponible y el mensaje lo dice).
4. Nunca hay más de 4 conexiones simultáneas (contador en el Dialer falso). No se prueba ningún puerto tras el primero que responde. Solo se conecta a la IP del destino.
5. Destino en la subred, sin ICMP ni TCP, ARP presente: `method: "arp"` y "latencia no medible". ARP ausente en los 3 intentos: `method: "none"` y el mensaje de "sin respuesta a nada". ARP que responde al 3.er intento: presente.
6. Destino fuera de la subred: no se llama a ARP (`arp: "not_applicable"`) y el mensaje lo explica.
7. Respaldo ≤ 8 s con reloj falso. La cancelación vuelve en ≤ 1 s sin abrir más conexiones.
8. TCP con pérdida 0 y media ≤ 20 ms → combinado "enlace sano … (medido por TCP)" y `healthy: true`. Media > 20 ms o pérdida > 0 → degradado según `Diagnose`.
9. Traceroute/MTU con destino mudo pero presente → `icmp_blocked: true`, texto "no concluyente: el destino bloquea ICMP". Mudo y ausente → resultado actual.
10. CLI: `nperf ping` sale con 0 si hay presencia por ICMP, TCP o ARP y con 1 si no responde nada. `-icmp-only` reproduce la salida y el código actuales byte a byte (test e2e).
11. El JSON nuevo valida con `format_version: 1`, y los lectores actuales de historial y exportación aceptan registros viejos y nuevos.
12. GUI (mock.js con escenarios `icmp-bloqueado-tcp`, `solo-arp`, `inalcanzable`): aviso en el panel, en el combinado y en el historial; ningún dato de red con innerHTML (test existente).
13. Conectar al 5300 sin handshake no ocupa turno ni cola en el servidor NPerf (test con `server` real en loopback).
14. Se ejecuta sin admin en Windows (CI windows-latest: `SendARP` contra la puerta de enlace o loopback devuelve un resultado o un error controlado, nunca un pánico).
15. Validación manual en `docs/validacion-ping-sin-icmp.md`: un Windows con el firewall por defecto, un móvil dormido y una IP inexistente.

## Decisiones (aprobadas por el usuario, docs/decisiones.md §24)
1. `nperf ping`: código 0 si el equipo está presente por ICMP, TCP o ARP; 1 solo si no responde por ningún método.
2. Solo ARP: semáforo ámbar (aviso).
3. Puertos del ping TCP fijos en v1: 5300 (o el anunciado por el par), 445, 135, 139, 80, 443, 22, 3389, 53, 62078; máx. 4 a la vez; parada en el primero que responde.
4. Umbral "sano" con TCP: 20 ms, igual que ICMP, con la nota "medido por TCP".
5. Se mantiene `-icmp-only` en la CLI.
6. CSV: columnas `method` y `tcp_port` al final; `loss_pct` y los RTT son los del método usado (el JSON conserva ICMP y TCP).
