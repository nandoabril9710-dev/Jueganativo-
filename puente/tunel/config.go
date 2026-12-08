// Package tunel crea una conexión directa (ICE, como WebRTC) entre la PC y el celular
// y lleva por ella los puertos de Sunshine/Moonlight:
//   - TCP (pareo, RTSP) dentro de QUIC, confiable y cifrado.
//   - UDP (video, audio, control) en tramas propias cifradas con AES-GCM, sin control de
//     congestión extra, para no añadir latencia (Moonlight ya regula su propio envío).
package tunel

import "time"

// Puertos que usa Sunshine.
type Puertos struct {
	TCP []int
	UDP []int
}

// PuertosMoonlight son los puertos estándar de Sunshine/Moonlight.
var PuertosMoonlight = Puertos{
	TCP: []int{47984, 47989, 48010, 47912}, // 47912: estado de Jueganativo (pantalla de carga)
	UDP: []int{47998, 47999, 48000, 48002, 48010},
}

// STUNPublicos son servidores gratuitos que le dicen a cada equipo su dirección pública.
var STUNPublicos = []string{
	"stun:stun.cloudflare.com:3478",
	"stun:stun.l.google.com:19302",
}

type Opciones struct {
	URLSenal string // p. ej. wss://jueganativo-senal.<cuenta>.workers.dev
	Sala     string // identificador secreto compartido por la PC y el celular
	Clave    []byte // clave secreta de vinculación (32 bytes); autentica a ambos lados
	STUN     []string
	Puertos  Puertos

	// Solo PC: a dónde reenviar (Sunshine en la misma PC).
	DestinoHost string

	// Solo celular: puerto remoto -> puerto local (por defecto, el mismo número).
	MapaLocal map[int]int

	// Para pruebas en una sola máquina.
	IncluirLoopback bool

	TiempoConexion time.Duration
	Log            func(string)
}

func (o *Opciones) completar() {
	if o.STUN == nil {
		o.STUN = STUNPublicos
	}
	if o.Puertos.TCP == nil && o.Puertos.UDP == nil {
		o.Puertos = PuertosMoonlight
	}
	if o.DestinoHost == "" {
		o.DestinoHost = "127.0.0.1"
	}
	if o.TiempoConexion == 0 {
		o.TiempoConexion = 25 * time.Second
	}
	if o.Log == nil {
		o.Log = func(string) {}
	}
}

func (o *Opciones) puertoLocal(remoto int) int {
	if p, ok := o.MapaLocal[remoto]; ok {
		return p
	}
	return remoto
}
