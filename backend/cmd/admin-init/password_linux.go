//go:build linux

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// readHiddenPassword apaga el eco del terminal durante la lectura y lo restaura incluso si falla la entrada.
func readHiddenPassword(input *os.File) ([]byte, error) {
	fd := int(input.Fd())
	original, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, fmt.Errorf("la entrada debe ser una terminal interactiva: %w", err)
	}
	hidden := *original
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &hidden); err != nil {
		return nil, fmt.Errorf("desactivar eco del terminal: %w", err)
	}
	line, readErr := bufio.NewReader(input).ReadString('\n')
	restoreErr := unix.IoctlSetTermios(fd, unix.TCSETS, original)
	if restoreErr != nil {
		return nil, fmt.Errorf("restaurar terminal: %w", restoreErr)
	}
	if readErr != nil {
		return nil, readErr
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) > 72 {
		return nil, fmt.Errorf("la contraseña supera el máximo de 72 bytes admitido por bcrypt")
	}
	return []byte(line), nil
}
