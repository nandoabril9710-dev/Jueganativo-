package tunel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

type mensaje struct {
	Tipo      string `json:"tipo"` // "credenciales" | "candidato"
	Ufrag     string `json:"ufrag,omitempty"`
	Pwd       string `json:"pwd,omitempty"`
	Huella    string `json:"huella,omitempty"` // huella SHA-256 del certificado de la PC
	Candidato string `json:"candidato,omitempty"`
	Mac       string `json:"mac,omitempty"`   // HMAC con la clave de vinculación
	Rol       string `json:"rol,omitempty"`   // quién firma ("pc" o "cel")
	Sala      string `json:"sala,omitempty"`  // solo en la vinculación
	ClaveB64  string `json:"clave,omitempty"` // solo en la vinculación
}

type senalCliente struct {
	ws       *websocket.Conn
	mu       sync.Mutex
	entrante chan mensaje
}

func conectarSenal(ctx context.Context, base, sala, rol string) (*senalCliente, error) {
	u := strings.TrimRight(base, "/") + "/sala/" + url.PathEscape(sala) + "?rol=" + rol
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, u, nil)
	if err != nil {
		return nil, fmt.Errorf("no se pudo contactar el punto de encuentro: %w", err)
	}
	s := &senalCliente{ws: ws, entrante: make(chan mensaje, 64)}
	go func() {
		defer close(s.entrante)
		for {
			_, datos, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var m mensaje
			if json.Unmarshal(datos, &m) == nil {
				s.entrante <- m
			}
		}
	}()
	return s, nil
}

func (s *senalCliente) enviar(m mensaje) error {
	datos, _ := json.Marshal(m)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ws.WriteMessage(websocket.TextMessage, datos)
}

func (s *senalCliente) cerrar() { _ = s.ws.Close() }
