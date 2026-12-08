// jueganativo-pc: el programa de la PC.
//
//	Doble clic        → se instala, queda arrancando con Windows y muestra un código
//	                     de 6 dígitos para vincular el celular.
//	-servicio          → modo en segundo plano: espera al celular y lo conecta con Sunshine.
//	-desinstalar       → quita el arranque automático.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/nandoabril9710-dev/jueganativo/puente/tunel"
)

const (
	urlSenal       = "wss://jueganativo-senal.jueganativo.workers.dev"
	puertoBloqueo  = "127.0.0.1:47911" // evita dos copias del servicio a la vez
	minutosCodigo  = 5
	nombreArchivo  = "jueganativo-pc.exe"
	tituloVentanas = "Jueganativo"
)

type configuracion struct {
	Vinculo tunel.Vinculo `json:"vinculo"`
}

func carpeta() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	d := filepath.Join(base, "Jueganativo")
	_ = os.MkdirAll(d, 0o700)
	return d
}

func cargarConfig() (configuracion, error) {
	var c configuracion
	datos, err := os.ReadFile(filepath.Join(carpeta(), "config.json"))
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(datos, &c)
	if err == nil && (c.Vinculo.Sala == "" || c.Vinculo.Clave == "") {
		err = errors.New("configuración incompleta")
	}
	return c, err
}

func guardarConfig(c configuracion) error {
	datos, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(filepath.Join(carpeta(), "config.json"), datos, 0o600)
}

func configuracionOCrear() configuracion {
	c, err := cargarConfig()
	if err != nil {
		c = configuracion{Vinculo: tunel.NuevoVinculo()}
		if err := guardarConfig(c); err != nil {
			avisar("No se pudo guardar la configuración: "+err.Error(), true)
			os.Exit(1)
		}
	}
	return c
}

func abrirRegistro() *os.File {
	f, err := os.OpenFile(filepath.Join(carpeta(), "puente.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil
	}
	if os.Getenv(varHijo) != "" {
		log.SetOutput(f) // la salida de errores del hijo ya la guarda el vigilante en este archivo
	} else {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	return f
}

// ---------------------------------------------------------------------------

const varHijo = "JUEGANATIVO_SERVICIO_HIJO"

// servicioVigilado es lo que corre con -servicio: ejecuta el servicio real en un proceso hijo
// y lo vuelve a abrir si se cae (por ejemplo, un fallo interno cuando se corta la conexión
// directa). Lo que el hijo escriba al caerse (el detalle del fallo) queda en puente.log.
func servicioVigilado() {
	bloqueo, err := net.Listen("tcp", puertoBloqueo)
	if err != nil {
		return // ya hay un servicio corriendo
	}
	defer bloqueo.Close()
	exe, err := os.Executable()
	if err != nil {
		servicio()
		return
	}
	for {
		f, _ := os.OpenFile(filepath.Join(carpeta(), "puente.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		cmd := exec.Command(exe, "-servicio-hijo")
		cmd.Env = append(os.Environ(), varHijo+"=1")
		ocultarVentana(cmd)
		if f != nil {
			cmd.Stdout, cmd.Stderr = f, f
		}
		inicio := time.Now()
		err := cmd.Run()
		if f != nil {
			fmt.Fprintf(f, "%s el servicio se detuvo (%v); se vuelve a abrir\n", time.Now().Format("2006/01/02 15:04:05"), err)
			_ = f.Close()
		}
		if time.Since(inicio) < 15*time.Second {
			time.Sleep(10 * time.Second) // si se cae enseguida, no insistir tan rápido
		} else {
			time.Sleep(2 * time.Second)
		}
	}
}

func servicio() {
	if f := abrirRegistro(); f != nil {
		defer f.Close()
	}
	c := configuracionOCrear()
	clave, err := c.Vinculo.ClaveBytes()
	if err != nil {
		log.Fatal("clave inválida: ", err)
	}
	destino := ipDeRedLocal()
	go servirEstado(clave)
	log.Printf("servicio iniciado; esperando al celular (Sunshine en %s)", destino)
	_ = tunel.EjecutarPC(context.Background(), tunel.Opciones{
		URLSenal:    urlSenal,
		Sala:        c.Vinculo.Sala,
		Clave:       clave,
		DestinoHost: destino,
		Log:         func(s string) { log.Println(s) },
	})
}

// ipDeRedLocal devuelve la IP de la PC en su red (la misma que usaba Tailscale o el Wi‑Fi).
// Entregar el tráfico a Sunshine por esa IP, y no por 127.0.0.1, evita choques con otros
// programas o copias de Sunshine escuchando solo en la dirección interna.
func ipDeRedLocal() string {
	c, err := net.Dial("udp", "1.1.1.1:80") // no envía nada: solo elige la interfaz de salida
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok && a.IP.To4() != nil && !a.IP.IsLoopback() {
		return a.IP.String()
	}
	return "127.0.0.1"
}

func servicioCorriendo() bool {
	c, err := net.DialTimeout("tcp", puertoBloqueo, 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// instalar copia el programa a su carpeta y lo deja arrancando con Windows.
func instalar() (string, error) {
	origen, err := os.Executable()
	if err != nil {
		return "", err
	}
	destino := filepath.Join(carpeta(), nombreArchivo)
	if !mismoArchivo(origen, destino) && mismoContenido(origen, destino) {
		// Es la misma versión (p. ej. abierta otra vez desde Descargas): no hay nada que copiar
		return destino, arranqueAutomatico(destino, true)
	}
	if !mismoArchivo(origen, destino) && servicioCorriendo() {
		// Actualización: cerrar la versión anterior para poder reemplazarla
		detenerOtrasCopias()
		for i := 0; i < 20 && servicioCorriendo(); i++ {
			time.Sleep(250 * time.Millisecond)
		}
	}
	if !mismoArchivo(origen, destino) && !servicioCorriendo() {
		if err := copiar(origen, destino); err != nil {
			_ = os.Remove(destino + ".nuevo")
			return "", fmt.Errorf("la versión instalada está en uso (¿un juego o el menú de perfiles abierto "+
				"desde el celular?). Ciérralo y vuelve a abrir Jueganativo.\n\nDetalle: %w", err)
		}
	} else if !mismoArchivo(origen, destino) {
		if _, err := os.Stat(destino); err != nil {
			destino = origen // no se pudo copiar mientras corre; usar el actual
		}
	}
	if err := arranqueAutomatico(destino, true); err != nil {
		return destino, err
	}
	return destino, nil
}

func mismoArchivo(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

// mismoContenido compara dos archivos byte a byte.
func mismoContenido(a, b string) bool {
	da, err1 := os.ReadFile(a)
	db, err2 := os.ReadFile(b)
	return err1 == nil && err2 == nil && bytes.Equal(da, db)
}

func copiar(origen, destino string) error {
	in, err := os.Open(origen)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := destino + ".nuevo"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, destino)
}

func iniciarServicio(exe string) error {
	if servicioCorriendo() {
		return nil
	}
	cmd := exec.Command(exe, "-servicio")
	ocultarVentana(cmd)
	return cmd.Start()
}

func vincular(c configuracion) {
	codigo := tunel.CodigoVinculacion()
	ctx, cancel := context.WithTimeout(context.Background(), minutosCodigo*time.Minute)
	defer cancel()
	resultado := make(chan error, 1)
	go func() { resultado <- tunel.VincularPC(ctx, urlSenal, codigo, c.Vinculo) }()

	avisar(fmt.Sprintf(
		"Jueganativo está instalado y arrancará con Windows.\n\n"+
			"Para vincular tu celular, abre la app Jueganativo, toca  +  y elige\n"+
			"\"Vincular PC para jugar fuera de casa\". Escribe este código:\n\n"+
			"            %s %s\n\n"+
			"El código vale %d minutos. Toca Aceptar y luego escríbelo en el celular.",
		codigo[:3], codigo[3:], minutosCodigo), false)

	if err := <-resultado; err != nil {
		avisar("No se completó la vinculación: "+err.Error()+
			"\n\nVuelve a abrir Jueganativo en la PC para obtener un código nuevo.", true)
		return
	}
	avisar("¡Listo! Tu celular quedó vinculado.\n\nYa puedes jugar fuera de casa: abre Jueganativo en el celular.", false)
}

func main() {
	esServicio := flag.Bool("servicio", false, "modo en segundo plano")
	esHijo := flag.Bool("servicio-hijo", false, "uso interno: el servicio real, vigilado por -servicio")
	desinstalar := flag.Bool("desinstalar", false, "quitar el arranque automático")
	grabar := flag.Bool("grabar", false, "configurar el inicio automático de un juego")
	iniciar := flag.String("iniciar", "", "abrir un juego configurado (lo usa Sunshine)")
	cerrar := flag.String("cerrar", "", "cerrar un juego configurado (lo usa Sunshine)")
	confSunshine := flag.String("configurar-sunshine", "", "agregar un juego configurado a Sunshine")
	flag.Parse()

	switch {
	case *cerrar != "":
		cerrarJuego(*cerrar)
	case *confSunshine != "":
		configurarSunshine(*confSunshine)
	case *esServicio:
		servicioVigilado()
	case *esHijo:
		servicio()
	case *iniciar != "":
		iniciarJuego(*iniciar)
	case *grabar:
		grabarReceta()
	case *desinstalar:
		_ = arranqueAutomatico("", false)
		avisar("Jueganativo ya no arrancará con Windows.", false)
	default:
		_, errPrevia := cargarConfig()
		c := configuracionOCrear()
		exe, err := instalar()
		if err != nil {
			avisar("No se pudo instalar el arranque automático: "+err.Error(), true)
		}
		if exe == "" {
			exe, _ = os.Executable()
		}
		if err := iniciarServicio(exe); err != nil {
			avisar("No se pudo iniciar el servicio: "+err.Error(), true)
		}
		if errPrevia != nil {
			vincular(c) // primera vez: vincular el celular
			return
		}
		switch preguntar("Jueganativo está funcionando.\n\n" +
			"¿Qué quieres hacer?\n\n" +
			"Sí  →  Configurar el inicio automático de un juego\n" +
			"No  →  Vincular otro celular\n" +
			"Cancelar  →  Nada, salir") {
		case "si":
			grabarReceta()
		case "no":
			vincular(c)
		}
	}
}
