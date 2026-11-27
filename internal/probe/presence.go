package probe

import (
	"context"
	"net/netip"
	"time"
)

// Method indica con qué se comprobó la presencia del destino.
type Method string

const (
	MethodICMP Method = "icmp"
	MethodTCP  Method = "tcp"
	MethodARP  Method = "arp"
	MethodNone Method = "none"
)

// ARPState es el resultado de la comprobación ARP.
type ARPState string

const (
	ARPPresent       ARPState = "present"
	ARPAbsent        ARPState = "absent"
	ARPNotApplicable ARPState = "not_applicable"
)

// ARPer pregunta por ARP si dst está en el enlace directo. true = confirmado
// durante esta llamada. La MAC no sale de la implementación.
type ARPer interface {
	Probe(ctx context.Context, dst netip.Addr, ifIndex uint32) (bool, error)
}

// Presence resume la comprobación de presencia sin ICMP.
type Presence struct {
	Method     Method
	TCPPort    int
	TCPRefused bool
	ARP        ARPState
	RTTClean   bool
}

// FallbackResult es el resultado del respaldo del ping: presencia y medidas TCP.
type FallbackResult struct {
	Presence
	TCP  *Stats
	Note string
}

// Plazos y cantidades del respaldo (decisiones §24).
const (
	FallbackTotalTimeout = 8 * time.Second
	FallbackDialTimeout  = time.Second
	FallbackInterval     = 500 * time.Millisecond
	FallbackSamples      = 5
	FallbackMaxParallel  = 4
	ARPAttempts          = 3
	ARPInterval          = time.Second
	// CleanRefusedMax: un RST más lento no se toma como latencia.
	CleanRefusedMax = 450 * time.Millisecond
)

// defaultFallbackPorts: orden fijo tras el primer puerto.
var defaultFallbackPorts = []int{5300, 445, 135, 139, 80, 443, 22, 3389, 53, 62078}

// FallbackPorts devuelve la lista de puertos con first en cabeza, sin duplicados.
func FallbackPorts(first int) []int {
	out := make([]int, 0, len(defaultFallbackPorts)+1)
	if first > 0 && first < 65536 {
		out = append(out, first)
	}
	for _, p := range defaultFallbackPorts {
		if len(out) > 0 && out[0] == p {
			continue
		}
		out = append(out, p)
	}
	return out
}

// Mensajes en español (texto de la spec 009).
const (
	MsgTCPPresent     = "No responde al ping (lo bloquea su firewall), pero el equipo está presente: responde por TCP %d, latencia media %s"
	MsgTCPRefused     = "No responde al ping (lo bloquea su firewall), pero el equipo está presente: rechaza la conexión TCP %d (latencia no medible)"
	MsgARPPresent     = "No responde al ping (lo bloquea su firewall), pero el equipo está presente por ARP (latencia no medible)"
	MsgNoneLocal      = "Sin respuesta por ICMP, TCP ni ARP: apagado, dormido (móviles), desconectado o filtrando todo"
	MsgNoneRemote     = "Sin respuesta por ICMP ni TCP (ARP solo funciona en la red local)"
	MsgInconclusive   = "no concluyente: el destino bloquea ICMP"
	MsgMeasuredByTCP  = " (medido por TCP)"
	MsgTCPLatencyNote = "medido por TCP"
)
