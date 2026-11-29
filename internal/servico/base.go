// Package servico contém os casos de uso: validação, transação, regra de
// domínio, persistência e auditoria (na mesma transação).
//
// Simplificação do MVP: o SQL fica neste pacote em vez de um pacote repo
// separado. As regras puras continuam em internal/dominio.
package servico

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"financas/internal/auth"
	"financas/internal/datas"
	"financas/internal/relogio"
)

type Servico struct {
	DB  *sql.DB
	Rel relogio.Relogio
	Lim *auth.Limitador
}

func Novo(db *sql.DB, rel relogio.Relogio) *Servico {
	return &Servico{DB: db, Rel: rel, Lim: auth.NovoLimitador()}
}

// Erro de negócio com o formato padrão da API (ARCHITECTURE.md §5).
type Erro struct {
	Status   int               `json:"-"`
	Codigo   string            `json:"codigo"`
	Mensagem string            `json:"mensagem"`
	Campos   map[string]string `json:"campos,omitempty"`
}

func (e *Erro) Error() string { return e.Codigo + ": " + e.Mensagem }

func errValidacao(campos map[string]string) *Erro {
	return &Erro{http.StatusBadRequest, "VALIDACAO", "Verifique os campos informados.", campos}
}
func errRegra(codigo, msg string) *Erro { return &Erro{http.StatusConflict, codigo, msg, nil} }
func errNaoEncontrado(o string) *Erro {
	return &Erro{http.StatusNotFound, "NAO_ENCONTRADO", o + " não encontrado(a).", nil}
}

// validador acumula erros por campo.
type validador map[string]string

func (v validador) checar(cond bool, campo, msg string) {
	if !cond {
		if _, ok := v[campo]; !ok {
			v[campo] = msg
		}
	}
}
func (v validador) erro() error {
	if len(v) == 0 {
		return nil
	}
	return errValidacao(v)
}

type querier interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func (s *Servico) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return traduzirErroSQL(err)
	}
	return traduzirErroSQL(tx.Commit())
}

func traduzirErroSQL(err error) error {
	if err == nil {
		return nil
	}
	var e *Erro
	if errors.As(err, &e) {
		return err
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "PARCELA_INCONSISTENTE"):
		return errRegra("PARCELA_INCONSISTENTE", "Parcela inconsistente com a fatura.")
	case strings.Contains(m, "FOREIGN KEY"):
		return errRegra("REFERENCIA_INVALIDA", "Registro relacionado inexistente.")
	case strings.Contains(m, "UNIQUE"):
		return errRegra("DUPLICADO", "Já existe um registro com esses dados.")
	case strings.Contains(m, "CHECK constraint"):
		return &Erro{http.StatusBadRequest, "VALIDACAO", "Dados inconsistentes: " + m, nil}
	}
	return err
}

func (s *Servico) agora() string    { return relogio.Instante(s.Rel.Agora()) }
func (s *Servico) hoje() datas.Data { return s.Rel.Hoje() }

func (s *Servico) auditar(ctx context.Context, q querier, uid int64, entidade string, id int64, acao string, antes, depois any) error {
	var a, d *string
	if antes != nil {
		b, _ := json.Marshal(antes)
		x := string(b)
		a = &x
	}
	if depois != nil {
		b, _ := json.Marshal(depois)
		x := string(b)
		d = &x
	}
	var u any = uid
	if uid == 0 {
		u = nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO auditoria (usuario_id, entidade, entidade_id, acao, antes_json, depois_json, criado_em)
		VALUES (?,?,?,?,?,?,?)`, u, entidade, id, acao, a, d, s.agora())
	return err
}

// excluirLogico marca excluido_em e audita.
func (s *Servico) excluirLogico(ctx context.Context, uid int64, tabela string, id int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET excluido_em=?, excluido_por=?, atualizado_em=?, atualizado_por=?
			WHERE id=? AND excluido_em IS NULL`, tabela), s.agora(), uid, s.agora(), uid, id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Registro")
		}
		return s.auditar(ctx, tx, uid, tabela, id, "excluir", nil, nil)
	})
}

func existe(ctx context.Context, q querier, sqlq string, args ...any) bool {
	var x int
	return q.QueryRowContext(ctx, sqlq, args...).Scan(&x) == nil
}

func dataValida(s string) bool {
	_, err := datas.ParseData(s)
	return err == nil
}

func compValida(s string) bool {
	_, err := datas.ParseCompetencia(s)
	return err == nil
}

func strPtr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func deref[T any](p *T) T {
	var z T
	if p == nil {
		return z
	}
	return *p
}

// Pagina é a resposta paginada padrão.
type Pagina[T any] struct {
	Itens     []T `json:"itens"`
	Total     int `json:"total"`
	Pagina    int `json:"pagina"`
	PorPagina int `json:"por_pagina"`
}
