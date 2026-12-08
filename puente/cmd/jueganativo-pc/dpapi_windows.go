//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	crypt32             = syscall.NewLazyDLL("crypt32.dll")
	pCryptProtectData   = crypt32.NewProc("CryptProtectData")
	pCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	pLocalFree          = kernel32.NewProc("LocalFree")
	entropiaJueganativo = []byte("jueganativo-perfiles-v1")
)

type blobDatos struct {
	tam   uint32
	datos *byte
}

func nuevoBlob(b []byte) *blobDatos {
	if len(b) == 0 {
		return &blobDatos{}
	}
	return &blobDatos{tam: uint32(len(b)), datos: &b[0]}
}

func (b *blobDatos) copiar() []byte {
	if b.tam == 0 {
		return nil
	}
	return append([]byte(nil), unsafe.Slice(b.datos, b.tam)...)
}

func proteger(plano []byte) ([]byte, error) {
	var salida blobDatos
	r, _, err := pCryptProtectData.Call(uintptr(unsafe.Pointer(nuevoBlob(plano))), 0,
		uintptr(unsafe.Pointer(nuevoBlob(entropiaJueganativo))), 0, 0, 0x1, uintptr(unsafe.Pointer(&salida)))
	if r == 0 {
		return nil, err
	}
	defer pLocalFree.Call(uintptr(unsafe.Pointer(salida.datos)))
	return salida.copiar(), nil
}

func desproteger(cifrado []byte) ([]byte, error) {
	var salida blobDatos
	r, _, err := pCryptUnprotectData.Call(uintptr(unsafe.Pointer(nuevoBlob(cifrado))), 0,
		uintptr(unsafe.Pointer(nuevoBlob(entropiaJueganativo))), 0, 0, 0x1, uintptr(unsafe.Pointer(&salida)))
	if r == 0 {
		return nil, err
	}
	defer pLocalFree.Call(uintptr(unsafe.Pointer(salida.datos)))
	return salida.copiar(), nil
}
