//go:build windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// readHiddenPassword desactiva temporalmente el eco de la consola y siempre restaura su modo original.
func readHiddenPassword(input *os.File) ([]byte, error) {
	handle := windows.Handle(input.Fd())
	var originalMode uint32
	if err := windows.GetConsoleMode(handle, &originalMode); err != nil {
		return nil, fmt.Errorf("la entrada debe ser una consola interactiva: %w", err)
	}
	if err := windows.SetConsoleMode(handle, originalMode&^windows.ENABLE_ECHO_INPUT); err != nil {
		return nil, fmt.Errorf("desactivar eco de consola: %w", err)
	}
	line, readErr := bufio.NewReader(input).ReadString('\n')
	restoreErr := windows.SetConsoleMode(handle, originalMode)
	if restoreErr != nil {
		return nil, fmt.Errorf("restaurar consola: %w", restoreErr)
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
