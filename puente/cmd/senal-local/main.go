// senal-local: punto de encuentro para pruebas o para alojarlo en cualquier servidor.
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/nandoabril9710-dev/jueganativo/puente/senal"
)

func main() {
	dir := flag.String("dir", ":8080", "dirección de escucha")
	flag.Parse()
	http.Handle("/sala/", senal.NuevoCentro())
	log.Printf("punto de encuentro en %s", *dir)
	log.Fatal(http.ListenAndServe(*dir, nil))
}
