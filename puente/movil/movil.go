// Package movil es la cara del puente para Android (gomobile bind).
package movil

import (
	"context"
	"sync"
	"time"

	"github.com/nandoabril9710-dev/jueganativo/puente/tunel"
)

// Registro recibe mensajes de diagnóstico (se implementa en Java/Kotlin).
type Registro interface {
	Mensaje(texto string)
}

var (
	mu     sync.Mutex
	actual *tunel.Celular
)

// Iniciar abre el túnel directo y espera hasta que esté listo (o hasta segundosMax).
// Después Moonlight debe conectarse a 127.0.0.1.
func Iniciar(urlSenal, sala string, segundosMax int, reg Registro) error {
	Detener()
	log := func(string) {}
	if reg != nil {
		log = reg.Mensaje
	}
	c := tunel.IniciarCelular(context.Background(), tunel.Opciones{
		URLSenal:       urlSenal,
		Sala:           sala,
		TiempoConexion: time.Duration(segundosMax) * time.Second,
		Log:            log,
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(segundosMax+5)*time.Second)
	defer cancel()
	if err := c.Esperar(ctx); err != nil {
		c.Cerrar()
		return err
	}
	mu.Lock()
	actual = c
	mu.Unlock()
	return nil
}

// Activo dice si el túnel sigue funcionando.
func Activo() bool {
	mu.Lock()
	defer mu.Unlock()
	return actual != nil && actual.Activo()
}

// Detener cierra el túnel.
func Detener() {
	mu.Lock()
	c := actual
	actual = nil
	mu.Unlock()
	if c != nil {
		c.Cerrar()
	}
}
