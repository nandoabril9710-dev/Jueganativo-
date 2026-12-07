//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"
)

var (
	user32      = syscall.NewLazyDLL("user32.dll")
	pMessageBox = user32.NewProc("MessageBoxW")
)

func avisar(texto string, esError bool) {
	t, _ := syscall.UTF16PtrFromString(texto)
	c, _ := syscall.UTF16PtrFromString(tituloVentanas)
	estilo := uintptr(0x40) // MB_ICONINFORMATION
	if esError {
		estilo = 0x10 // MB_ICONERROR
	}
	_, _, _ = pMessageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), estilo|0x40000) // MB_TOPMOST
}

func ocultarVentana(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

const claveRun = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func arranqueAutomatico(exe string, activar bool) error {
	var cmd *exec.Cmd
	if activar {
		cmd = exec.Command("reg", "add", claveRun, "/v", "Jueganativo", "/t", "REG_SZ",
			"/d", `"`+exe+`" -servicio`, "/f")
	} else {
		cmd = exec.Command("reg", "delete", claveRun, "/v", "Jueganativo", "/f")
	}
	ocultarVentana(cmd)
	return cmd.Run()
}

// detenerOtrasCopias cierra las versiones anteriores del programa que estén corriendo.
func detenerOtrasCopias() {
	cmd := exec.Command("taskkill", "/F", "/IM", nombreArchivo, "/FI", "PID ne "+strconv.Itoa(os.Getpid()))
	ocultarVentana(cmd)
	_ = cmd.Run()
}
