package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Receta: cómo se inicia un juego, grabada una vez por el usuario.
type Receta struct {
	Nombre    string  `json:"nombre"`
	Lanzador  string  `json:"lanzador"`   // ruta del launcher
	ClicX     float64 `json:"clic_x"`     // posición del botón Iniciar, en fracción del ancho de la ventana
	ClicY     float64 `json:"clic_y"`     // ... y del alto
	Juego     string  `json:"juego"`      // ruta del ejecutable del juego
	EsperaSeg int     `json:"espera_seg"` // espera tras abrir el launcher antes de hacer clic

	// Inicio de sesión en el launcher (opcional)
	Login    bool    `json:"login,omitempty"`
	UsuarioX float64 `json:"usuario_x,omitempty"`
	UsuarioY float64 `json:"usuario_y,omitempty"`
	ClaveX   float64 `json:"clave_x,omitempty"`
	ClaveY   float64 `json:"clave_y,omitempty"`
	Titulo   string  `json:"titulo,omitempty"` // nombre bonito del juego
}

func rutaRecetas() string { return filepath.Join(carpeta(), "recetas.json") }

func cargarRecetas() []Receta {
	var r []Receta
	if datos, err := os.ReadFile(rutaRecetas()); err == nil {
		_ = json.Unmarshal(datos, &r)
	}
	return r
}

func guardarReceta(nueva Receta) error {
	todas := cargarRecetas()
	reemplazada := false
	for i := range todas {
		if strings.EqualFold(todas[i].Nombre, nueva.Nombre) {
			todas[i] = nueva
			reemplazada = true
		}
	}
	if !reemplazada {
		todas = append(todas, nueva)
	}
	datos, _ := json.MarshalIndent(todas, "", "  ")
	return os.WriteFile(rutaRecetas(), datos, 0o600)
}

func buscarReceta(nombre string) (Receta, error) {
	todas := cargarRecetas()
	if len(todas) == 0 {
		return Receta{}, errors.New("no hay juegos configurados")
	}
	if nombre == "" && len(todas) == 1 {
		return todas[0], nil
	}
	for _, r := range todas {
		if strings.EqualFold(r.Nombre, nombre) {
			return r, nil
		}
	}
	return Receta{}, fmt.Errorf("no hay un juego configurado con el nombre %q", nombre)
}

// nombreCorto convierte un título de ventana en un nombre sencillo para el comando.
func nombreCorto(titulo, ruta string) string {
	base := strings.TrimSpace(titulo)
	if base == "" {
		base = strings.TrimSuffix(filepath.Base(ruta), filepath.Ext(ruta))
	}
	var b strings.Builder
	for _, c := range base {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case c == ' ' || c == '-' || c == '_':
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "juego"
	}
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

func registroRecetas() func() {
	f, err := os.OpenFile(filepath.Join(carpeta(), "inicio-juegos.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return func() {}
	}
	log.SetOutput(f)
	log.Printf("---- %s", time.Now().Format(time.RFC1123))
	return func() { _ = f.Close() }
}

func comandoSunshine(exe, nombre string) string {
	return fmt.Sprintf(`"%s" -iniciar "%s"`, exe, nombre)
}

// quitarRecetasDelLanzador borra recetas anteriores grabadas con el mismo launcher.
func quitarRecetasDelLanzador(lanzador, salvo string) {
	var quedan []Receta
	for _, r := range cargarRecetas() {
		if strings.EqualFold(r.Lanzador, lanzador) && !strings.EqualFold(r.Nombre, salvo) {
			log.Printf("se reemplaza la configuración anterior %q", r.Nombre)
			continue
		}
		quedan = append(quedan, r)
	}
	datos, _ := json.MarshalIndent(quedan, "", "  ")
	_ = os.WriteFile(rutaRecetas(), datos, 0o600)
}
