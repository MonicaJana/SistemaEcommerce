//go:build !windows && !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package main

import (
	"errors"
	"os"
)

// readHiddenPassword falla de forma segura en sistemas donde aún no existe un lector de terminal sin eco.
func readHiddenPassword(*os.File) ([]byte, error) {
	return nil, errors.New("este sistema operativo no tiene implementada la lectura segura de contraseña")
}
