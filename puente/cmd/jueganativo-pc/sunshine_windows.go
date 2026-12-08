//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	shell32        = syscall.NewLazyDLL("shell32.dll")
	pShellExecuteW = shell32.NewProc("ShellExecuteW")
)

// cerrarJuego cierra el juego (y su launcher) con calma; si no responde, a la fuerza.
func cerrarJuego(nombre string) {
	defer registroRecetas()()
	r, err := buscarReceta(nombre)
	if err != nil {
		log.Println(err)
		return
	}
	if err := r.validar(); err != nil {
		log.Printf("receta %q inválida, no se cierra nada: %v", r.Nombre, err)
		return
	}
	log.Printf("cerrando %s", r.Nombre)
	detenerInicioPendiente(r.Nombre) // si el celular se fue mientras el menú de perfiles estaba abierto
	for _, ruta := range []string{r.Juego, r.Lanzador} {
		for _, v := range ventanasVisibles() {
			if strings.EqualFold(v.ruta, ruta) {
				_, _, _ = pPostMessageW.Call(v.hwnd, 0x10, 0, 0) // WM_CLOSE: que se cierre como si tocaras la X
			}
		}
	}
	fin := time.Now().Add(12 * time.Second)
	for time.Now().Before(fin) {
		if _, ok := ventanaDe(r.Juego); !ok {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	for _, ruta := range []string{r.Juego, r.Lanzador} {
		cmd := exec.Command("taskkill", "/F", "/IM", filepath.Base(ruta))
		ocultarVentana(cmd)
		if cmd.Run() == nil {
			log.Printf("%s cerrado a la fuerza", filepath.Base(ruta))
		}
	}
}

func carpetaSunshine() string {
	candidatas := []string{}
	for _, v := range ventanasVisibles() {
		if strings.EqualFold(filepath.Base(v.ruta), "sunshine.exe") {
			candidatas = append(candidatas, filepath.Dir(v.ruta))
		}
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), `C:\Program Files`} {
		if base != "" {
			candidatas = append(candidatas, filepath.Join(base, "Sunshine"))
		}
	}
	for _, c := range candidatas {
		if _, err := os.Stat(filepath.Join(c, "config", "apps.json")); err == nil {
			return c
		}
	}
	return ""
}

// configurarSunshine agrega (o actualiza) el juego en las aplicaciones de Sunshine.
// Necesita permisos de administrador: se llama a sí mismo elevado.
func configurarSunshine(nombre string) {
	defer registroRecetas()()
	r, err := buscarReceta(nombre)
	if err != nil {
		avisar(err.Error(), true)
		return
	}
	dir := carpetaSunshine()
	if dir == "" {
		avisar("No encontré la carpeta de Sunshine. Agrega el juego a mano en Sunshine.", true)
		return
	}
	ruta := filepath.Join(dir, "config", "apps.json")
	original, err := os.ReadFile(ruta)
	if err != nil {
		avisar("No pude leer la configuración de Sunshine: "+err.Error(), true)
		return
	}
	var cfg map[string]any
	if err := json.Unmarshal(original, &cfg); err != nil {
		avisar("La configuración de Sunshine tiene un formato que no reconozco; agrega el juego a mano.", true)
		return
	}
	exe := filepath.Join(carpeta(), nombreArchivo) // la copia instalada, que no cambia de lugar
	if _, err := os.Stat(exe); err != nil {
		exe, _ = os.Executable()
	}
	titulo := r.Titulo
	if titulo == "" {
		titulo = strings.ReplaceAll(r.Nombre, "-", " ")
	}
	app := map[string]any{
		"name":        titulo,
		"detached":    []any{comandoSunshine(exe, r.Nombre)},
		"prep-cmd":    []any{map[string]any{"do": "", "undo": fmt.Sprintf(`"%s" -cerrar "%s"`, exe, r.Nombre), "elevated": true}},
		"elevated":    true,
		"auto-detach": true,
		"wait-all":    true,
	}
	vigentes := map[string]bool{}
	for _, rr := range cargarRecetas() {
		vigentes[strings.ToLower(rr.Nombre)] = true
	}
	apps, _ := cfg["apps"].([]any)
	nuevas := []any{}
	for _, a := range apps {
		if m, ok := a.(map[string]any); ok && appHuerfana(m, vigentes) {
			log.Printf("Sunshine: se quita la app anterior %q", fmt.Sprint(m["name"]))
			continue
		}
		if m, ok := a.(map[string]any); ok && strings.EqualFold(fmt.Sprint(m["name"]), titulo) {
			if img, ok := m["image-path"]; ok {
				app["image-path"] = img // conservar la portada que ya tenía
			}
			continue
		}
		nuevas = append(nuevas, a)
	}
	cfg["apps"] = append(nuevas, app)
	datos, _ := json.MarshalIndent(cfg, "", "  ")

	_ = os.WriteFile(ruta+".antes-de-jueganativo", original, 0o644)
	if err := os.WriteFile(ruta, datos, 0o644); err != nil {
		avisar("No pude guardar en Sunshine: "+err.Error(), true)
		return
	}
	log.Printf("Sunshine: app %q agregada en %s", titulo, ruta)

	// Reiniciar Sunshine para que lea el cambio
	for _, args := range [][]string{{"stop", "SunshineService"}, {"start", "SunshineService"}} {
		cmd := exec.Command("net", args...)
		ocultarVentana(cmd)
		_ = cmd.Run()
	}
	avisar(fmt.Sprintf("¡Listo! \"%s\" ya está en Sunshine.\n\n"+
		"• Al abrirlo desde el celular, se inicia solo.\n"+
		"• Al elegir \"Cerrar el juego\" en el celular, se cierra en la PC.\n"+
		"• Al elegir \"Pausar\", sigue abierto y lo retomas al instante.\n\n"+
		"En el celular: entra a tu PC, mantén presionado el juego y elige \"Crear acceso directo\".\n"+
		"En esta PC también quedó un ícono en el escritorio con el mismo menú de perfiles.\n"+
		"Si quieres portada, agrégala en Sunshine › Aplicaciones.", titulo), false)
}

// pedirAdministrador vuelve a abrir este programa con permisos de administrador.
func pedirAdministrador(args string) error {
	exe, _ := os.Executable()
	verbo, _ := syscall.UTF16PtrFromString("runas")
	archivo, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(args)
	r, _, _ := pShellExecuteW.Call(0, uintptr(unsafe.Pointer(verbo)), uintptr(unsafe.Pointer(archivo)),
		uintptr(unsafe.Pointer(params)), 0, 1)
	if r <= 32 {
		return fmt.Errorf("no se concedió el permiso (código %d)", r)
	}
	return nil
}

// appHuerfana dice si una app de Sunshine la creó Jueganativo para un juego que ya no existe.
func appHuerfana(app map[string]any, vigentes map[string]bool) bool {
	cmds, _ := app["detached"].([]any)
	for _, c := range cmds {
		t := fmt.Sprint(c)
		i := strings.Index(t, nombreArchivo+`" -iniciar "`)
		if i < 0 {
			continue
		}
		resto := t[i+len(nombreArchivo+`" -iniciar "`):]
		if j := strings.Index(resto, `"`); j > 0 && !vigentes[strings.ToLower(resto[:j])] {
			return true
		}
	}
	return false
}
