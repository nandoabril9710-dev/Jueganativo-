//go:build !windows

package main

import (
	"fmt"
	"os/exec"
)

func avisar(texto string, _ bool)           { fmt.Println(texto) }
func ocultarVentana(*exec.Cmd)              {}
func arranqueAutomatico(string, bool) error { return nil }
func detenerOtrasCopias()                   {}
