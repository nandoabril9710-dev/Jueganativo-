package tunel

import (
	"errors"
	"net"
	"sync"
	"time"

	"github.com/pion/ice/v4"
)

// canal reparte los paquetes que llegan por la conexión directa:
//   - primer byte >= 0x40: paquete QUIC (TCP tunelizado)
//   - primer byte == tipoUDP: trama UDP cifrada
//
// y se presenta ante QUIC como un net.PacketConn.
const tipoUDP = 0x01

type canal struct {
	conn      *ice.Conn
	escritura sync.Mutex
	quicIn    chan []byte
	alUDP     func([]byte)
	cerrado   chan struct{}
	unaVez    sync.Once

	mu       sync.Mutex
	limite   time.Time
	cambioLi chan struct{}

	// Direcciones guardadas al crear el canal: cuando la conexión ICE falla, conn.LocalAddr()
	// devuelve nil y quic-go (multiplexer.RemoveConn) se cae al pedirla.
	local, remota net.Addr
}

// dirFija reemplaza una dirección ausente por una válida para que nadie reciba nil.
func dirFija(a net.Addr) net.Addr {
	if a == nil {
		return &net.UDPAddr{IP: net.IPv4zero}
	}
	return a
}

func nuevoCanal(conn *ice.Conn) *canal {
	c := &canal{
		local:    dirFija(conn.LocalAddr()),
		remota:   dirFija(conn.RemoteAddr()),
		conn:     conn,
		quicIn:   make(chan []byte, 1024),
		cerrado:  make(chan struct{}),
		cambioLi: make(chan struct{}, 1),
	}
	go c.leer()
	return c
}

func (c *canal) leer() {
	buf := make([]byte, 2048)
	for {
		n, err := c.conn.Read(buf)
		if err != nil {
			_ = c.Close()
			return
		}
		if n == 0 {
			continue
		}
		p := make([]byte, n)
		copy(p, buf[:n])
		switch {
		case p[0] >= 0x40:
			select {
			case c.quicIn <- p:
			default: // QUIC retransmite si se pierde
			}
		case p[0] == tipoUDP:
			if f := c.alUDP; f != nil {
				f(p)
			}
		}
	}
}

func (c *canal) escribir(p []byte) error {
	c.escritura.Lock()
	defer c.escritura.Unlock()
	_, err := c.conn.Write(p)
	return err
}

// --- net.PacketConn para QUIC ---

func (c *canal) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		c.mu.Lock()
		limite := c.limite
		c.mu.Unlock()
		var temporizador <-chan time.Time
		if !limite.IsZero() {
			d := time.Until(limite)
			if d <= 0 {
				return 0, nil, errTiempo{}
			}
			t := time.NewTimer(d)
			temporizador = t.C
			defer t.Stop()
		}
		select {
		case b := <-c.quicIn:
			return copy(p, b), c.remota, nil
		case <-c.cerrado:
			return 0, nil, net.ErrClosed
		case <-temporizador:
			return 0, nil, errTiempo{}
		case <-c.cambioLi:
			// se cambió el límite: volver a calcular (raro; el temporizador se libera al salir)
		}
	}
}

func (c *canal) WriteTo(p []byte, _ net.Addr) (int, error) {
	if err := c.escribir(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *canal) Close() error {
	c.unaVez.Do(func() {
		close(c.cerrado)
		_ = c.conn.Close()
	})
	return nil
}

func (c *canal) LocalAddr() net.Addr { return c.local }

func (c *canal) SetDeadline(t time.Time) error { return c.SetReadDeadline(t) }

func (c *canal) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.limite = t
	c.mu.Unlock()
	select {
	case c.cambioLi <- struct{}{}:
	default:
	}
	return nil
}

func (c *canal) SetWriteDeadline(time.Time) error { return nil }

type errTiempo struct{}

func (errTiempo) Error() string   { return "tiempo agotado" }
func (errTiempo) Timeout() bool   { return true }
func (errTiempo) Temporary() bool { return true }

var _ net.Error = errTiempo{}
var errTrama = errors.New("trama UDP inválida")
