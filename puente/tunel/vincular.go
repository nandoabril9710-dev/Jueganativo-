package tunel

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// Datos de vinculación que la PC guarda y entrega al celular.
type Vinculo struct {
	Sala  string `json:"sala"`
	Clave string `json:"clave"` // base64
}

func aleatorio(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// NuevoVinculo crea una sala y una clave nuevas y secretas.
func NuevoVinculo() Vinculo {
	return Vinculo{
		Sala:  base64.RawURLEncoding.EncodeToString(aleatorio(18)),
		Clave: base64.StdEncoding.EncodeToString(aleatorio(32)),
	}
}

func (v Vinculo) ClaveBytes() ([]byte, error) { return base64.StdEncoding.DecodeString(v.Clave) }

// CodigoVinculacion devuelve 6 dígitos al azar.
func CodigoVinculacion() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	return fmt.Sprintf("%06d", n.Int64())
}

func salaVinculacion(codigo string) string { return "vinc-" + codigo }

// VincularPC espera a que un celular escriba el código y le entrega el vínculo.
func VincularPC(ctx context.Context, urlSenal, codigo string, v Vinculo) error {
	s, err := conectarSenal(ctx, urlSenal, salaVinculacion(codigo), "pc")
	if err != nil {
		return err
	}
	defer s.cerrar()
	for {
		select {
		case <-ctx.Done():
			return errors.New("se agotó el tiempo para vincular")
		case m, ok := <-s.entrante:
			if !ok {
				return errors.New("se cortó la conexión con el punto de encuentro")
			}
			switch m.Tipo {
			case "hola":
				if err := s.enviar(mensaje{Tipo: "datos", Sala: v.Sala, ClaveB64: v.Clave}); err != nil {
					return err
				}
			case "gracias":
				return nil
			}
		}
	}
}

// VincularCelular usa el código que muestra la PC para obtener el vínculo.
func VincularCelular(ctx context.Context, urlSenal, codigo string) (Vinculo, error) {
	s, err := conectarSenal(ctx, urlSenal, salaVinculacion(codigo), "cel")
	if err != nil {
		return Vinculo{}, err
	}
	defer s.cerrar()
	if err := s.enviar(mensaje{Tipo: "hola"}); err != nil {
		return Vinculo{}, err
	}
	reintento := time.NewTicker(2 * time.Second)
	defer reintento.Stop()
	for {
		select {
		case <-ctx.Done():
			return Vinculo{}, errors.New("la PC no respondió; revisa el código y que el programa esté abierto")
		case <-reintento.C:
			_ = s.enviar(mensaje{Tipo: "hola"})
		case m, ok := <-s.entrante:
			if !ok {
				return Vinculo{}, errors.New("se cortó la conexión con el punto de encuentro")
			}
			if m.Tipo == "datos" && m.Sala != "" && m.ClaveB64 != "" {
				_ = s.enviar(mensaje{Tipo: "gracias"})
				time.Sleep(300 * time.Millisecond) // que llegue el agradecimiento antes de cerrar
				return Vinculo{Sala: m.Sala, Clave: m.ClaveB64}, nil
			}
		}
	}
}
