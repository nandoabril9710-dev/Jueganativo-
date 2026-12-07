package tunel

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nandoabril9710-dev/jueganativo/puente/senal"
)

func puertoLibreTCP(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func puertoLibreUDP(t *testing.T) int {
	u, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	return u.LocalAddr().(*net.UDPAddr).Port
}

// Servicios de eco que hacen de "Sunshine"
func ecoTCP(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func ecoUDP(t *testing.T) int {
	u, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { u.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, a, err := u.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = u.WriteToUDP(buf[:n], a)
		}
	}()
	return u.LocalAddr().(*net.UDPAddr).Port
}

func TestPuenteDeExtremoAExtremo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Con JUEGANATIVO_SENAL se prueba contra el punto de encuentro real (Cloudflare)
	urlSenal := os.Getenv("JUEGANATIVO_SENAL")
	var sala string
	if urlSenal == "" {
		srv := httptest.NewServer(senal.NuevoCentro())
		defer srv.Close()
		urlSenal = "ws" + strings.TrimPrefix(srv.URL, "http")
	} else {
		t.Logf("usando el punto de encuentro real: %s", urlSenal)
	}

	pTCP, pUDP := ecoTCP(t), ecoUDP(t)
	lTCP, lUDP := puertoLibreTCP(t), puertoLibreUDP(t)
	puertos := Puertos{TCP: []int{pTCP}, UDP: []int{pUDP}}
	log := func(lado string) func(string) { return func(s string) { t.Logf("[%s] %s", lado, s) } }

	// Vinculación con código de 6 dígitos, como la haría el usuario
	vPC := NuevoVinculo()
	codigo := CodigoVinculacion()
	errV := make(chan error, 1)
	go func() { errV <- VincularPC(ctx, urlSenal, codigo, vPC) }()
	vCel, err := VincularCelular(ctx, urlSenal, codigo)
	if err != nil || vCel != vPC {
		t.Fatalf("vinculación falló: %v", err)
	}
	if err := <-errV; err != nil {
		t.Fatalf("vinculación (PC): %v", err)
	}
	t.Log("vinculación con código correcta")
	clave, _ := vPC.ClaveBytes()
	sala = vPC.Sala

	go func() {
		_ = EjecutarPC(ctx, Opciones{
			URLSenal: urlSenal, Sala: sala, Clave: clave, STUN: []string{}, Puertos: puertos,
			IncluirLoopback: true, Log: log("PC"),
		})
	}()

	// Un intruso con la sala pero sin la clave no debe conectarse
	intruso := IniciarCelular(ctx, Opciones{
		URLSenal: urlSenal, Sala: sala, Clave: aleatorio(32), STUN: []string{}, Puertos: puertos,
		MapaLocal: map[int]int{pTCP: lTCP, pUDP: lUDP}, IncluirLoopback: true,
		TiempoConexion: 4 * time.Second, Log: log("INTRUSO"),
	})
	ctxI, cancelI := context.WithTimeout(ctx, 8*time.Second)
	if err := intruso.Esperar(ctxI); err == nil {
		t.Fatal("un celular sin la clave logró conectarse")
	}
	cancelI()
	intruso.Cerrar()
	t.Log("intruso sin clave rechazado")

	cel := IniciarCelular(ctx, Opciones{
		URLSenal: urlSenal, Sala: sala, Clave: clave, STUN: []string{}, Puertos: puertos,
		MapaLocal: map[int]int{pTCP: lTCP, pUDP: lUDP}, IncluirLoopback: true, Log: log("CEL"),
	})
	defer cel.Cerrar()
	inicio := time.Now()
	if err := cel.Esperar(ctx); err != nil {
		t.Fatalf("el túnel no se abrió: %v", err)
	}
	t.Logf("túnel listo en %v", time.Since(inicio))

	// --- TCP: 1 MB ida y vuelta ---
	c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(lTCP)))
	if err != nil {
		t.Fatal(err)
	}
	datos := make([]byte, 1<<20)
	_, _ = rand.Read(datos)
	go func() { _, _ = c.Write(datos) }()
	recibido := make([]byte, len(datos))
	_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.ReadFull(c, recibido); err != nil {
		t.Fatalf("TCP: %v", err)
	}
	if !bytes.Equal(datos, recibido) {
		t.Fatal("TCP: los datos no coinciden")
	}
	c.Close()
	t.Log("TCP: 1 MB ida y vuelta correcto")

	// --- UDP: 200 paquetes de 1024 bytes, medir latencia añadida ---
	u, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: lUDP})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	var tiempos []time.Duration
	perdidos := 0
	buf := make([]byte, 2048)
	for i := 0; i < 200; i++ {
		p := make([]byte, 1024)
		_, _ = rand.Read(p)
		t0 := time.Now()
		if _, err := u.Write(p); err != nil {
			t.Fatal(err)
		}
		_ = u.SetReadDeadline(time.Now().Add(time.Second))
		n, err := u.Read(buf)
		if err != nil {
			perdidos++
			continue
		}
		if !bytes.Equal(p, buf[:n]) {
			t.Fatal("UDP: los datos no coinciden")
		}
		tiempos = append(tiempos, time.Since(t0))
	}
	if len(tiempos) < 190 {
		t.Fatalf("UDP: se perdieron %d de 200 paquetes", perdidos)
	}
	sort.Slice(tiempos, func(i, j int) bool { return tiempos[i] < tiempos[j] })
	t.Logf("UDP: %d/200 recibidos, ida y vuelta mediana %v, p95 %v",
		len(tiempos), tiempos[len(tiempos)/2], tiempos[len(tiempos)*95/100])
}
