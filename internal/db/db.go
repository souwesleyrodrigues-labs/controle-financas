// Package db abre o SQLite e aplica as migrations embutidas (ADR-003, ADR-023).
package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Abrir abre o banco com os pragmas obrigatórios e uma única conexão.
func Abrir(caminho string) (*sql.DB, error) {
	if dir := filepath.Dir(caminho); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	dsn := "file:" + caminho + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1)
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

type migration struct {
	versao int
	nome   string
	sql    string
	sha    string
}

func listar() ([]migration, error) {
	ents, err := migrations.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range ents {
		n := e.Name()
		v, err := strconv.Atoi(strings.SplitN(n, "_", 2)[0])
		if err != nil {
			return nil, fmt.Errorf("migration com nome inválido: %s", n)
		}
		b, _ := migrations.ReadFile("migrations/" + n)
		h := sha256.Sum256(b)
		out = append(out, migration{v, n, string(b), hex.EncodeToString(h[:])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].versao < out[j].versao })
	return out, nil
}

// Migrar aplica as migrations pendentes. Se o banco já tem versões aplicadas,
// faz VACUUM INTO no diretório de backup antes (DATABASE.md §7).
func Migrar(ctx context.Context, d *sql.DB, dirBackup string) error {
	if _, err := d.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(
		versao INTEGER PRIMARY KEY, nome TEXT NOT NULL, sha256 TEXT NOT NULL, aplicado_em TEXT NOT NULL)`); err != nil {
		return err
	}
	aplicadas := map[int]string{}
	rows, err := d.QueryContext(ctx, `SELECT versao, sha256 FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		var s string
		if err := rows.Scan(&v, &s); err != nil {
			rows.Close()
			return err
		}
		aplicadas[v] = s
	}
	rows.Close()

	ms, err := listar()
	if err != nil {
		return err
	}
	var pendentes []migration
	for _, m := range ms {
		if sha, ok := aplicadas[m.versao]; ok {
			if sha != m.sha {
				return fmt.Errorf("MIGRATION_ALTERADA: %s", m.nome)
			}
			continue
		}
		pendentes = append(pendentes, m)
	}
	if len(pendentes) == 0 {
		return nil
	}
	if len(aplicadas) > 0 && dirBackup != "" {
		if err := os.MkdirAll(dirBackup, 0o700); err != nil {
			return err
		}
		arq := filepath.Join(dirBackup, fmt.Sprintf("pre-migracao-%04d-%s.db", pendentes[0].versao, time.Now().Format("20060102-150405")))
		if _, err := d.ExecContext(ctx, `VACUUM INTO ?`, arq); err != nil {
			return fmt.Errorf("backup pré-migração: %w", err)
		}
		slog.Info("backup pré-migração", "arquivo", arq)
	}
	for _, m := range pendentes {
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", m.nome, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (?,?,?,?)`,
			m.versao, m.nome, m.sha, time.Now().UTC().Format(time.RFC3339)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		slog.Info("migration aplicada", "nome", m.nome)
	}
	return nil
}
