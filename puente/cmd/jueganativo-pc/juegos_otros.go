//go:build !windows

package main

import "fmt"

func grabarReceta()                     { fmt.Println("solo disponible en Windows") }
func iniciarJuego(string)               { fmt.Println("solo disponible en Windows") }
func copiarAlPortapapeles(string) error { return nil }
func preguntar(string) string           { return "cancelar" }
