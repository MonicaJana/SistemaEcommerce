package admin

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type ID string

const SessionLifetime = 8 * time.Hour

var (
	ErrInvalidAdmin       = errors.New("administrador inválido")
	ErrAdminAlreadyExists = errors.New("ya existe un administrador inicial")
	ErrInvalidSession     = errors.New("sesión inválida")
	ErrSessionExpired     = errors.New("sesión expirada")
)

// Admin representa a un administrador y almacena sus datos de acceso.
// El hash de la contraseña se mantiene privado para proteger su información.
type Admin struct {
	id           ID
	username     string
	passwordHash []byte
	active       bool
}

// NewAdmin crea un administrador con sus datos iniciales.
// Comprueba que los campos sean válidos y guarda una copia del hash de la contraseña.
func NewAdmin(id ID, username string, passwordHash []byte) (Admin, error) {
	id = ID(strings.TrimSpace(string(id)))
	username = strings.TrimSpace(username)
	if id == "" || username == "" || len(passwordHash) == 0 {
		return Admin{}, ErrInvalidAdmin
	}
	return Admin{id: id, username: username, passwordHash: append([]byte(nil), passwordHash...), active: true}, nil
}

func (a Admin) ID() ID           { return a.id }
func (a Admin) Username() string { return a.username }
func (a Admin) Active() bool     { return a.active }

// PasswordHash devuelve una copia del hash de la contraseña
// para evitar que se modifique directamente desde fuera.
func (a Admin) PasswordHash() []byte { return append([]byte(nil), a.passwordHash...) }

func (a *Admin) ChangePasswordHash(passwordHash []byte) error {
	if a.id == "" || a.username == "" || len(a.passwordHash) == 0 || len(passwordHash) == 0 {
		return ErrInvalidAdmin
	}
	a.passwordHash = append([]byte(nil), passwordHash...)
	return nil
}

func (a *Admin) Activate() error {
	if a.id == "" || a.username == "" || len(a.passwordHash) == 0 {
		return ErrInvalidAdmin
	}
	a.active = true
	return nil
}

func (a *Admin) Deactivate() error {
	if a.id == "" || a.username == "" || len(a.passwordHash) == 0 {
		return ErrInvalidAdmin
	}
	a.active = false
	return nil
}

// Session representa la sesión de un administrador.
// Guarda su identificador, el administrador asociado y los datos necesarios
// para validar la sesión y controlar su fecha de vencimiento.
type Session struct {
	idHash    string
	adminID   ID
	csrfToken string
	createdAt time.Time
	expiresAt time.Time
}

// NewSession crea una sesión para un administrador.
// Comprueba que los datos sean válidos y establece su vencimiento a partir
// de la fecha de creación, utilizando el tiempo de duración definido.
func NewSession(idHash string, adminID ID, csrfToken string, createdAt time.Time) (Session, error) {
	idHash = strings.TrimSpace(idHash)
	adminID = ID(strings.TrimSpace(string(adminID)))
	csrfToken = strings.TrimSpace(csrfToken)
	if idHash == "" || adminID == "" || csrfToken == "" || createdAt.IsZero() {
		return Session{}, ErrInvalidSession
	}
	return Session{
		idHash: idHash, adminID: adminID, csrfToken: csrfToken,
		createdAt: createdAt, expiresAt: createdAt.Add(SessionLifetime),
	}, nil
}

func (s Session) IDHash() string       { return s.idHash }
func (s Session) AdminID() ID          { return s.adminID }
func (s Session) CSRFToken() string    { return s.csrfToken }
func (s Session) CreatedAt() time.Time { return s.createdAt }
func (s Session) ExpiresAt() time.Time { return s.expiresAt }
func (s Session) ExpiredAt(now time.Time) bool {
	return !s.hasValidLifetime() || now.IsZero() || !now.Before(s.expiresAt)
}

// EnsureActiveAt comprueba que la sesión tenga datos y fechas válidas
// y que todavía no haya vencido.
func (s Session) EnsureActiveAt(now time.Time) error {
	if s.idHash == "" || s.adminID == "" || s.csrfToken == "" || !s.hasValidLifetime() || now.IsZero() || now.Before(s.createdAt) {
		return fmt.Errorf("%w: datos o vigencia inconsistentes", ErrInvalidSession)
	}
	if s.ExpiredAt(now) {
		return ErrSessionExpired
	}
	return nil
}

// hasValidLifetime comprueba que las fechas de creación y vencimiento
// sean coherentes y que la duración de la sesión sea la establecida.
func (s Session) hasValidLifetime() bool {
	return !s.createdAt.IsZero() && s.expiresAt.After(s.createdAt) && s.expiresAt.Equal(s.createdAt.Add(SessionLifetime))
}
