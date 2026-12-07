// Package senal implementa el "punto de encuentro": solo pasa mensajes cortos
// (credenciales y candidatos de conexión) entre la PC y el celular de una misma sala.
// El juego nunca pasa por aquí. El Worker de Cloudflare implementa el mismo protocolo.
package senal

import (
	"net/http"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

// Protocolo:
//   GET /sala/<id>?rol=pc|cel  (WebSocket)
//   Cada mensaje de texto que envía un rol se reenvía tal cual al otro rol.
//   Si el otro rol aún no está conectado, se guarda y se entrega cuando llegue.

const maxPendientes = 64

type sala struct {
	mu         sync.Mutex
	conexiones map[string]*websocket.Conn
	pendientes map[string][][]byte // mensajes para el rol de la clave
}

type Centro struct {
	mu     sync.Mutex
	salas  map[string]*sala
	subida websocket.Upgrader
}

func NuevoCentro() *Centro {
	return &Centro{
		salas:  map[string]*sala{},
		subida: websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }},
	}
}

func otro(rol string) string {
	if rol == "pc" {
		return "cel"
	}
	return "pc"
}

func (c *Centro) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/sala/")
	rol := r.URL.Query().Get("rol")
	if id == "" || id == r.URL.Path || (rol != "pc" && rol != "cel") {
		http.Error(w, "uso: /sala/<id>?rol=pc|cel", http.StatusBadRequest)
		return
	}
	ws, err := c.subida.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	c.mu.Lock()
	s := c.salas[id]
	if s == nil {
		s = &sala{conexiones: map[string]*websocket.Conn{}, pendientes: map[string][][]byte{}}
		c.salas[id] = s
	}
	c.mu.Unlock()

	s.mu.Lock()
	if vieja := s.conexiones[rol]; vieja != nil {
		_ = vieja.Close()
	}
	s.conexiones[rol] = ws
	for _, m := range s.pendientes[rol] {
		_ = ws.WriteMessage(websocket.TextMessage, m)
	}
	delete(s.pendientes, rol)
	s.mu.Unlock()

	for {
		_, m, err := ws.ReadMessage()
		if err != nil {
			break
		}
		destino := otro(rol)
		s.mu.Lock()
		if d := s.conexiones[destino]; d != nil {
			_ = d.WriteMessage(websocket.TextMessage, m)
		} else if len(s.pendientes[destino]) < maxPendientes {
			s.pendientes[destino] = append(s.pendientes[destino], m)
		}
		s.mu.Unlock()
	}

	s.mu.Lock()
	if s.conexiones[rol] == ws {
		delete(s.conexiones, rol)
	}
	s.mu.Unlock()
	_ = ws.Close()
}
