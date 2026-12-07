package tunel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"sync/atomic"
	"time"
)

const alpn = "jueganativo-puente"

// Trama UDP: [0x01][dirección][puerto 2][contador 8][datos cifrados + 16 de etiqueta]
const cabeceraUDP = 1 + 1 + 2 + 8

type sellador struct {
	aead     cipher.AEAD
	miDir    byte
	contador atomic.Uint64
}

func nuevoSellador(clave []byte, miDir byte) (*sellador, error) {
	bloque, err := aes.NewCipher(clave)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}
	return &sellador{aead: aead, miDir: miDir}, nil
}

func nonce(dir byte, ctr uint64) []byte {
	n := make([]byte, 12)
	n[0] = dir
	binary.BigEndian.PutUint64(n[4:], ctr)
	return n
}

func (s *sellador) sellar(puerto uint16, datos []byte) []byte {
	ctr := s.contador.Add(1)
	t := make([]byte, cabeceraUDP, cabeceraUDP+len(datos)+s.aead.Overhead())
	t[0] = tipoUDP
	t[1] = s.miDir
	binary.BigEndian.PutUint16(t[2:], puerto)
	binary.BigEndian.PutUint64(t[4:], ctr)
	return s.aead.Seal(t, nonce(s.miDir, ctr), datos, t[:cabeceraUDP])
}

func (s *sellador) abrir(t []byte) (uint16, []byte, error) {
	if len(t) < cabeceraUDP+s.aead.Overhead() || t[0] != tipoUDP || t[1] == s.miDir {
		return 0, nil, errTrama
	}
	puerto := binary.BigEndian.Uint16(t[2:])
	ctr := binary.BigEndian.Uint64(t[4:])
	datos, err := s.aead.Open(nil, nonce(t[1], ctr), t[cabeceraUDP:], t[:cabeceraUDP])
	if err != nil {
		return 0, nil, err
	}
	return puerto, datos, nil
}

// --- certificados: la PC genera uno y anuncia su huella; el celular solo acepta esa ---

func certificadoTemporal() (tls.Certificate, string, error) {
	clave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	plantilla := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		DNSNames:     []string{"jueganativo"},
	}
	der, err := x509.CreateCertificate(rand.Reader, plantilla, plantilla, &clave.PublicKey, clave)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	suma := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: clave}, hex.EncodeToString(suma[:]), nil
}

func tlsServidor(cert tls.Certificate) *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{alpn}, MinVersion: tls.VersionTLS13}
}

func tlsCliente(huellaEsperada string) *tls.Config {
	return &tls.Config{
		NextProtos:         []string{alpn},
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // se reemplaza por la comprobación de huella de abajo
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("la PC no presentó certificado")
			}
			suma := sha256.Sum256(raw[0])
			if hex.EncodeToString(suma[:]) != huellaEsperada {
				return errors.New("el certificado de la PC no coincide")
			}
			return nil
		},
	}
}

// firmar prueba que quien envía las credenciales conoce la clave de vinculación.
// Así nadie más puede conectarse a tu PC aunque adivine la sala, y el punto de
// encuentro no puede cambiar la huella del certificado (evita intermediarios).
func firmar(clave []byte, rol, ufrag, pwd, huella string) string {
	m := hmac.New(sha256.New, clave)
	m.Write([]byte("jueganativo-v1|" + rol + "|" + ufrag + "|" + pwd + "|" + huella))
	return hex.EncodeToString(m.Sum(nil))
}

func verificar(clave []byte, rol, ufrag, pwd, huella, mac string) bool {
	esperado := firmar(clave, rol, ufrag, pwd, huella)
	return hmac.Equal([]byte(esperado), []byte(mac))
}

// mezclarClave combina el secreto de TLS con la clave de vinculación.
func mezclarClave(tlsSecreto, clave []byte) []byte {
	m := hmac.New(sha256.New, clave)
	m.Write([]byte("jueganativo-udp"))
	m.Write(tlsSecreto)
	return m.Sum(nil)
}
