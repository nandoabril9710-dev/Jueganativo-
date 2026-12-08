package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Menú de cuentas en el celular: antes de abrir la transmisión, la app pregunta qué cuentas
// hay para el juego, el jugador elige (o agrega una) y la PC guarda la elección; luego
// -iniciar la toma y entra solo, sin mostrar nada en la pantalla de la PC.
//
// Todo va cifrado y autenticado con la clave de vinculación (AES-GCM): nadie más en la red
// puede ver las contraseñas ni elegir cuentas. Las contraseñas solo se guardan en la PC (DPAPI).

const (
	contextoCuentas  = "jueganativo-cuentas-v1"
	vigenciaPedido   = 5 * time.Minute // tolerancia del reloj del celular
	vigenciaEleccion = 5 * time.Minute // tiempo para que Sunshine ejecute -iniciar
)

type pedidoCuentas struct {
	Accion  string `json:"accion"` // listar, elegir, agregar, quitar
	App     string `json:"app"`    // nombre de la app en Sunshine (p. ej. "Digimon Masters")
	Perfil  string `json:"perfil,omitempty"`
	Tipo    string `json:"tipo,omitempty"` // elegir: "perfil" o "nuevo"
	Usuario string `json:"usuario,omitempty"`
	Clave   string `json:"clave,omitempty"`
	TS      int64  `json:"ts"` // unix ms
}

type respuestaCuentas struct {
	OK       bool     `json:"ok"`
	Error    string   `json:"error,omitempty"`
	Login    bool     `json:"login"`   // el juego pide ID y contraseña: mostrar el menú
	Abierto  bool     `json:"abierto"` // el juego ya está abierto: se retoma sin menú
	Juego    string   `json:"juego,omitempty"`
	Perfiles []string `json:"perfiles"`
}

// eleccionCelular es lo que eligió el jugador en el celular, a la espera de -iniciar.
type eleccionCelular struct {
	Tipo   string `json:"tipo"` // "perfil" o "nuevo"
	Perfil string `json:"perfil,omitempty"`
	hasta  time.Time
}

var (
	muElecciones sync.Mutex
	elecciones   = map[string]eleccionCelular{}

	// juegoAbierto lo define la parte de Windows; en otros sistemas nunca hay juego abierto.
	juegoAbierto = func(Receta) bool { return false }
)

func claveCuentas(vinculo []byte) []byte {
	h := sha256.New()
	h.Write([]byte(contextoCuentas))
	h.Write(vinculo)
	return h.Sum(nil)
}

// sellar cifra datos: base64(nonce || AES-GCM).
func sellar(clave, datos []byte) (string, error) {
	b, err := aes.NewCipher(clave)
	if err != nil {
		return "", err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(g.Seal(nonce, nonce, datos, nil)), nil
}

func abrirSellado(clave []byte, texto string) ([]byte, error) {
	crudo, err := base64.StdEncoding.DecodeString(strings.TrimSpace(texto))
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(clave)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	if len(crudo) < g.NonceSize()+g.Overhead() {
		return nil, errors.New("mensaje corto")
	}
	return g.Open(nil, crudo[:g.NonceSize()], crudo[g.NonceSize():], nil)
}

// recetaDeApp busca el juego por el nombre de la app de Sunshine.
func recetaDeApp(app string) (Receta, bool) {
	app = strings.TrimSpace(app)
	for _, r := range cargarRecetas() {
		if strings.EqualFold(r.Titulo, app) || strings.EqualFold(r.Nombre, app) ||
			strings.EqualFold(r.Nombre, nombreCorto(app, "")) {
			return r, true
		}
	}
	return Receta{}, false
}

// atenderCuentas procesa un pedido ya descifrado.
func atenderCuentas(p pedidoCuentas) respuestaCuentas {
	r, ok := recetaDeApp(p.App)
	if !ok || !r.Login {
		return respuestaCuentas{OK: true, Perfiles: []string{}} // no pide cuenta: iniciar directo
	}
	resp := respuestaCuentas{OK: true, Login: true, Juego: r.Nombre}
	switch p.Accion {
	case "listar":
	case "elegir":
		switch p.Tipo {
		case "perfil":
			if !existePerfil(r.Nombre, p.Perfil) {
				return respuestaCuentas{Error: "esa cuenta ya no existe"}
			}
			guardarEleccion(r.Nombre, eleccionCelular{Tipo: "perfil", Perfil: p.Perfil})
			log.Printf("cuentas: el celular eligió %q para %s", p.Perfil, r.Nombre)
		case "nuevo":
			guardarEleccion(r.Nombre, eleccionCelular{Tipo: "nuevo"})
			log.Printf("cuentas: el celular eligió nuevo jugador para %s", r.Nombre)
		default:
			return respuestaCuentas{Error: "elección inválida"}
		}
	case "agregar":
		nombre := strings.TrimSpace(p.Perfil)
		usuario := strings.TrimSpace(p.Usuario)
		if nombre == "" {
			nombre = usuario
		}
		if usuario == "" || p.Clave == "" {
			return respuestaCuentas{Error: "falta el ID o la contraseña"}
		}
		perfil, err := guardarPerfil(r.Nombre, nombre, usuario, p.Clave)
		if err != nil {
			return respuestaCuentas{Error: "no se pudo guardar la cuenta: " + err.Error()}
		}
		guardarEleccion(r.Nombre, eleccionCelular{Tipo: "perfil", Perfil: perfil.Nombre})
		log.Printf("cuentas: el celular agregó y eligió %q para %s", perfil.Nombre, r.Nombre)
	case "quitar":
		if err := borrarPerfil(r.Nombre, p.Perfil); err != nil {
			return respuestaCuentas{Error: "no se pudo quitar: " + err.Error()}
		}
		log.Printf("cuentas: el celular quitó %q de %s", p.Perfil, r.Nombre)
	default:
		return respuestaCuentas{Error: "acción desconocida"}
	}
	resp.Abierto = juegoAbierto(r)
	resp.Perfiles = []string{}
	for _, pf := range perfilesDe(r.Nombre) {
		resp.Perfiles = append(resp.Perfiles, pf.Nombre)
	}
	return resp
}

func existePerfil(juego, nombre string) bool {
	for _, p := range perfilesDe(juego) {
		if strings.EqualFold(p.Nombre, nombre) {
			return true
		}
	}
	return false
}

func guardarEleccion(juego string, e eleccionCelular) {
	e.hasta = time.Now().Add(vigenciaEleccion)
	muElecciones.Lock()
	elecciones[strings.ToLower(juego)] = e
	muElecciones.Unlock()
}

// tomarEleccion devuelve (y borra) la elección vigente del celular para el juego.
func tomarEleccion(juego string) (eleccionCelular, bool) {
	muElecciones.Lock()
	defer muElecciones.Unlock()
	k := strings.ToLower(juego)
	e, ok := elecciones[k]
	delete(elecciones, k)
	if !ok || time.Now().After(e.hasta) {
		return eleccionCelular{}, false
	}
	return e, true
}

// registrarCuentas agrega al servidor de estado:
//
//	POST /cuentas    (celular, cifrado con la clave de vinculación)
//	GET  /eleccion   (solo desde esta PC: lo usa -iniciar)
func registrarCuentas(mux *http.ServeMux, vinculo []byte) {
	clave := claveCuentas(vinculo)
	mux.HandleFunc("/cuentas", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "no permitido", http.StatusMethodNotAllowed)
			return
		}
		cuerpo, err := io.ReadAll(io.LimitReader(r.Body, 16*1024))
		if err != nil {
			http.Error(w, "mal pedido", http.StatusBadRequest)
			return
		}
		plano, err := abrirSellado(clave, string(cuerpo))
		if err != nil {
			http.Error(w, "no autorizado", http.StatusForbidden)
			return
		}
		var p pedidoCuentas
		if json.Unmarshal(plano, &p) != nil {
			http.Error(w, "mal pedido", http.StatusBadRequest)
			return
		}
		if d := time.Since(time.UnixMilli(p.TS)); d > vigenciaPedido || d < -vigenciaPedido {
			http.Error(w, "pedido vencido (revisa la hora del celular)", http.StatusForbidden)
			return
		}
		datos, _ := json.Marshal(atenderCuentas(p))
		sellado, err := sellar(clave, datos)
		if err != nil {
			http.Error(w, "error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, sellado)
	})
	mux.HandleFunc("/eleccion", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			http.Error(w, "no permitido", http.StatusForbidden)
			return
		}
		e, ok := tomarEleccion(r.URL.Query().Get("juego"))
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(e)
	})
}

// pedirEleccion lo usa -iniciar para saber qué eligió el jugador en el celular.
func pedirEleccion(juego string) (eleccionCelular, bool) {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://127.0.0.1:47912/eleccion?juego=" + url.QueryEscape(juego))
	if err != nil {
		return eleccionCelular{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return eleccionCelular{}, false
	}
	var e eleccionCelular
	if json.NewDecoder(resp.Body).Decode(&e) != nil || (e.Tipo != "perfil" && e.Tipo != "nuevo") {
		return eleccionCelular{}, false
	}
	return e, true
}
