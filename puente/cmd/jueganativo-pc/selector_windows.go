//go:build windows

package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Menú de perfiles: ventana con botones grandes, cómoda de tocar desde el celular.
const guionSelector = `
[Console]::OutputEncoding = [Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$juego = $env:JN_JUEGO
$perfiles = @()
if ($env:JN_PERFILES) { $perfiles = @($env:JN_PERFILES -split [char]10) }

function NuevaVentana($titulo) {
  $f = New-Object Windows.Forms.Form
  $f.Text = "Jueganativo"
  $f.TopMost = $true
  $f.StartPosition = "CenterScreen"
  $f.FormBorderStyle = "FixedDialog"
  $f.MaximizeBox = $false; $f.MinimizeBox = $false
  $f.BackColor = [Drawing.Color]::FromArgb(15,17,21)
  $f.ForeColor = [Drawing.Color]::White
  $f.Font = New-Object Drawing.Font("Segoe UI", 13)
  $f.AutoSize = $true; $f.AutoSizeMode = "GrowAndShrink"
  $f.Padding = New-Object Windows.Forms.Padding(24)
  $f.Tag = "cancelar"
  $p = New-Object Windows.Forms.FlowLayoutPanel
  $p.FlowDirection = "TopDown"; $p.AutoSize = $true; $p.WrapContents = $false
  $f.Controls.Add($p)
  $t = New-Object Windows.Forms.Label
  $t.Text = $titulo; $t.AutoSize = $true
  $t.Font = New-Object Drawing.Font("Segoe UI Semibold", 15)
  $t.Margin = New-Object Windows.Forms.Padding(0,0,0,14)
  $p.Controls.Add($t)
  $f.Add_Shown({ $this.Activate() })
  return @($f, $p)
}

function Boton($panel, $texto, $valor, $r, $g, $b) {
  $x = New-Object Windows.Forms.Button
  $x.Text = $texto; $x.Width = 440; $x.Height = 62
  $x.FlatStyle = "Flat"; $x.FlatAppearance.BorderSize = 0
  $x.BackColor = [Drawing.Color]::FromArgb($r,$g,$b)
  $x.ForeColor = [Drawing.Color]::White
  $x.Margin = New-Object Windows.Forms.Padding(0,5,0,5)
  $x.Tag = $valor
  $x.Add_Click({ $this.FindForm().Tag = $this.Tag; $this.FindForm().Close() })
  $panel.Controls.Add($x)
}

$v = NuevaVentana ("¿Con qué perfil juegas " + $juego + "?")
$f = $v[0]; $p = $v[1]
for ($i = 0; $i -lt $perfiles.Count; $i++) {
  if ($perfiles[$i]) { Boton $p $perfiles[$i] ("perfil:" + $i) 37 99 160 }
}
Boton $p "Nuevo jugador (entrar a mano)" "nuevo" 60 66 80
Boton $p "+ Agregar perfil" "agregar" 40 44 54
if ($perfiles.Count -gt 0) { Boton $p "Quitar un perfil" "quitar" 40 44 54 }
Boton $p "Cancelar" "cancelar" 28 30 36
[void]$f.ShowDialog()
$r = [string]$f.Tag

if ($r -eq "agregar") {
  $v = NuevaVentana "Nuevo perfil"
  $g = $v[0]; $q = $v[1]
  $campos = @{}
  foreach ($c in @(@("nombre","Nombre del perfil (ej. Principal)"), @("usuario","Usuario"), @("clave","Contraseña"))) {
    $l = New-Object Windows.Forms.Label; $l.Text = $c[1]; $l.AutoSize = $true
    $q.Controls.Add($l)
    $tb = New-Object Windows.Forms.TextBox; $tb.Width = 440
    $tb.Margin = New-Object Windows.Forms.Padding(0,2,0,12)
    if ($c[0] -eq "clave") { $tb.UseSystemPasswordChar = $true }
    $q.Controls.Add($tb); $campos[$c[0]] = $tb
  }
  $n = New-Object Windows.Forms.Label
  $n.Text = "La contraseña se guarda cifrada y solo se usa en esta PC."
  $n.AutoSize = $true; $n.ForeColor = [Drawing.Color]::FromArgb(154,163,178)
  $n.Font = New-Object Drawing.Font("Segoe UI", 10)
  $q.Controls.Add($n)
  Boton $q "Guardar y jugar" "ok" 37 99 160
  Boton $q "Cancelar" "cancelar" 28 30 36
  [void]$g.ShowDialog()
  if ([string]$g.Tag -eq "ok" -and $campos["usuario"].Text -and $campos["clave"].Text) {
    $nombre = $campos["nombre"].Text; if (-not $nombre) { $nombre = $campos["usuario"].Text }
    $tab = [string][char]9
    Write-Output ("agregar" + $tab + $nombre + $tab + $campos["usuario"].Text + $tab + $campos["clave"].Text)
  } else { Write-Output "cancelar" }
}
elseif ($r -eq "quitar") {
  $v = NuevaVentana "¿Qué perfil quitas?"
  $g = $v[0]; $q = $v[1]
  for ($i = 0; $i -lt $perfiles.Count; $i++) {
    if ($perfiles[$i]) { Boton $q $perfiles[$i] ("quitar:" + $i) 120 40 40 }
  }
  Boton $q "Cancelar" "cancelar" 28 30 36
  [void]$g.ShowDialog()
  Write-Output ([string]$g.Tag)
}
else { Write-Output $r }
`

type eleccion struct {
	tipo    string // "perfil", "nuevo", "agregar", "quitar", "cancelar"
	indice  int
	nombre  string
	usuario string
	clave   string
}

func codificarGuion(g string) string {
	u := utf16.Encode([]rune(g))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i] = byte(c)
		b[2*i+1] = byte(c >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func mostrarSelector(tituloJuego string, perfiles []Perfil) eleccion {
	var nombres []string
	for _, p := range perfiles {
		nombres = append(nombres, strings.ReplaceAll(p.Nombre, "\n", " "))
	}
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-STA",
		"-WindowStyle", "Hidden", "-EncodedCommand", codificarGuion(guionSelector))
	cmd.Env = append(os.Environ(), "JN_JUEGO="+tituloJuego, "JN_PERFILES="+strings.Join(nombres, "\n"))
	ocultarVentana(cmd)
	salida, err := cmd.Output()
	if err != nil {
		return eleccion{tipo: "cancelar"}
	}
	linea := strings.TrimRight(strings.TrimSpace(string(salida)), "\r\n")
	if i := strings.LastIndex(linea, "\n"); i >= 0 {
		linea = strings.TrimSpace(linea[i+1:])
	}
	switch {
	case strings.HasPrefix(linea, "perfil:"), strings.HasPrefix(linea, "quitar:"):
		partes := strings.SplitN(linea, ":", 2)
		n, err := strconv.Atoi(partes[1])
		if err != nil || n < 0 || n >= len(perfiles) {
			return eleccion{tipo: "cancelar"}
		}
		return eleccion{tipo: partes[0], indice: n}
	case strings.HasPrefix(linea, "agregar\t"):
		c := strings.SplitN(linea, "\t", 4)
		if len(c) == 4 {
			return eleccion{tipo: "agregar", nombre: c[1], usuario: c[2], clave: c[3]}
		}
	case linea == "nuevo":
		return eleccion{tipo: "nuevo"}
	}
	return eleccion{tipo: "cancelar"}
}

// --- escribir en el launcher ---

func tecla(vk uint16, arriba bool) entradaW {
	e := entradaW{tipo: 1}
	e.datos[0], e.datos[1] = byte(vk), byte(vk>>8)
	if arriba {
		e.datos[4] = 0x2
	}
	return e
}

func caracter(c uint16, arriba bool) entradaW {
	e := entradaW{tipo: 1}
	e.datos[2], e.datos[3] = byte(c), byte(c>>8) // wScan
	e.datos[4] = 0x4                             // KEYEVENTF_UNICODE
	if arriba {
		e.datos[4] |= 0x2
	}
	return e
}

func escribirTexto(texto string) {
	for _, c := range utf16.Encode([]rune(texto)) {
		enviar(caracter(c, false), caracter(c, true))
	}
}

func vaciarCampo() {
	enviar(tecla(0x11, false), tecla(0x41, false), tecla(0x41, true), tecla(0x11, true)) // Ctrl+A
	enviar(tecla(0x2E, false), tecla(0x2E, true))                                        // Supr
}

func pulsarEnter() { enviar(tecla(0x0D, false), tecla(0x0D, true)) }

// --- teclado "físico" por códigos de escaneo: los juegos lo leen igual que un teclado real ---

var (
	pVkKeyScanW     = user32.NewProc("VkKeyScanW")
	pMapVirtualKeyW = user32.NewProc("MapVirtualKeyW")
)

func teclaScan(scan uint16, extendida, arriba bool) entradaW {
	e := entradaW{tipo: 1}
	e.datos[2], e.datos[3] = byte(scan), byte(scan>>8)
	fl := byte(0x8) // KEYEVENTF_SCANCODE
	if extendida {
		fl |= 0x1
	}
	if arriba {
		fl |= 0x2
	}
	e.datos[4] = fl
	return e
}

func pulsarScan(scan uint16, extendida bool) {
	enviar(teclaScan(scan, extendida, false))
	time.Sleep(15 * time.Millisecond)
	enviar(teclaScan(scan, extendida, true))
	time.Sleep(15 * time.Millisecond)
}

// escribirComoTeclado escribe texto pulsando teclas reales (con Mayús cuando hace falta).
func escribirComoTeclado(texto string) {
	for _, ch := range texto {
		if ch < 0x10000 {
			r, _, _ := pVkKeyScanW.Call(uintptr(ch))
			v := int16(r)
			if v != -1 {
				vk := uintptr(v & 0xFF)
				mods := (v >> 8) & 0xFF
				scan, _, _ := pMapVirtualKeyW.Call(vk, 0) // MAPVK_VK_TO_VSC
				if scan != 0 {
					if mods&1 != 0 {
						enviar(teclaScan(0x2A, false, false)) // Mayús izquierda
					}
					pulsarScan(uint16(scan), false)
					if mods&1 != 0 {
						enviar(teclaScan(0x2A, false, true))
					}
					continue
				}
			}
		}
		for _, u := range utf16.Encode([]rune{ch}) {
			enviar(caracter(u, false), caracter(u, true))
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// vaciarCampoJuego borra lo que haya en la casilla (Fin + retroceso varias veces).
func vaciarCampoJuego() {
	pulsarScan(0x4F, true) // Fin
	for i := 0; i < 40; i++ {
		enviar(teclaScan(0x0E, false, false), teclaScan(0x0E, false, true)) // Retroceso
	}
	time.Sleep(50 * time.Millisecond)
}
