//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	pEnumWindows               = user32.NewProc("EnumWindows")
	pGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisible           = user32.NewProc("IsWindowVisible")
	pGetWindowRect             = user32.NewProc("GetWindowRect")
	pGetWindowTextW            = user32.NewProc("GetWindowTextW")
	pSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	pShowWindow                = user32.NewProc("ShowWindow")
	pIsIconic                  = user32.NewProc("IsIconic")
	pSetCursorPos              = user32.NewProc("SetCursorPos")
	pGetCursorPos              = user32.NewProc("GetCursorPos")
	pSendInput                 = user32.NewProc("SendInput")
	pGetAsyncKeyState          = user32.NewProc("GetAsyncKeyState")
	pWindowFromPoint           = user32.NewProc("WindowFromPoint")
	pGetAncestor               = user32.NewProc("GetAncestor")
	pSetProcessDPIAware        = user32.NewProc("SetProcessDPIAware")
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	pOpenProcess               = kernel32.NewProc("OpenProcess")
	pQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	pCloseHandle               = kernel32.NewProc("CloseHandle")
	pCreateToolhelp32Snapshot  = kernel32.NewProc("CreateToolhelp32Snapshot")
	pProcess32FirstW           = kernel32.NewProc("Process32FirstW")
	pProcess32NextW            = kernel32.NewProc("Process32NextW")
	pGetProcessIoCounters      = kernel32.NewProc("GetProcessIoCounters")
	pFindWindowW               = user32.NewProc("FindWindowW")
	pBringWindowToTop          = user32.NewProc("BringWindowToTop")
	pGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	pSetPriorityClass          = kernel32.NewProc("SetPriorityClass")
	pPostMessageW              = user32.NewProc("PostMessageW")
)

type rectW struct{ Left, Top, Right, Bottom int32 }
type puntoW struct{ X, Y int32 }

type ventana struct {
	hwnd   uintptr
	pid    uint32
	ruta   string
	titulo string
	r      rectW
}

func (v ventana) area() int64 {
	return int64(v.r.Right-v.r.Left) * int64(v.r.Bottom-v.r.Top)
}

func init() {
	_, _, _ = pSetProcessDPIAware.Call()
	juegoAbierto = func(r Receta) bool { _, ok := ventanaDe(r.Juego); return ok }
}

func rutaProceso(pid uint32) string {
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func datosVentana(h uintptr) ventana {
	v := ventana{hwnd: h}
	_, _, _ = pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&v.pid)))
	_, _, _ = pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&v.r)))
	t := make([]uint16, 256)
	n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)))
	v.titulo = syscall.UTF16ToString(t[:n])
	v.ruta = rutaProceso(v.pid)
	return v
}

var (
	muEnum      sync.Mutex
	encontradas []uintptr
	llamadaEnum = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if vis, _, _ := pIsWindowVisible.Call(h); vis != 0 {
			encontradas = append(encontradas, h)
		}
		return 1
	})
)

// ventanasVisibles devuelve las ventanas principales visibles con su proceso.
func ventanasVisibles() []ventana {
	muEnum.Lock()
	encontradas = nil
	_, _, _ = pEnumWindows.Call(llamadaEnum, 0)
	hs := append([]uintptr(nil), encontradas...)
	muEnum.Unlock()
	var res []ventana
	for _, h := range hs {
		v := datosVentana(h)
		if v.area() > 0 {
			res = append(res, v)
		}
	}
	return res
}

// ventanaDe devuelve la ventana visible más grande del programa indicado.
func ventanaDe(ruta string) (ventana, bool) {
	var mejor ventana
	ok := false
	if ruta == "" { // sin ruta coincidirían ventanas de procesos que no se pueden leer
		return mejor, false
	}
	for _, v := range ventanasVisibles() {
		if strings.EqualFold(v.ruta, ruta) && v.area() > mejor.area() {
			mejor, ok = v, true
		}
	}
	return mejor, ok
}

// --- entrada simulada ---

type entradaW struct {
	tipo  uint32
	_     uint32
	datos [32]byte
}

func teclaAlt(abajo bool) entradaW {
	e := entradaW{tipo: 1}                           // INPUT_KEYBOARD
	binary.LittleEndian.PutUint16(e.datos[0:], 0x12) // VK_MENU
	if !abajo {
		binary.LittleEndian.PutUint32(e.datos[4:], 0x2) // KEYEVENTF_KEYUP
	}
	return e
}

func boton(bandera uint32) entradaW {
	e := entradaW{tipo: 0} // INPUT_MOUSE
	binary.LittleEndian.PutUint32(e.datos[12:], bandera)
	return e
}

func enviar(es ...entradaW) {
	_, _, _ = pSendInput.Call(uintptr(len(es)), uintptr(unsafe.Pointer(&es[0])), unsafe.Sizeof(entradaW{}))
}

func alFrente(h uintptr) {
	if min, _, _ := pIsIconic.Call(h); min != 0 {
		_, _, _ = pShowWindow.Call(h, 9) // SW_RESTORE
	}
	_, _, _ = pShowWindow.Call(h, 5) // SW_SHOW
	// Truco habitual: una pulsación de Alt permite traer la ventana al frente
	enviar(teclaAlt(true), teclaAlt(false))
	_, _, _ = pBringWindowToTop.Call(h)
	_, _, _ = pSetForegroundWindow.Call(h)
}

// asegurarAlFrente insiste unos segundos: algunos juegos arrancan minimizados o detrás.
func asegurarAlFrente(ruta string) {
	for i := 0; i < 12; i++ {
		v, ok := ventanaDe(ruta)
		if ok {
			alFrente(v.hwnd)
			fg, _, _ := pGetForegroundWindow.Call()
			min, _, _ := pIsIconic.Call(v.hwnd)
			if fg == v.hwnd && min == 0 && i >= 2 {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// esperarPantallaInicio espera a que la ventana del juego deje de cambiar de tamaño
// (la carga inicial suele redimensionarla) y da unos segundos para que dibuje el menú.
func esperarPantallaInicio(ruta string) {
	var ultimo rectW
	estable := 0
	fin := time.Now().Add(60 * time.Second)
	for estable < 4 && time.Now().Before(fin) {
		time.Sleep(500 * time.Millisecond)
		v, ok := ventanaDe(ruta)
		if !ok {
			estable = 0
			continue
		}
		if v.r == ultimo && v.r.Right-v.r.Left >= 640 {
			estable++
		} else {
			estable = 0
			ultimo = v.r
		}
	}
	time.Sleep(3 * time.Second)
}

// priorizarTransmision le da prioridad a Sunshine y baja la del juego: en PC modestas
// la transmisión no se traba aunque el juego exija mucho.
func priorizarTransmision(rutaJuego string) {
	snap, _, _ := pCreateToolhelp32Snapshot.Call(0x2, 0)
	if snap == 0 || snap == uintptr(syscall.InvalidHandle) {
		return
	}
	defer pCloseHandle.Call(snap)
	var e procesoEntry
	e.dwSize = uint32(unsafe.Sizeof(e))
	for r, _, _ := pProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = pProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e))) {
		ruta := rutaProceso(e.th32ProcessID)
		var clase uintptr
		switch {
		case strings.EqualFold(filepath.Base(ruta), "sunshine.exe"):
			clase = 0x80 // HIGH_PRIORITY_CLASS
		case strings.EqualFold(ruta, rutaJuego):
			clase = 0x4000 // BELOW_NORMAL_PRIORITY_CLASS
		default:
			continue
		}
		h, _, _ := pOpenProcess.Call(0x0200|0x1000, 0, uintptr(e.th32ProcessID)) // SET_INFORMATION | QUERY_LIMITED
		if h == 0 {
			continue
		}
		if ok, _, _ := pSetPriorityClass.Call(h, clase); ok != 0 {
			log.Printf("prioridad ajustada: %s", filepath.Base(ruta))
		}
		pCloseHandle.Call(h)
	}
}

func clicEn(v ventana, fx, fy float64) {
	alFrente(v.hwnd)
	time.Sleep(400 * time.Millisecond)
	v = datosVentana(v.hwnd) // posición actual
	x := v.r.Left + int32(fx*float64(v.r.Right-v.r.Left))
	y := v.r.Top + int32(fy*float64(v.r.Bottom-v.r.Top))
	_, _, _ = pSetCursorPos.Call(uintptr(x), uintptr(y))
	time.Sleep(120 * time.Millisecond)
	enviar(boton(0x2)) // izquierdo abajo
	time.Sleep(60 * time.Millisecond)
	enviar(boton(0x4)) // izquierdo arriba
}

func botonIzquierdoPresionado() bool {
	r, _, _ := pGetAsyncKeyState.Call(0x01)
	return r&0x8000 != 0
}

func esperarClic(limite time.Duration) (puntoW, bool) {
	fin := time.Now().Add(limite)
	for botonIzquierdoPresionado() && time.Now().Before(fin) { // soltar el clic del "Aceptar"
		time.Sleep(20 * time.Millisecond)
	}
	for time.Now().Before(fin) {
		if botonIzquierdoPresionado() {
			var p puntoW
			_, _, _ = pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			return p, true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return puntoW{}, false
}

func ventanaBajo(p puntoW) ventana {
	arg := uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32
	h, _, _ := pWindowFromPoint.Call(arg)
	if raiz, _, _ := pGetAncestor.Call(h, 2); raiz != 0 { // GA_ROOT
		h = raiz
	}
	return datosVentana(h)
}

// ------------------------------- grabar -------------------------------

func grabarReceta() {
	defer registroRecetas()()
	propio, _ := os.Executable()

	avisar("Configurar el inicio automático — paso 1 de 3\n\n"+
		"Abre el launcher del juego como siempre.\n\n"+
		"Cuando esté listo para darle a Iniciar, toca Aceptar.", false)

	avisar("Paso 2 de 3\n\n"+
		"Toca Aceptar y luego haz UN clic en el botón del launcher que inicia el juego "+
		"(Iniciar, Start, Jugar…).\n\nTienes 2 minutos.", false)

	var lanz ventana
	antes := map[string]bool{}
	for _, v := range ventanasVisibles() {
		antes[strings.ToLower(v.ruta)] = true
	}
	p, ok := esperarClic(2 * time.Minute)
	if !ok {
		avisar("No detecté ningún clic. Vuelve a abrir Jueganativo para intentarlo de nuevo.", true)
		return
	}
	lanz = ventanaBajo(p)
	if lanz.ruta == "" || strings.EqualFold(lanz.ruta, propio) {
		avisar("No pude identificar la ventana del launcher. Intenta de nuevo haciendo clic directamente en el botón.", true)
		return
	}
	fx, fy := fraccion(lanz, p)
	log.Printf("clic grabado en %s (%q) en %.3f, %.3f", lanz.ruta, lanz.titulo, fx, fy)
	if esJuegoConocido(lanz.ruta) {
		log.Printf("el clic fue en el juego, no en el launcher: no se guarda nada")
		avisar("Ese clic fue dentro del JUEGO, no en el launcher.\n\n"+
			"Cierra el juego, abre solo el launcher y vuelve a abrir Jueganativo para intentarlo de nuevo.", true)
		return
	}

	// Esperar a que aparezca una ventana grande de un programa nuevo: el juego.
	// Algunos launchers abren otras ventanas antes (actualizador, ventana principal),
	// así que preguntamos al usuario si la ventana detectada es realmente el juego.
	descartadas := map[string]bool{}
	var juego ventana
	fin := time.Now().Add(6 * time.Minute)
	for time.Now().Before(fin) && juego.hwnd == 0 {
		time.Sleep(time.Second)
		var candidata ventana
		for _, v := range ventanasVisibles() {
			r := strings.ToLower(v.ruta)
			if r == "" || antes[r] || descartadas[r] || strings.EqualFold(v.ruta, lanz.ruta) || strings.EqualFold(v.ruta, propio) {
				continue
			}
			if v.r.Right-v.r.Left >= 640 && v.r.Bottom-v.r.Top >= 400 && v.area() > candidata.area() {
				candidata = v
			}
		}
		if candidata.hwnd == 0 {
			continue
		}
		time.Sleep(2 * time.Second) // que termine de abrir y tenga su título final
		candidata = datosVentana(candidata.hwnd)
		titulo := candidata.titulo
		if titulo == "" {
			titulo = "(sin título)"
		}
		switch preguntar(fmt.Sprintf("Se abrió esta ventana:\n\n   %s\n   (%s)\n\n"+
			"¿Es el JUEGO ya abierto?\n\n"+
			"Sí  →  es el juego\n"+
			"No  →  todavía no (es el launcher u otra ventana): sigo esperando\n"+
			"Cancelar  →  dejar de configurar", titulo, filepath.Base(candidata.ruta))) {
		case "si":
			juego = candidata
		case "no":
			descartadas[strings.ToLower(candidata.ruta)] = true
			log.Printf("descartada: %s", candidata.ruta)
		default:
			return
		}
	}
	if juego.hwnd == 0 || juego.ruta == "" {
		log.Println("no se detectó la ventana del juego: no se guarda nada")
		avisar("No vi abrirse el juego después de tu clic, así que no guardé nada.\n\n"+
			"Asegúrate de que el juego esté cerrado, abre solo el launcher y vuelve a abrir Jueganativo.", true)
		return
	}
	log.Printf("juego detectado: %s (%q)", juego.ruta, juego.titulo)

	login := false
	var ux, uy, cx, cy float64
	if preguntar("Paso 3 de 3\n\n"+
		"¿El juego te pide ID y contraseña en su pantalla de inicio?\n\n"+
		"Sí  →  te muestro cómo marcar dónde van (para entrar solo con tus perfiles)\n"+
		"No  →  terminamos") == "si" {
		avisar("Espera a que el juego muestre la pantalla donde se escriben el ID y la contraseña.\n\n"+
			"Cuando la veas, toca Aceptar y haz UN clic dentro de la casilla del ID.", false)
		p, ok := esperarClic(3 * time.Minute)
		if !ok {
			avisar("No detecté ningún clic. Vuelve a intentarlo.", true)
			return
		}
		if v, ok := ventanaDe(juego.ruta); ok {
			juego = v
		}
		ux, uy = fraccion(juego, p)
		avisar("Bien. Toca Aceptar y haz UN clic dentro de la casilla de la CONTRASEÑA.", false)
		p, ok = esperarClic(2 * time.Minute)
		if !ok {
			avisar("No detecté ningún clic. Vuelve a intentarlo.", true)
			return
		}
		if v, ok := ventanaDe(juego.ruta); ok {
			juego = v
		}
		cx, cy = fraccion(juego, p)
		login = true
		log.Printf("casillas del juego grabadas: ID %.3f,%.3f  contraseña %.3f,%.3f", ux, uy, cx, cy)
	}

	titulo := tituloDelJuego(lanz.titulo, juego.titulo, juego.ruta)
	r := Receta{
		Nombre:    nombreCorto(titulo, juego.ruta),
		Lanzador:  lanz.ruta,
		ClicX:     fx,
		ClicY:     fy,
		Juego:     juego.ruta,
		EsperaSeg: 8,
		Login:     login,
		UsuarioX:  ux,
		UsuarioY:  uy,
		ClaveX:    cx,
		ClaveY:    cy,
		Titulo:    titulo,
	}
	quitarRecetasDelLanzador(r.Lanzador, r.Nombre) // una configuración anterior equivocada
	if err := guardarReceta(r); err != nil {
		avisar("No se pudo guardar: "+err.Error(), true)
		return
	}
	if err := crearAccesoEscritorio(r); err != nil {
		log.Printf("no se pudo crear el ícono del escritorio: %v", err)
	}
	if preguntar(fmt.Sprintf("¡Grabé el inicio de \"%s\"!\n\n"+
		"¿Lo agrego ahora a Sunshine automáticamente?\n"+
		"(Windows te pedirá permiso de administrador y Sunshine se reiniciará.)\n\n"+
		"Sí  →  agregarlo solo\nNo  →  lo agrego yo a mano", titulo)) == "si" {
		if err := pedirAdministrador(fmt.Sprintf(`-configurar-sunshine "%s"`, r.Nombre)); err == nil {
			return
		}
	}
	destino := filepath.Join(carpeta(), nombreArchivo)
	if _, err := os.Stat(destino); err != nil {
		destino = propio
	}
	cmd := comandoSunshine(destino, r.Nombre)
	copiado := copiarAlPortapapeles(cmd) == nil
	nota := "El comando para iniciar ya está copiado: solo pégalo (Ctrl+V)."
	if !copiado {
		nota = "Comando para iniciar:\n" + cmd
	}
	avisar(fmt.Sprintf("Para agregarlo a mano en Sunshine (https://localhost:47990):\n"+
		"1. Aplicaciones → Agregar nueva. Nombre: %s\n"+
		"2. En \"Comandos independientes\" pega el comando para iniciar.\n"+
		"3. En \"Comandos de preparación\", en Deshacer, pon:\n   \"%s\" -cerrar \"%s\"\n"+
		"4. Marca \"Ejecutar como administrador\" y guarda.\n\n%s",
		titulo, destino, r.Nombre, nota), false)
}

func fraccion(v ventana, p puntoW) (float64, float64) {
	ancho, alto := float64(v.r.Right-v.r.Left), float64(v.r.Bottom-v.r.Top)
	if ancho <= 0 || alto <= 0 {
		return 0.5, 0.5
	}
	return float64(p.X-v.r.Left) / ancho, float64(p.Y-v.r.Top) / alto
}

// crearAccesoEscritorio pone en el escritorio de la PC un ícono que abre el juego con el
// mismo menú de perfiles que se ve desde el celular.
func crearAccesoEscritorio(r Receta) error {
	exe := filepath.Join(carpeta(), nombreArchivo)
	if _, err := os.Stat(exe); err != nil {
		exe, _ = os.Executable()
	}
	titulo := r.Titulo
	if titulo == "" {
		titulo = r.Nombre
	}
	guion := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" +
		"[IO.Path]::Combine([Environment]::GetFolderPath('Desktop'), $env:JN_TITULO + '.lnk'));" +
		"$s.TargetPath=$env:JN_EXE; $s.Arguments='-iniciar \"' + $env:JN_NOMBRE + '\"';" +
		"$s.IconLocation=$env:JN_ICONO + ',0'; $s.Description='Abrir con Jueganativo'; $s.Save()"
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", guion)
	cmd.Env = append(os.Environ(), "JN_TITULO="+limpiarNombreArchivo(titulo), "JN_EXE="+exe,
		"JN_NOMBRE="+r.Nombre, "JN_ICONO="+r.Juego)
	ocultarVentana(cmd)
	return cmd.Run()
}

func limpiarNombreArchivo(s string) string {
	var b strings.Builder
	for _, c := range s {
		if strings.ContainsRune(`<>:"/\|?*`, c) || c < 32 {
			continue
		}
		b.WriteRune(c)
	}
	if b.Len() == 0 {
		return "Juego"
	}
	return b.String()
}

// ----------------------- detección de actualizaciones -----------------------

type procesoEntry struct {
	dwSize              uint32
	cntUsage            uint32
	th32ProcessID       uint32
	th32DefaultHeapID   uintptr
	th32ModuleID        uint32
	cntThreads          uint32
	th32ParentProcessID uint32
	pcPriClassBase      int32
	dwFlags             uint32
	szExeFile           [260]uint16
}

type contadoresIO struct {
	lecturas, escrituras, otras            uint64
	bytesLeidos, bytesEscritos, bytesOtros uint64
}

// bytesEscritos suma lo que han escrito en disco los programas que están dentro de
// las carpetas indicadas (launcher, juego y sus actualizadores).
func bytesEscritos(carpetas []string) uint64 {
	snap, _, _ := pCreateToolhelp32Snapshot.Call(0x2, 0) // TH32CS_SNAPPROCESS
	if snap == uintptr(syscall.InvalidHandle) || snap == 0 {
		return 0
	}
	defer pCloseHandle.Call(snap)
	var e procesoEntry
	e.dwSize = uint32(unsafe.Sizeof(e))
	var total uint64
	for r, _, _ := pProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = pProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e))) {
		ruta := strings.ToLower(rutaProceso(e.th32ProcessID))
		if ruta == "" {
			continue
		}
		dentro := false
		for _, c := range carpetas {
			if strings.HasPrefix(ruta, c) {
				dentro = true
				break
			}
		}
		if !dentro {
			continue
		}
		h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(e.th32ProcessID))
		if h == 0 {
			continue
		}
		var io contadoresIO
		if ok, _, _ := pGetProcessIoCounters.Call(h, uintptr(unsafe.Pointer(&io))); ok != 0 {
			total += io.bytesEscritos
		}
		pCloseHandle.Call(h)
	}
	return total
}

func carpetasDe(r Receta) []string {
	var cs []string
	for _, ruta := range []string{r.Lanzador, r.Juego} {
		d := strings.ToLower(filepath.Dir(ruta))
		// La carpeta padre cubre launchers que guardan el juego en una subcarpeta hermana
		if p := filepath.Dir(d); len(p) > 3 {
			d = p
		}
		cs = append(cs, d+string(filepath.Separator))
	}
	return cs
}

const (
	umbralActualizacion = 400 * 1024 // bytes por segundo escritos: se está actualizando
	tituloAviso         = "Jueganativo — actualizando"
)

// esperarActualizacion no deja hacer clic mientras el juego se actualiza.
// Muestra un aviso en la pantalla (visible en el celular) y lo cierra al terminar.
func esperarActualizacion(r Receta) {
	carpetas := carpetasDe(r)
	medir := func() float64 {
		a := bytesEscritos(carpetas)
		time.Sleep(3 * time.Second)
		b := bytesEscritos(carpetas)
		if b < a {
			return 0
		}
		return float64(b-a) / 3
	}
	tasa := medir()
	if tasa < umbralActualizacion {
		return
	}
	log.Printf("actualización detectada (%.0f KB/s escritos)", tasa/1024)
	avisarFase(r.Nombre, "actualizando", "Actualizando el juego… se abrirá solo al terminar")
	mostrarAviso("El juego se está actualizando.\n\n" +
		"Jueganativo lo abrirá solo en cuanto termine. Puedes esperar aquí.")
	defer cerrarAviso()

	tranquilas := 0
	fin := time.Now().Add(90 * time.Minute)
	for tranquilas < 3 && time.Now().Before(fin) {
		if t := medir(); t < umbralActualizacion {
			tranquilas++
		} else {
			tranquilas = 0
		}
	}
	log.Println("la actualización terminó")
	time.Sleep(3 * time.Second) // dar tiempo a que el botón vuelva a "Iniciar"
}

func mostrarAviso(texto string) {
	go func() {
		runtime.LockOSThread()
		t, _ := syscall.UTF16PtrFromString(texto)
		c, _ := syscall.UTF16PtrFromString(tituloAviso)
		_, _, _ = pMessageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40|0x40000)
	}()
}

func cerrarAviso() {
	c, _ := syscall.UTF16PtrFromString(tituloAviso)
	for i := 0; i < 10; i++ {
		h, _, _ := pFindWindowW.Call(0, uintptr(unsafe.Pointer(c)))
		if h == 0 {
			return
		}
		_, _, _ = pPostMessageW.Call(h, 0x10, 0, 0) // WM_CLOSE
		time.Sleep(200 * time.Millisecond)
	}
}

// ------------------------------- iniciar -------------------------------

func iniciarJuego(nombre string) {
	defer registroRecetas()()
	r, err := buscarReceta(nombre)
	if err != nil {
		log.Println(err)
		avisarFase(nombre, "error", "Este juego no está configurado en la PC")
		return
	}
	if err := r.validar(); err != nil {
		log.Printf("receta %q inválida: %v", r.Nombre, err)
		avisarFase(r.Nombre, "error", "La configuración del juego está incompleta: vuelve a grabar el inicio en la PC")
		return
	}
	log.Printf("iniciando %s", r.Nombre)
	asegurarServicio() // sin él no hay pantalla de carga ni elección de cuenta del celular
	fase := func(f, m string) { avisarFase(r.Nombre, f, m) }
	go prepararPC() // permisos de red y ajustes de Sunshine (corre como administrador)

	// Juego listo: pone la ventana al frente, da prioridad a la transmisión y quita la pantalla de carga
	var perfil *Perfil
	terminar := func() {
		fase("cargando", "Cargando el juego…")
		asegurarAlFrente(r.Juego)
		esperarPantallaInicio(r.Juego)
		asegurarAlFrente(r.Juego)
		priorizarTransmision(r.Juego)
		if perfil != nil && r.Login {
			iniciarSesionEnJuego(r, *perfil, fase)
		}
		fase("listo", "")
		log.Println("juego listo")
	}

	if _, ok := ventanaDe(r.Juego); ok {
		log.Println("el juego ya estaba abierto: al frente")
		asegurarAlFrente(r.Juego)
		priorizarTransmision(r.Juego)
		fase("listo", "")
		return
	}

	// Perfiles: elegir con quién se juega (solo si el juego pide ID y contraseña)
	manual := false
	detenerInicioPendiente(r.Nombre) // un inicio anterior que se quedó en el menú de perfiles
	if r.Login {
		// Lo normal: el jugador ya eligió su cuenta en el menú del celular
		if e, ok := pedirEleccion(r.Nombre); ok {
			if e.Tipo == "nuevo" {
				manual = true
			} else {
				for _, p := range perfilesDe(r.Nombre) {
					if strings.EqualFold(p.Nombre, e.Perfil) {
						p := p
						perfil = &p
					}
				}
			}
			if perfil != nil {
				log.Printf("cuenta elegida en el celular: %s", perfil.Nombre)
			} else if manual {
				log.Println("nuevo jugador elegido en el celular: escribirá su ID a mano en el juego")
			}
		}
	}
	if r.Login && perfil == nil && !manual {
		// Sin elección del celular (ícono del escritorio o app vieja): menú en la PC
		marcarInicioPendiente(r.Nombre)
		defer quitarInicioPendiente(r.Nombre)
		titulo := r.Titulo
		if titulo == "" {
			titulo = r.Nombre
		}
		fase("eligiendo", "Elige tu perfil")
		for perfil == nil && !manual {
			ps := perfilesDe(r.Nombre)
			e := mostrarSelector(titulo, ps)
			switch e.tipo {
			case "perfil":
				p := ps[e.indice]
				perfil = &p
			case "nuevo":
				manual = true
			case "agregar":
				p, err := guardarPerfil(r.Nombre, e.nombre, e.usuario, e.clave)
				if err != nil {
					avisar("No se pudo guardar el perfil: "+err.Error(), true)
					continue
				}
				perfil = &p
			case "quitar":
				_ = borrarPerfil(r.Nombre, ps[e.indice].Nombre)
			default:
				log.Println("cancelado en el menú de perfiles")
				fase("inactivo", "")
				return
			}
		}
		quitarInicioPendiente(r.Nombre) // ya salió del menú: -cerrar no debe matar el launcher por esta vía
		if perfil != nil {
			log.Printf("perfil elegido: %s", perfil.Nombre)
		} else {
			log.Println("nuevo jugador: escribirá su ID a mano en el juego")
		}
	}

	fase("abriendo", "Abriendo el launcher…")
	lanz, ok := ventanaDe(r.Lanzador)
	if !ok {
		cmd := exec.Command(r.Lanzador)
		cmd.Dir = filepath.Dir(r.Lanzador)
		if err := cmd.Start(); err != nil {
			log.Printf("no se pudo abrir el launcher: %v", err)
			if errors.Is(err, syscall.Errno(740)) {
				log.Println("el launcher pide administrador: marca \"Ejecutar como administrador\" en Sunshine")
			}
			fase("error", "No se pudo abrir el launcher")
			return
		}
		fin := time.Now().Add(90 * time.Second)
		for !ok && time.Now().Before(fin) {
			time.Sleep(500 * time.Millisecond)
			lanz, ok = ventanaDe(r.Lanzador)
		}
		if !ok {
			log.Println("el launcher no mostró su ventana")
			fase("error", "El launcher no se abrió")
			return
		}
		log.Println("launcher abierto; esperando a que cargue")
		time.Sleep(time.Duration(r.EsperaSeg) * time.Second)
	}
	asegurarAlFrente(r.Lanzador)

	for intento := 1; intento <= 4; intento++ {
		esperarActualizacion(r)
		if _, ok := ventanaDe(r.Juego); ok { // algunos launchers abren el juego solos al terminar
			log.Println("juego abierto")
			terminar()
			return
		}
		if v, ok := ventanaDe(r.Lanzador); ok {
			lanz = v
		}
		fase("iniciando", "Iniciando el juego…")
		log.Printf("clic en Iniciar (intento %d)", intento)
		diagnosticarClic(lanz, r.ClicX, r.ClicY, intento)
		clicEn(lanz, r.ClicX, r.ClicY)
		fin := time.Now().Add(25 * time.Second)
		for time.Now().Before(fin) {
			time.Sleep(500 * time.Millisecond)
			if _, ok := ventanaDe(r.Juego); ok {
				log.Println("juego abierto")
				terminar()
				return
			}
		}
	}
	log.Println("el juego no se abrió tras 4 intentos")
	fase("error", "El juego no se abrió. Revisa el launcher en pantalla.")
}

// diagnosticarClic deja en el registro (y en una captura) qué hay en pantalla antes de hacer
// clic en Iniciar: si otra ventana tapa el botón o el launcher no está al frente, se ve aquí.
func diagnosticarClic(lanz ventana, fx, fy float64, intento int) {
	alFrente(lanz.hwnd)
	time.Sleep(400 * time.Millisecond)
	v := datosVentana(lanz.hwnd)
	p := puntoW{X: v.r.Left + int32(fx*float64(v.r.Right-v.r.Left)), Y: v.r.Top + int32(fy*float64(v.r.Bottom-v.r.Top))}
	bajo := ventanaBajo(p)
	fg, _, _ := pGetForegroundWindow.Call()
	frente := datosVentana(fg)
	log.Printf("  launcher %q en (%d,%d)-(%d,%d); clic en (%d,%d)", v.titulo, v.r.Left, v.r.Top, v.r.Right, v.r.Bottom, p.X, p.Y)
	if bajo.hwnd != lanz.hwnd {
		log.Printf("  ¡el punto del clic lo tapa otra ventana!: %q (%s)", bajo.titulo, filepath.Base(bajo.ruta))
	}
	if fg != lanz.hwnd {
		log.Printf("  al frente está otra ventana: %q (%s)", frente.titulo, filepath.Base(frente.ruta))
	}
	dir := filepath.Join(carpeta(), "diagnostico")
	_ = os.MkdirAll(dir, 0o700)
	archivo := filepath.Join(dir, fmt.Sprintf("intento-%d.png", intento))
	guion := "Add-Type -AssemblyName System.Windows.Forms,System.Drawing;" +
		"$b=[Windows.Forms.SystemInformation]::VirtualScreen;" +
		"$i=New-Object Drawing.Bitmap $b.Width,$b.Height;" +
		"$g=[Drawing.Graphics]::FromImage($i);$g.CopyFromScreen($b.Left,$b.Top,0,0,$b.Size);" +
		"$i.Save($env:JN_ARCHIVO,[Drawing.Imaging.ImageFormat]::Png)"
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", guion)
	cmd.Env = append(os.Environ(), "JN_ARCHIVO="+archivo)
	ocultarVentana(cmd)
	if err := cmd.Run(); err == nil {
		log.Printf("  captura: %s", archivo)
	}
}

// asegurarServicio abre el servicio si no está corriendo. -iniciar corre como administrador
// (lo lanza Sunshine), así que el servicio se abre con permisos normales (runas /trustlevel)
// para que luego se pueda actualizar sin pedir permisos.
func asegurarServicio() {
	if servicioCorriendo() {
		return
	}
	log.Println("el servicio no estaba corriendo: se abre")
	exe := filepath.Join(carpeta(), nombreArchivo)
	if _, err := os.Stat(exe); err != nil {
		exe, _ = os.Executable()
	}
	cmd := exec.Command("runas", "/trustlevel:0x20000", `"`+exe+`" -servicio`)
	ocultarVentana(cmd)
	if cmd.Start() != nil {
		cmd = exec.Command(exe, "-servicio")
		ocultarVentana(cmd)
		_ = cmd.Start()
	}
	for i := 0; i < 20 && !servicioCorriendo(); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	time.Sleep(time.Second) // que abra también el puerto de estado
}

// ---------------- inicio pendiente (esperando en el menú de perfiles) ----------------
//
// Si el celular se desconecta mientras el menú de perfiles está abierto, Sunshine ejecuta
// -cerrar, pero el -iniciar seguía esperando para siempre y bloqueaba el .exe instalado.
// Mientras el menú está abierto se guarda el PID en un archivo para poder cerrarlo.

func rutaPendiente(nombre string) string {
	return filepath.Join(carpeta(), "iniciando-"+nombreCorto(nombre, "")+".pid")
}

func marcarInicioPendiente(nombre string) {
	_ = os.WriteFile(rutaPendiente(nombre), []byte(strconv.Itoa(os.Getpid())), 0o600)
}

// quitarInicioPendiente borra la marca solo si es de este proceso.
func quitarInicioPendiente(nombre string) {
	if datos, err := os.ReadFile(rutaPendiente(nombre)); err == nil &&
		strings.TrimSpace(string(datos)) == strconv.Itoa(os.Getpid()) {
		_ = os.Remove(rutaPendiente(nombre))
	}
}

// detenerInicioPendiente cierra un -iniciar del mismo juego que siga en el menú de perfiles,
// junto con su menú (PowerShell).
func detenerInicioPendiente(nombre string) {
	ruta := rutaPendiente(nombre)
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(datos)))
	if err != nil || pid == os.Getpid() {
		return
	}
	if strings.EqualFold(filepath.Base(rutaProceso(uint32(pid))), nombreArchivo) {
		cmd := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
		ocultarVentana(cmd)
		if cmd.Run() == nil {
			log.Printf("se cerró un inicio anterior que seguía en el menú de perfiles (PID %d)", pid)
		}
	}
	_ = os.Remove(ruta)
}

// iniciarSesionEnJuego escribe el ID y la contraseña del perfil en la pantalla de inicio del juego.
func iniciarSesionEnJuego(r Receta, p Perfil, fase func(string, string)) {
	clave, err := p.clave()
	if err != nil {
		log.Printf("no se pudo leer la contraseña del perfil: %v", err)
		fase("error", "No pude leer la contraseña del perfil; vuelve a agregarlo")
		return
	}
	v, ok := ventanaDe(r.Juego)
	if !ok {
		return
	}
	fase("sesion", "Iniciando sesión como "+p.Nombre+"…")
	log.Println("escribiendo ID y contraseña en el juego")
	clicEn(v, r.UsuarioX, r.UsuarioY)
	time.Sleep(300 * time.Millisecond)
	vaciarCampoJuego()
	escribirComoTeclado(p.Usuario)
	time.Sleep(200 * time.Millisecond)
	clicEn(v, r.ClaveX, r.ClaveY)
	time.Sleep(300 * time.Millisecond)
	vaciarCampoJuego()
	escribirComoTeclado(clave)
	time.Sleep(250 * time.Millisecond)
	pulsarScan(0x1C, false) // Enter
	time.Sleep(4 * time.Second)
}

// prepararPC deja lista la PC (necesita administrador; Sunshine ejecuta este programa así):
//   - permite en el Firewall el puerto de estado de la pantalla de carga en la red local
//   - ajusta Sunshine para PC modestas (preset de Quick Sync más rápido)
func prepararPC() {
	regla := "name=Jueganativo estado"
	ver := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", regla)
	ocultarVentana(ver)
	if ver.Run() != nil {
		add := exec.Command("netsh", "advfirewall", "firewall", "add", "rule", regla,
			"dir=in", "action=allow", "protocol=TCP", "localport=47912", "profile=private,domain")
		ocultarVentana(add)
		if add.Run() == nil {
			log.Println("Firewall: puerto de estado permitido en la red local")
		}
	}
	dir := carpetaSunshine()
	if dir == "" {
		return
	}
	conf := filepath.Join(dir, "config", "sunshine.conf")
	datos, err := os.ReadFile(conf)
	if err != nil {
		return
	}
	texto := string(datos)
	if !strings.Contains(texto, "qsv_preset") {
		if !strings.HasSuffix(texto, "\n") && len(texto) > 0 {
			texto += "\n"
		}
		texto += "qsv_preset = veryfast\n"
		if os.WriteFile(conf, []byte(texto), 0o644) == nil {
			log.Println("Sunshine: preset rápido de Quick Sync (se aplica al reiniciar Sunshine)")
		}
	}
}

func copiarAlPortapapeles(texto string) error {
	cmd := exec.Command("powershell", "-NoProfile", "-Command", "Set-Clipboard -Value $env:JN_TEXTO")
	cmd.Env = append(os.Environ(), "JN_TEXTO="+texto)
	ocultarVentana(cmd)
	return cmd.Run()
}

// preguntar muestra Sí/No/Cancelar y devuelve "si", "no" o "cancelar".
func preguntar(texto string) string {
	t, _ := syscall.UTF16PtrFromString(texto)
	c, _ := syscall.UTF16PtrFromString(tituloVentanas)
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x3|0x20|0x40000)
	switch r {
	case 6:
		return "si"
	case 7:
		return "no"
	}
	return "cancelar"
}
