package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func prepararCarpeta(t *testing.T) {
	t.Helper()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	recetas := []Receta{{
		Nombre: "Digimon-Masters", Lanzador: `C:\L\launcher.exe`, Juego: `C:\L\juego.exe`,
		Login: true, Titulo: "Digimon Masters",
	}}
	datos, _ := json.Marshal(recetas)
	if err := os.WriteFile(filepath.Join(carpeta(), "recetas.json"), datos, 0o600); err != nil {
		t.Fatal(err)
	}
	muElecciones.Lock()
	elecciones = map[string]eleccionCelular{}
	muElecciones.Unlock()
}

func pedir(t *testing.T, srv *httptest.Server, clave []byte, p pedidoCuentas) (int, respuestaCuentas) {
	t.Helper()
	plano, _ := json.Marshal(p)
	sellado, err := sellar(claveCuentas(clave), plano)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/cuentas", "text/plain", bytes.NewBufferString(sellado))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, respuestaCuentas{}
	}
	abierto, err := abrirSellado(claveCuentas(clave), string(cuerpo))
	if err != nil {
		t.Fatalf("respuesta no descifrable: %v", err)
	}
	var r respuestaCuentas
	if err := json.Unmarshal(abierto, &r); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, r
}

func TestCuentasDesdeCelular(t *testing.T) {
	prepararCarpeta(t)
	clave := bytes.Repeat([]byte{7}, 32)
	mux := http.NewServeMux()
	registrarCuentas(mux, clave)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ahora := time.Now().UnixMilli()

	// Clave equivocada: rechazado
	if code, _ := pedir(t, srv, bytes.Repeat([]byte{8}, 32), pedidoCuentas{Accion: "listar", App: "Digimon Masters", TS: ahora}); code != http.StatusForbidden {
		t.Fatalf("clave equivocada: código %d", code)
	}
	// Pedido viejo (repetido): rechazado
	if code, _ := pedir(t, srv, clave, pedidoCuentas{Accion: "listar", App: "Digimon Masters", TS: ahora - int64(time.Hour/time.Millisecond)}); code != http.StatusForbidden {
		t.Fatalf("pedido vencido: código %d", code)
	}
	// Juego sin cuenta: iniciar directo
	if _, r := pedir(t, srv, clave, pedidoCuentas{Accion: "listar", App: "Steam Big Picture", TS: ahora}); !r.OK || r.Login {
		t.Fatalf("app sin login: %+v", r)
	}
	// Listar: pide cuenta, todavía sin perfiles
	_, r := pedir(t, srv, clave, pedidoCuentas{Accion: "listar", App: "Digimon Masters", TS: ahora})
	if !r.OK || !r.Login || len(r.Perfiles) != 0 || r.Juego != "Digimon-Masters" {
		t.Fatalf("listar: %+v", r)
	}
	// Agregar: queda guardada (cifrada) y elegida
	_, r = pedir(t, srv, clave, pedidoCuentas{Accion: "agregar", App: "Digimon Masters", Perfil: "Nando", Usuario: "nando123", Clave: "secreta", TS: ahora})
	if !r.OK || len(r.Perfiles) != 1 || r.Perfiles[0] != "Nando" {
		t.Fatalf("agregar: %+v", r)
	}
	ps := perfilesDe("Digimon-Masters")
	if len(ps) != 1 || ps[0].Usuario != "nando123" {
		t.Fatalf("perfil guardado: %+v", ps)
	}
	if bytes.Contains([]byte(ps[0].ClaveCifrada), []byte("secreta")) {
		t.Fatal("la contraseña quedó sin cifrar")
	}
	if c, err := ps[0].clave(); err != nil || c != "secreta" {
		t.Fatalf("contraseña descifrada: %q %v", c, err)
	}
	e, ok := tomarEleccion("Digimon-Masters")
	if !ok || e.Tipo != "perfil" || e.Perfil != "Nando" {
		t.Fatalf("elección tras agregar: %+v %v", e, ok)
	}
	if _, ok := tomarEleccion("Digimon-Masters"); ok {
		t.Fatal("la elección debe usarse una sola vez")
	}
	// Elegir una cuenta que no existe: error
	if _, r = pedir(t, srv, clave, pedidoCuentas{Accion: "elegir", App: "Digimon Masters", Tipo: "perfil", Perfil: "Otro", TS: ahora}); r.OK {
		t.Fatalf("elegir inexistente: %+v", r)
	}
	// Nuevo jugador
	if _, r = pedir(t, srv, clave, pedidoCuentas{Accion: "elegir", App: "Digimon Masters", Tipo: "nuevo", TS: ahora}); !r.OK {
		t.Fatalf("elegir nuevo: %+v", r)
	}
	if e, ok := tomarEleccion("digimon-masters"); !ok || e.Tipo != "nuevo" {
		t.Fatalf("elección nuevo: %+v %v", e, ok)
	}
	// Quitar
	if _, r = pedir(t, srv, clave, pedidoCuentas{Accion: "quitar", App: "Digimon Masters", Perfil: "Nando", TS: ahora}); !r.OK || len(r.Perfiles) != 0 {
		t.Fatalf("quitar: %+v", r)
	}
}

// Mensaje cifrado por el mismo código que usa la app de Android (SelectorCuentas.java)
// con la clave de vinculación 32×0x07: la PC debe poder abrirlo.
func TestCompatibleConAndroid(t *testing.T) {
	const deJava = "q+cAYgeabvo3S+xYz9Vp/D/r572VsGShYTH9/v8M0LhpRN1kJUYF7SuMUYyft41oSqoOd4up56d6okSyY3Bj1yJCVONyZJY="
	plano, err := abrirSellado(claveCuentas(bytes.Repeat([]byte{7}, 32)), deJava)
	if err != nil {
		t.Fatalf("no se pudo abrir el mensaje de Java: %v", err)
	}
	if string(plano) != `{"accion":"listar","app":"Digimon Masters"}` {
		t.Fatalf("contenido: %s", plano)
	}
}

func TestEleccionSoloDesdeLaPC(t *testing.T) {
	prepararCarpeta(t)
	mux := http.NewServeMux()
	registrarCuentas(mux, bytes.Repeat([]byte{7}, 32))
	guardarEleccion("Digimon-Masters", eleccionCelular{Tipo: "nuevo"})
	req := httptest.NewRequest(http.MethodGet, "/eleccion?juego=Digimon-Masters", nil)
	req.RemoteAddr = "192.168.1.50:5000"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("desde la red: código %d", w.Code)
	}
	req.RemoteAddr = "127.0.0.1:5000"
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("desde la PC: código %d", w.Code)
	}
}
