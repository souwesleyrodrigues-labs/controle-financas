// Package auth implementa senhas, tokens de sessão e limitador de tentativas (RN-AUT).
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const CustoBcrypt = 12
const SenhaMinima = 10

func HashSenha(s string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(s), CustoBcrypt)
	return string(b), err
}

func ConferirSenha(hash, s string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(s)) == nil
}

// NovoToken gera 32 bytes aleatórios (crypto/rand).
func NovoToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken: o banco guarda só o SHA-256 do token.
func HashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Limitador: 5 falhas em 15 min → bloqueio de 15 min (em memória).
type Limitador struct {
	mu       sync.Mutex
	falhas   map[string][]time.Time
	bloq     map[string]time.Time
	Max      int
	Janela   time.Duration
	Bloqueio time.Duration
}

func NovoLimitador() *Limitador {
	return &Limitador{falhas: map[string][]time.Time{}, bloq: map[string]time.Time{},
		Max: 5, Janela: 15 * time.Minute, Bloqueio: 15 * time.Minute}
}

func (l *Limitador) Bloqueado(login string, agora time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t, ok := l.bloq[strings.ToLower(login)]
	return ok && agora.Before(t)
}

func (l *Limitador) Falhou(login string, agora time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := strings.ToLower(login)
	var rec []time.Time
	for _, t := range l.falhas[k] {
		if agora.Sub(t) < l.Janela {
			rec = append(rec, t)
		}
	}
	rec = append(rec, agora)
	l.falhas[k] = rec
	if len(rec) >= l.Max {
		l.bloq[k] = agora.Add(l.Bloqueio)
		delete(l.falhas, k)
	}
}

func (l *Limitador) Sucesso(login string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.falhas, strings.ToLower(login))
}
