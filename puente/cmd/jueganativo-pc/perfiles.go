package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Perfil de jugador: la contraseña se guarda cifrada con la protección de Windows (DPAPI),
// que solo puede descifrar el mismo usuario de Windows en esta misma PC.
type Perfil struct {
	Juego        string `json:"juego"`
	Nombre       string `json:"nombre"`
	Usuario      string `json:"usuario"`
	ClaveCifrada string `json:"clave_cifrada"`
}

func rutaPerfiles() string { return filepath.Join(carpeta(), "perfiles.json") }

func cargarPerfiles() []Perfil {
	var ps []Perfil
	if datos, err := os.ReadFile(rutaPerfiles()); err == nil {
		_ = json.Unmarshal(datos, &ps)
	}
	return ps
}

func perfilesDe(juego string) []Perfil {
	var res []Perfil
	for _, p := range cargarPerfiles() {
		if strings.EqualFold(p.Juego, juego) {
			res = append(res, p)
		}
	}
	return res
}

func guardarPerfil(juego, nombre, usuario, clave string) (Perfil, error) {
	cifrada, err := proteger([]byte(clave))
	if err != nil {
		return Perfil{}, err
	}
	nuevo := Perfil{Juego: juego, Nombre: nombre, Usuario: usuario,
		ClaveCifrada: base64.StdEncoding.EncodeToString(cifrada)}
	todos := cargarPerfiles()
	reemplazado := false
	for i := range todos {
		if strings.EqualFold(todos[i].Juego, juego) && strings.EqualFold(todos[i].Nombre, nombre) {
			todos[i] = nuevo
			reemplazado = true
		}
	}
	if !reemplazado {
		todos = append(todos, nuevo)
	}
	datos, _ := json.MarshalIndent(todos, "", "  ")
	return nuevo, os.WriteFile(rutaPerfiles(), datos, 0o600)
}

func borrarPerfil(juego, nombre string) error {
	var quedan []Perfil
	for _, p := range cargarPerfiles() {
		if !(strings.EqualFold(p.Juego, juego) && strings.EqualFold(p.Nombre, nombre)) {
			quedan = append(quedan, p)
		}
	}
	datos, _ := json.MarshalIndent(quedan, "", "  ")
	return os.WriteFile(rutaPerfiles(), datos, 0o600)
}

func (p Perfil) clave() (string, error) {
	cifrada, err := base64.StdEncoding.DecodeString(p.ClaveCifrada)
	if err != nil {
		return "", err
	}
	plano, err := desproteger(cifrada)
	return string(plano), err
}
