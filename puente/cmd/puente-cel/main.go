// puente-cel: el lado del celular, para probar desde una computadora.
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
	sala := flag.String("sala", "", "código secreto compartido con la PC")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	c := tunel.IniciarCelular(ctx, tunel.Opciones{
		URLSenal: *senalURL,
		Sala:     *sala,
		Log:      func(s string) { log.Println(s) },
	})
	if err := c.Esperar(ctx); err != nil {
		log.Fatal(err)
	}
	log.Println("Conecta Moonlight a 127.0.0.1")
	<-ctx.Done()
	c.Cerrar()
}
