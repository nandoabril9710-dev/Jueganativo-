// puente-pc: corre en la PC junto a Sunshine y acepta la conexión directa del celular.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"

	"github.com/nandoabril9710-dev/jueganativo/puente/tunel"
)

func main() {
	senalURL := flag.String("senal", "", "URL del punto de encuentro (wss://…)")
	sala := flag.String("sala", "", "código secreto compartido con el celular")
	flag.Parse()
	if *senalURL == "" || *sala == "" {
		log.Fatal("uso: puente-pc -senal wss://… -sala CODIGO")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	err := tunel.EjecutarPC(ctx, tunel.Opciones{
		URLSenal: *senalURL,
		Sala:     *sala,
		Log:      func(s string) { log.Println(s) },
	})
	if err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
