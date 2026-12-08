package tunel

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

const (
	dirPC  byte = 'P'
	dirCel byte = 'C'
)

func configQUIC() *quic.Config {
	return &quic.Config{
		KeepAlivePeriod:       4 * time.Second,
		MaxIdleTimeout:        30 * time.Second,
		HandshakeIdleTimeout:  15 * time.Second,
		MaxIncomingStreams:    256,
		MaxIncomingUniStreams: -1,
	}
}

func claveUDP(cs quic.ConnectionState, vinculo []byte) ([]byte, error) {
	sec, err := cs.TLS.ExportKeyingMaterial("EXPORTER-jueganativo-udp", nil, 32)
	if err != nil {
		return nil, err
	}
	return mezclarClave(sec, vinculo), nil
}

// unir copia en ambos sentidos y devuelve cuántos bytes pasó en cada uno.
func unir(a, b io.ReadWriteCloser) (aHaciaB, bHaciaA int64) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); bHaciaA, _ = io.Copy(a, b); _ = a.Close() }()
	go func() { defer wg.Done(); aHaciaB, _ = io.Copy(b, a); _ = b.Close() }()
	wg.Wait()
	return
}

// ===================================== PC =====================================

// EjecutarPC espera celulares en la sala y reenvía su tráfico a Sunshine.
// Atiende un celular a la vez y vuelve a esperar cuando se desconecta.
func EjecutarPC(ctx context.Context, o Opciones) error {
	o.completar()
	if len(o.Clave) < 16 {
		return errors.New("falta la clave de vinculación")
	}
	for ctx.Err() == nil {
		if err := sesionPCProtegida(ctx, &o); err != nil {
			o.Log("sesión terminada: " + err.Error())
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return ctx.Err()
}

// sesionPCProtegida convierte un fallo interno de la sesión en un error normal (y lo registra
// con su detalle), para que el servicio siga esperando al celular en vez de cerrarse.
func sesionPCProtegida(ctx context.Context, o *Opciones) (err error) {
	defer func() {
		if r := recover(); r != nil {
			o.Log(fmt.Sprintf("fallo interno en la sesión: %v\n%s", r, debug.Stack()))
			err = fmt.Errorf("fallo interno: %v", r)
		}
	}()
	return sesionPC(ctx, o)
}

func sesionPC(ctx context.Context, o *Opciones) error {
	s, err := conectarSenal(ctx, o.URLSenal, o.Sala, "pc")
	if err != nil {
		return err
	}
	defer s.cerrar()
	o.Log("esperando al celular…")

	cert, huella, err := certificadoTemporal()
	if err != nil {
		return err
	}
	// La PC espera sin límite a que aparezca un celular
	conn, agente, _, err := establecerICE(ctx, o, s, false, huella)
	if err != nil {
		return err
	}
	defer agente.Close()
	c := nuevoCanal(conn)
	defer c.Close()

	tr := &quic.Transport{Conn: c}
	defer tr.Close()
	ln, err := tr.Listen(tlsServidor(cert), configQUIC())
	if err != nil {
		return err
	}
	defer ln.Close()

	ctxH, cancel := context.WithTimeout(ctx, o.TiempoConexion)
	qc, err := ln.Accept(ctxH)
	cancel()
	if err != nil {
		return fmt.Errorf("el celular no completó el cifrado: %w", err)
	}
	clave, err := claveUDP(qc.ConnectionState(), o.Clave)
	if err != nil {
		return err
	}
	sel, err := nuevoSellador(clave, dirPC)
	if err != nil {
		return err
	}
	o.Log("celular conectado")

	// UDP: un socket por puerto hacia Sunshine
	var mu sync.Mutex
	sockets := map[uint16]*net.UDPConn{}
	defer func() {
		mu.Lock()
		for _, u := range sockets {
			_ = u.Close()
		}
		mu.Unlock()
	}()
	c.alUDP = func(t []byte) {
		puerto, datos, err := sel.abrir(t)
		if err != nil {
			return
		}
		mu.Lock()
		u := sockets[puerto]
		if u == nil {
			destino, err := net.ResolveUDPAddr("udp", net.JoinHostPort(o.DestinoHost, strconv.Itoa(int(puerto))))
			if err == nil {
				u, err = net.DialUDP("udp", nil, destino)
			}
			if err != nil {
				mu.Unlock()
				return
			}
			sockets[puerto] = u
			go func(p uint16, u *net.UDPConn) {
				buf := make([]byte, 2048)
				for {
					n, err := u.Read(buf)
					if err != nil {
						return
					}
					_ = c.escribir(sel.sellar(p, buf[:n]))
				}
			}(puerto, u)
		}
		mu.Unlock()
		_, _ = u.Write(datos)
	}

	// TCP: cada flujo QUIC empieza con el número de puerto
	for {
		st, err := qc.AcceptStream(ctx)
		if err != nil {
			return err
		}
		go func(st quic.Stream) {
			var cab [2]byte
			if _, err := io.ReadFull(st, cab[:]); err != nil {
				st.CancelRead(1)
				_ = st.Close()
				return
			}
			puerto := int(binary.BigEndian.Uint16(cab[:]))
			inicio := time.Now()
			tcp, err := net.DialTimeout("tcp", net.JoinHostPort(o.DestinoHost, strconv.Itoa(puerto)), 5*time.Second)
			if err != nil {
				o.Log(fmt.Sprintf("TCP %d: Sunshine no aceptó la conexión: %v", puerto, err))
				st.CancelRead(2)
				_ = st.Close()
				return
			}
			alCel, alPC := unir(tcp, st)
			o.Log(fmt.Sprintf("TCP %d: cerrada tras %v (celular→PC %d bytes, PC→celular %d bytes)",
				puerto, time.Since(inicio).Round(time.Millisecond), alPC, alCel))
		}(st)
	}
}

// ================================== Celular ==================================

// Celular es un túnel activo: Moonlight se conecta a 127.0.0.1 y el tráfico viaja directo a la PC.
type Celular struct {
	cancelar context.CancelFunc
	listo    chan struct{}
	errFinal error
	fin      chan struct{}
}

// Esperar bloquea hasta que el túnel está listo o falla.
func (c *Celular) Esperar(ctx context.Context) error {
	select {
	case <-c.listo:
		return nil
	case <-c.fin:
		return c.errFinal
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Activo dice si el túnel sigue en pie.
func (c *Celular) Activo() bool {
	select {
	case <-c.fin:
		return false
	default:
		return true
	}
}

func (c *Celular) Cerrar() {
	c.cancelar()
	<-c.fin
}

// IniciarCelular abre el túnel en segundo plano.
func IniciarCelular(ctx context.Context, o Opciones) *Celular {
	o.completar()
	ctx, cancel := context.WithCancel(ctx)
	c := &Celular{cancelar: cancel, listo: make(chan struct{}), fin: make(chan struct{})}
	go func() {
		c.errFinal = sesionCelular(ctx, &o, c.listo)
		if c.errFinal != nil {
			o.Log("túnel cerrado: " + c.errFinal.Error())
		}
		close(c.fin)
	}()
	return c
}

func sesionCelular(ctx context.Context, o *Opciones, listo chan struct{}) error {
	if len(o.Clave) < 16 {
		return errors.New("falta la clave de vinculación")
	}
	ctxC, cancelC := context.WithTimeout(ctx, o.TiempoConexion)
	defer cancelC()

	s, err := conectarSenal(ctxC, o.URLSenal, o.Sala, "cel")
	if err != nil {
		return err
	}
	conn, agente, huellaPC, err := establecerICE(ctxC, o, s, true, "")
	s.cerrar() // ya no hace falta el punto de encuentro
	if err != nil {
		return err
	}
	defer agente.Close()
	if huellaPC == "" {
		return errors.New("la PC no envió su huella")
	}
	c := nuevoCanal(conn)
	defer c.Close()

	tr := &quic.Transport{Conn: c}
	defer tr.Close()
	qc, err := tr.Dial(ctxC, conn.RemoteAddr(), tlsCliente(huellaPC), configQUIC())
	if err != nil {
		return fmt.Errorf("no se pudo cifrar la conexión: %w", err)
	}
	defer qc.CloseWithError(0, "fin")
	clave, err := claveUDP(qc.ConnectionState(), o.Clave)
	if err != nil {
		return err
	}
	sel, err := nuevoSellador(clave, dirCel)
	if err != nil {
		return err
	}

	// Puertos locales para Moonlight
	var cerrar []io.Closer
	defer func() {
		for _, x := range cerrar {
			_ = x.Close()
		}
	}()

	for _, remoto := range o.Puertos.TCP {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(o.puertoLocal(remoto))))
		if err != nil {
			return fmt.Errorf("puerto TCP %d ocupado: %w", remoto, err)
		}
		cerrar = append(cerrar, ln)
		go func(remoto int, ln net.Listener) {
			for {
				local, err := ln.Accept()
				if err != nil {
					return
				}
				go func() {
					st, err := qc.OpenStreamSync(ctx)
					if err != nil {
						o.Log(fmt.Sprintf("TCP %d: no se pudo abrir el flujo: %v", remoto, err))
						_ = local.Close()
						return
					}
					var cab [2]byte
					binary.BigEndian.PutUint16(cab[:], uint16(remoto))
					if _, err := st.Write(cab[:]); err != nil {
						_ = local.Close()
						_ = st.Close()
						return
					}
					inicio := time.Now()
					alPC, alCel := unir(local, st)
					o.Log(fmt.Sprintf("TCP %d: cerrada tras %v (celular→PC %d bytes, PC→celular %d bytes)",
						remoto, time.Since(inicio).Round(time.Millisecond), alPC, alCel))
				}()
			}
		}(remoto, ln)
	}

	type destinoUDP struct {
		sock *net.UDPConn
		mu   sync.Mutex
		app  *net.UDPAddr
	}
	udps := map[uint16]*destinoUDP{}
	for _, remoto := range o.Puertos.UDP {
		sock, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: o.puertoLocal(remoto)})
		if err != nil {
			return fmt.Errorf("puerto UDP %d ocupado: %w", remoto, err)
		}
		cerrar = append(cerrar, sock)
		d := &destinoUDP{sock: sock}
		udps[uint16(remoto)] = d
		go func(p uint16, d *destinoUDP) {
			buf := make([]byte, 2048)
			for {
				n, origen, err := d.sock.ReadFromUDP(buf)
				if err != nil {
					return
				}
				d.mu.Lock()
				d.app = origen
				d.mu.Unlock()
				_ = c.escribir(sel.sellar(p, buf[:n]))
			}
		}(uint16(remoto), d)
	}
	c.alUDP = func(t []byte) {
		puerto, datos, err := sel.abrir(t)
		if err != nil {
			return
		}
		d := udps[puerto]
		if d == nil {
			return
		}
		d.mu.Lock()
		app := d.app
		d.mu.Unlock()
		if app != nil {
			_, _ = d.sock.WriteToUDP(datos, app)
		}
	}

	o.Log("túnel listo")
	close(listo)

	select {
	case <-ctx.Done():
		return nil
	case <-qc.Context().Done():
		return errors.New("se perdió la conexión con la PC")
	}
}
