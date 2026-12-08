//go:build !windows

package main

import "fmt"

func grabarReceta()                     { fmt.Println("solo disponible en Windows") }
func iniciarJuego(string)               { fmt.Println("solo disponible en Windows") }
func copiarAlPortapapeles(string) error { return nil }
func preguntar(string) string           { return "cancelar" }

func cerrarJuego(string)              { fmt.Println("solo disponible en Windows") }
func configurarSunshine(string)       { fmt.Println("solo disponible en Windows") }
func pedirAdministrador(string) error { return nil }

func proteger(b []byte) ([]byte, error)    { return b, nil }
func desproteger(b []byte) ([]byte, error) { return b, nil }
