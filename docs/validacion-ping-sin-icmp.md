# Validación manual del ping sin ICMP (spec 009, criterios 2, 3, 5, 6, 14 y 15)

Objetivo: comprobar a mano que, cuando un equipo no contesta al ping, NPerf demuestra si está presente (por TCP o ARP), lo explica en claro y no necesita administrador ni cambios en el otro equipo.

## 1. Requisitos
- Equipo **A** con Windows y `nperf.exe` / `nperf-gui.exe` (`.\scripts\build-windows.ps1` o el artefacto del CI). Usa una cuenta normal, sin "Ejecutar como administrador".
- Equipo **B**: otro Windows en la misma red con el firewall por defecto (sin reglas añadidas, sin NPerf abierto). IP de B: ______
- Un **móvil** conectado al mismo WiFi, que se pueda dejar con la pantalla apagada. IP del móvil: ______
- Una IP de tu subred que nadie use (por ejemplo, la última libre del rango): ______ y una IP de fuera de tu subred sin equipo (por ejemplo `203.0.113.9`).
- Para cada prueba marca el Windows en el que la hiciste. Equipo A: ______

Antes de empezar, en A comprueba que `ping <IP de B>` falla ("Tiempo de espera agotado") pero B está encendido. Si responde, el firewall de B no es el de fábrica: restáuralo.

## 2. Pruebas

### 1. Windows con el firewall por defecto (puertos 445 y 135)
1. En A ejecuta `.\nperf.exe ping <IP de B>` y mira `echo %ERRORLEVEL%`.
2. Repite con `-json`.
3. Abre `nperf-gui.exe`, elige B en "Sin NPerf" (o añádelo a mano), pulsa Ping.

Esperado: texto "No responde al ping (lo bloquea su firewall), pero el equipo está presente: responde por TCP 445, latencia media X ms" (o 135 si 445 está cerrado); código 0. El JSON trae `"method": "tcp"`, `"tcp_port"` y `tcp` con 5 intentos. En la ventana aparece un aviso (no un error) de que bloquea ICMP, el semáforo es verde si la media es ≤ 20 ms y sin pérdida (con la nota "medido por TCP"), y el registro del historial muestra el método y el puerto.
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 2. Móvil dormido (ARP al 1.er o 3.er intento)
1. Apaga la pantalla del móvil y espera 2 minutos.
2. En A ejecuta `.\nperf.exe ping <IP del móvil>` dos veces seguidas. Después con la pantalla encendida.

Esperado: "No responde al ping (lo bloquea su firewall), pero el equipo está presente por ARP (latencia no medible)"; código 0. Puede tardar hasta unos 3 s, porque el móvil a veces solo contesta al segundo o tercer intento. En la ventana el semáforo es ámbar (aviso), no rojo. Si el móvil responde a TCP verás el resultado por TCP en vez de ARP: también es válido. El JSON trae `"method": "arp"` y `"arp": "present"`, sin direcciones MAC en ninguna parte.
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 3. IP inexistente en la misma subred
1. Ejecuta `.\nperf.exe ping <IP libre de tu subred>` y mira `echo %ERRORLEVEL%`.

Esperado: "Sin respuesta por ICMP, TCP ni ARP: apagado, dormido (móviles), desconectado o filtrando todo"; código 1; tarda 8 s como máximo. En la ventana el semáforo es rojo.
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 4. IP inexistente fuera de la subred
1. Ejecuta `.\nperf.exe ping 203.0.113.9` y mira `echo %ERRORLEVEL%`.
2. Con `-json`, mira el campo `arp`.

Esperado: "Sin respuesta por ICMP ni TCP (ARP solo funciona en la red local)"; código 1; `"arp": "not_applicable"`. No se usa ARP porque el destino no está en tu red local.
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 5. Traceroute y MTU hacia un equipo que bloquea ICMP
1. Ejecuta `.\nperf.exe trace <IP de B>` y `.\nperf.exe mtu <IP de B>`.

Esperado: "no concluyente: el destino bloquea ICMP" en ambos, con los saltos obtenidos en trace y sin valor de MTU. Con la IP inexistente de la prueba 3, el resultado es el de siempre ("Destino no alcanzado").
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 6. Opción `-icmp-only`
1. Ejecuta `.\nperf.exe ping <IP de B> -icmp-only` y `echo %ERRORLEVEL%`.
2. Ejecuta `.\nperf.exe ping <IP de B>` con ping que sí responde (un equipo con ICMP abierto, p. ej. el router) con y sin `-icmp-only`.

Esperado: con `-icmp-only` a B, 100 % de pérdida, sin mensaje de presencia y código 1, igual que antes. Contra un equipo que responde al ping, la salida es idéntica con y sin la opción.
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 7. Cuenta sin administrador
1. Entra con una cuenta de usuario estándar (no administradora) o abre la consola sin elevar y confirma con `net session` que dice "Acceso denegado".
2. Repite las pruebas 1, 2 y 3 desde esa cuenta, tanto con `nperf.exe` como con la ventana.

Esperado: los mismos resultados, sin ventanas de permisos (UAC) ni errores de "acceso denegado"; ARP responde igual (presente en la prueba 2). Si ARP falla solo sin admin, anótalo: es un fallo.
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

### 8. Cancelar a mitad
1. En la ventana lanza un ping a la IP libre de la prueba 3 y pulsa Cancelar enseguida.

Esperado: vuelve en 1 s aproximadamente, sin quedarse "Cancelando…".
- [ ] Windows 10: OK / Fallo: ______
- [ ] Windows 11: OK / Fallo: ______

## 3. Resultado
Fecha: ______  Probado por: ______  Observaciones: ______
