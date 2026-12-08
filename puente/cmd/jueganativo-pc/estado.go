package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Estado del inicio de un juego, para la pantalla de carga del celular.
// El servicio lo sirve en el puerto 47912 (también pasa por el puente directo).
const (
	puertoEstado = 47912
	dirEstado    = "0.0.0.0:47912"
)

type estadoJuego struct {
	Juego   string `json:"juego"`
	Fase    string `json:"fase"` // abriendo, actualizando, sesion, iniciando, cargando, listo, eligiendo, manual, error, inactivo
	Mensaje string `json:"mensaje"`
	Desde   int64  `json:"desde"` // unix ms
}

var (
	muEstado sync.Mutex
	estado   = estadoJuego{Fase: "inactivo"}
)

func estadoVigente() estadoJuego {
	muEstado.Lock()
	defer muEstado.Unlock()
	e := estado
	edad := time.Since(time.UnixMilli(e.Desde))
	switch {
	case e.Fase == "inactivo":
	case e.Fase == "listo" && edad > 2*time.Minute,
		e.Fase == "error" && edad > time.Minute,
		edad > 20*time.Minute:
		e = estadoJuego{Fase: "inactivo"}
	}
	return e
}

// servirEstado corre dentro del servicio.
func servirEstado(vinculo []byte) {
	mux := http.NewServeMux()
	registrarCuentas(mux, vinculo)
	mux.HandleFunc("/estado", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(estadoVigente())
	})
	mux.HandleFunc("/fase", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() || r.Method != http.MethodPost {
			http.Error(w, "no permitido", http.StatusForbidden)
			return
		}
		muEstado.Lock()
		estado = estadoJuego{
			Juego:   r.FormValue("juego"),
			Fase:    r.FormValue("fase"),
			Mensaje: r.FormValue("mensaje"),
			Desde:   time.Now().UnixMilli(),
		}
		muEstado.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{Addr: dirEstado, Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Printf("no se pudo abrir el puerto de estado %d: %v", puertoEstado, err)
	}
}

// avisarFase la usa el proceso que inicia el juego para informar al servicio.
func avisarFase(juego, fase, mensaje string) {
	log.Printf("fase: %s %s", fase, mensaje)
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.PostForm("http://127.0.0.1:47912/fase", url.Values{
		"juego": {juego}, "fase": {fase}, "mensaje": {mensaje},
	})
	if err == nil {
		resp.Body.Close()
	}
}
