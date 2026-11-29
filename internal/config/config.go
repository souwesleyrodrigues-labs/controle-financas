// Package config lê ~/financas/config.env (FIN_*). Variáveis de ambiente têm precedência.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Endereco  string
	DB        string
	BackupDir string
	Fuso      string
	Modo      string
}

func (c Config) Dev() bool { return c.Modo == "desenvolvimento" }

func Carregar(arquivo string) (Config, error) {
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, "financas")
	vals := map[string]string{
		"FIN_ENDERECO":   "0.0.0.0:8080",
		"FIN_DB":         filepath.Join(base, "dados", "financas.db"),
		"FIN_BACKUP_DIR": filepath.Join(base, "backups"),
		"FIN_FUSO":       "America/Sao_Paulo",
		"FIN_MODO":       "producao",
	}
	if arquivo == "" {
		arquivo = filepath.Join(base, "config.env")
	}
	if f, err := os.Open(arquivo); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			if k, v, ok := strings.Cut(l, "="); ok {
				vals[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		f.Close()
	} else if !os.IsNotExist(err) {
		return Config{}, err
	}
	for k := range vals {
		if v, ok := os.LookupEnv(k); ok {
			vals[k] = v
		}
	}
	exp := func(p string) string {
		if strings.HasPrefix(p, "~/") {
			return filepath.Join(home, p[2:])
		}
		return p
	}
	return Config{
		Endereco: vals["FIN_ENDERECO"], DB: exp(vals["FIN_DB"]), BackupDir: exp(vals["FIN_BACKUP_DIR"]),
		Fuso: vals["FIN_FUSO"], Modo: vals["FIN_MODO"],
	}, nil
}
