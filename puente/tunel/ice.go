package tunel

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/pion/ice/v4"
	"github.com/pion/stun/v3"
)

// establecerICE negocia la conexión directa. El celular es el "controlador".
// Devuelve la conexión y la huella del certificado que anunció el otro lado.
func establecerICE(ctx context.Context, o *Opciones, s *senalCliente, controlador bool, huellaLocal string) (*ice.Conn, *ice.Agent, string, error) {
	var urls []*stun.URI
	for _, u := range o.STUN {
		if uri, err := stun.ParseURI(u); err == nil {
			urls = append(urls, uri)
		}
	}
	tipos := []ice.CandidateType{ice.CandidateTypeHost, ice.CandidateTypeServerReflexive}
	agente, err := ice.NewAgent(&ice.AgentConfig{
		Urls:            urls,
		NetworkTypes:    []ice.NetworkType{ice.NetworkTypeUDP4, ice.NetworkTypeUDP6},
		CandidateTypes:  tipos,
		IncludeLoopback: o.IncluirLoopback,
	})
	if err != nil {
		return nil, nil, "", err
	}

	// Guardamos los candidatos locales para reenviarlos si el otro lado llega tarde
	// (por ejemplo, si el celular se reconecta o antes hubo un intento fallido).
	var muLoc sync.Mutex
	var locales []string
	if err = agente.OnCandidate(func(c ice.Candidate) {
		if c == nil {
			return
		}
		o.Log("candidato local: " + c.String())
		muLoc.Lock()
		locales = append(locales, c.Marshal())
		muLoc.Unlock()
		_ = s.enviar(mensaje{Tipo: "candidato", Candidato: c.Marshal()})
	}); err != nil {
		return nil, nil, "", err
	}
	_ = agente.OnConnectionStateChange(func(e ice.ConnectionState) {
		o.Log("estado ICE: " + e.String())
	})

	ufrag, pwd, err := agente.GetLocalUserCredentials()
	if err != nil {
		return nil, nil, "", err
	}
	miRol := "pc"
	if controlador {
		miRol = "cel"
	}
	misCred := mensaje{Tipo: "credenciales", Ufrag: ufrag, Pwd: pwd, Huella: huellaLocal,
		Rol: miRol, Mac: firmar(o.Clave, miRol, ufrag, pwd, huellaLocal)}
	if err = s.enviar(misCred); err != nil {
		return nil, nil, "", err
	}
	if err = agente.GatherCandidates(); err != nil {
		return nil, nil, "", err
	}

	credRemotas := make(chan mensaje, 1)
	go func() {
		enviadas := false
		for m := range s.entrante {
			switch m.Tipo {
			case "credenciales":
				if m.Rol == miRol || !verificar(o.Clave, m.Rol, m.Ufrag, m.Pwd, m.Huella, m.Mac) {
					o.Log("credenciales rechazadas: no conocen la clave de vinculación")
					continue
				}
				if !enviadas {
					enviadas = true
					// Reenviar lo nuestro: puede que el otro lado no lo haya recibido
					_ = s.enviar(misCred)
					muLoc.Lock()
					copia := append([]string(nil), locales...)
					muLoc.Unlock()
					for _, c := range copia {
						_ = s.enviar(mensaje{Tipo: "candidato", Candidato: c})
					}
					credRemotas <- m
				}
			case "candidato":
				if c, err := ice.UnmarshalCandidate(m.Candidato); err == nil {
					o.Log("candidato remoto: " + c.String())
					_ = agente.AddRemoteCandidate(c)
				}
			}
		}
	}()

	var remoto mensaje
	select {
	case remoto = <-credRemotas:
	case <-ctx.Done():
		_ = agente.Close()
		return nil, nil, "", errors.New("el otro equipo no respondió a tiempo")
	}

	// Una vez que el otro lado respondió, la conexión debe lograrse en poco tiempo
	ctxD, cancel := context.WithTimeout(ctx, o.TiempoConexion)
	defer cancel()
	var conn *ice.Conn
	if controlador {
		conn, err = agente.Dial(ctxD, remoto.Ufrag, remoto.Pwd)
	} else {
		conn, err = agente.Accept(ctxD, remoto.Ufrag, remoto.Pwd)
	}
	if err != nil {
		_ = agente.Close()
		return nil, nil, "", fmt.Errorf("no se logró la conexión directa: %w", err)
	}
	if par, err := agente.GetSelectedCandidatePair(); err == nil && par != nil {
		o.Log("conexión directa por: " + par.String())
	}
	return conn, agente, remoto.Huella, nil
}
