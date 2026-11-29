package servico

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Conta struct {
	ID                   int64   `json:"id"`
	Nome                 string  `json:"nome"`
	Tipo                 string  `json:"tipo"`
	Instituicao          *string `json:"instituicao"`
	TitularUsuarioID     *int64  `json:"titular_usuario_id"`
	SaldoInicialCentavos int64   `json:"saldo_inicial_centavos"`
	DataSaldoInicial     string  `json:"data_saldo_inicial"`
	Liquida              bool    `json:"liquida"`
	Ativa                bool    `json:"ativa"`
	SaldoAtualCentavos   int64   `json:"saldo_atual_centavos"`
}

// sqlSaldoConta calcula o saldo da conta c.id na data ? (RN-CTA-01). Recebe a data 5 vezes.
const sqlSaldoConta = `c.saldo_inicial_centavos
 + COALESCE((SELECT SUM(r.valor_liquido_centavos) FROM receitas r WHERE r.conta_id=c.id AND r.status='recebida'
     AND r.excluido_em IS NULL AND r.data_recebimento BETWEEN c.data_saldo_inicial AND ?),0)
 + COALESCE((SELECT SUM(t.valor_centavos) FROM transferencias t WHERE t.conta_destino_id=c.id
     AND t.excluido_em IS NULL AND t.data BETWEEN c.data_saldo_inicial AND ?),0)
 - COALESCE((SELECT SUM(d.valor_centavos) FROM despesas d WHERE d.conta_id=c.id AND d.status='paga'
     AND d.excluido_em IS NULL AND d.data_pagamento BETWEEN c.data_saldo_inicial AND ?),0)
 - COALESCE((SELECT SUM(p.valor_centavos) FROM pagamentos_fatura p WHERE p.conta_id=c.id
     AND p.excluido_em IS NULL AND p.data_pagamento BETWEEN c.data_saldo_inicial AND ?),0)
 - COALESCE((SELECT SUM(t.valor_centavos) FROM transferencias t WHERE t.conta_origem_id=c.id
     AND t.excluido_em IS NULL AND t.data BETWEEN c.data_saldo_inicial AND ?),0)`

func (s *Servico) Contas(ctx context.Context) ([]Conta, error) {
	h := s.hoje().String()
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.nome, c.tipo, c.instituicao, c.titular_usuario_id,
		c.saldo_inicial_centavos, c.data_saldo_inicial, c.liquida, c.ativa, `+sqlSaldoConta+`
		FROM contas c WHERE c.excluido_em IS NULL ORDER BY c.ativa DESC, c.id`, h, h, h, h, h)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conta{}
	for rows.Next() {
		var c Conta
		if err := rows.Scan(&c.ID, &c.Nome, &c.Tipo, &c.Instituicao, &c.TitularUsuarioID, &c.SaldoInicialCentavos,
			&c.DataSaldoInicial, &c.Liquida, &c.Ativa, &c.SaldoAtualCentavos); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaldoDisponivel = Σ saldos das contas líquidas e ativas na data (RN-CTA-02).
func (s *Servico) saldoDisponivel(ctx context.Context, q querier, data string) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(`+sqlSaldoConta+`),0) FROM contas c
		WHERE c.excluido_em IS NULL AND c.ativa=1 AND c.liquida=1`, data, data, data, data, data).Scan(&v)
	return v, err
}

type ContaEntrada struct {
	Nome                 string `json:"nome"`
	Tipo                 string `json:"tipo"`
	Instituicao          string `json:"instituicao"`
	TitularUsuarioID     *int64 `json:"titular_usuario_id"`
	SaldoInicialCentavos int64  `json:"saldo_inicial_centavos"`
	DataSaldoInicial     string `json:"data_saldo_inicial"`
	Liquida              *bool  `json:"liquida"`
	Ativa                *bool  `json:"ativa"`
}

func (e *ContaEntrada) validar() error {
	v := validador{}
	e.Nome = strings.TrimSpace(e.Nome)
	v.checar(e.Nome != "", "nome", "Informe o nome.")
	v.checar(strings.Contains("|corrente|poupanca|carteira|investimento|reserva|", "|"+e.Tipo+"|") && e.Tipo != "", "tipo", "Tipo inválido.")
	v.checar(dataValida(e.DataSaldoInicial), "data_saldo_inicial", "Data inválida.")
	if e.Liquida == nil {
		l := e.Tipo != "investimento" && e.Tipo != "reserva"
		e.Liquida = &l
	}
	if e.Ativa == nil {
		a := true
		e.Ativa = &a
	}
	return v.erro()
}

func (s *Servico) CriarConta(ctx context.Context, uid int64, e ContaEntrada) (int64, error) {
	if err := e.validar(); err != nil {
		return 0, err
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO contas (nome, tipo, instituicao, titular_usuario_id, saldo_inicial_centavos,
			data_saldo_inicial, liquida, ativa, criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			e.Nome, e.Tipo, strPtr(e.Instituicao), e.TitularUsuarioID, e.SaldoInicialCentavos, e.DataSaldoInicial,
			*e.Liquida, *e.Ativa, uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "contas", id, "criar", nil, e)
	})
	return id, err
}

func (s *Servico) AtualizarConta(ctx context.Context, uid, id int64, e ContaEntrada) error {
	if err := e.validar(); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE contas SET nome=?, tipo=?, instituicao=?, titular_usuario_id=?, saldo_inicial_centavos=?,
			data_saldo_inicial=?, liquida=?, ativa=?, atualizado_por=?, atualizado_em=? WHERE id=? AND excluido_em IS NULL`,
			e.Nome, e.Tipo, strPtr(e.Instituicao), e.TitularUsuarioID, e.SaldoInicialCentavos, e.DataSaldoInicial,
			*e.Liquida, *e.Ativa, uid, s.agora(), id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Conta")
		}
		return s.auditar(ctx, tx, uid, "contas", id, "atualizar", nil, e)
	})
}

func (s *Servico) ExcluirConta(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "contas", id)
}

func contaAtiva(ctx context.Context, q querier, id int64) bool {
	return existe(ctx, q, `SELECT 1 FROM contas WHERE id=? AND ativa=1 AND excluido_em IS NULL`, id)
}

// ---------- Categorias ----------

type Categoria struct {
	ID               int64   `json:"id"`
	Nome             string  `json:"nome"`
	Tipo             string  `json:"tipo"`
	CategoriaPaiID   *int64  `json:"categoria_pai_id"`
	UsuarioID        *int64  `json:"usuario_id"`
	Essencial        bool    `json:"essencial"`
	ContaComoConsumo bool    `json:"conta_como_consumo"`
	Sistema          bool    `json:"sistema"`
	Cor              *string `json:"cor"`
	Ativa            bool    `json:"ativa"`
}

func (s *Servico) Categorias(ctx context.Context, tipo string) ([]Categoria, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, nome, tipo, categoria_pai_id, usuario_id, essencial, conta_como_consumo, sistema, cor, ativa
		FROM categorias WHERE (?='' OR tipo=?) ORDER BY tipo, IFNULL(usuario_id,0), IFNULL(categoria_pai_id,id), categoria_pai_id IS NOT NULL, ordem, nome`, tipo, tipo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Categoria{}
	for rows.Next() {
		var c Categoria
		if err := rows.Scan(&c.ID, &c.Nome, &c.Tipo, &c.CategoriaPaiID, &c.UsuarioID, &c.Essencial, &c.ContaComoConsumo, &c.Sistema, &c.Cor, &c.Ativa); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type CategoriaEntrada struct {
	Nome             string `json:"nome"`
	Tipo             string `json:"tipo"`
	CategoriaPaiID   *int64 `json:"categoria_pai_id"`
	UsuarioID        *int64 `json:"usuario_id"`
	Essencial        bool   `json:"essencial"`
	ContaComoConsumo *bool  `json:"conta_como_consumo"`
}

func (s *Servico) CriarCategoria(ctx context.Context, uid int64, e CategoriaEntrada) (int64, error) {
	v := validador{}
	e.Nome = strings.TrimSpace(e.Nome)
	v.checar(e.Nome != "", "nome", "Informe o nome.")
	v.checar(e.Tipo == "receita" || e.Tipo == "despesa", "tipo", "Tipo inválido.")
	if err := v.erro(); err != nil {
		return 0, err
	}
	consumo := true
	if e.ContaComoConsumo != nil {
		consumo = *e.ContaComoConsumo
	}
	if e.CategoriaPaiID != nil {
		var tipoPai string
		var avo *int64
		err := s.DB.QueryRowContext(ctx, `SELECT tipo, categoria_pai_id FROM categorias WHERE id=?`, *e.CategoriaPaiID).Scan(&tipoPai, &avo)
		if errors.Is(err, sql.ErrNoRows) || tipoPai != e.Tipo || avo != nil {
			return 0, errRegra("CATEGORIA_INVALIDA", "A categoria pai deve ser raiz e do mesmo tipo (máximo 2 níveis).")
		}
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO categorias (nome, tipo, categoria_pai_id, usuario_id, essencial, conta_como_consumo, criado_em, atualizado_em)
			VALUES (?,?,?,?,?,?,?,?)`, e.Nome, e.Tipo, e.CategoriaPaiID, e.UsuarioID, e.Essencial, consumo, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "categorias", id, "criar", nil, e)
	})
	return id, err
}

func categoriaPorNome(ctx context.Context, q querier, tipo, nome string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM categorias WHERE tipo=? AND nome=? AND categoria_pai_id IS NULL AND usuario_id IS NULL`, tipo, nome).Scan(&id)
	return id, err
}

// ---------- Transferências (RN-TRF-01) ----------

type Transferencia struct {
	ID             int64   `json:"id"`
	ContaOrigemID  int64   `json:"conta_origem_id"`
	ContaDestinoID int64   `json:"conta_destino_id"`
	ValorCentavos  int64   `json:"valor_centavos"`
	Data           string  `json:"data"`
	Tipo           string  `json:"tipo"`
	Descricao      *string `json:"descricao"`
}

func (s *Servico) Transferencias(ctx context.Context, competencia string) ([]Transferencia, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, conta_origem_id, conta_destino_id, valor_centavos, data, tipo, descricao
		FROM transferencias WHERE excluido_em IS NULL AND (?='' OR substr(data,1,7)=?) ORDER BY data DESC, id DESC`, competencia, competencia)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Transferencia{}
	for rows.Next() {
		var t Transferencia
		if err := rows.Scan(&t.ID, &t.ContaOrigemID, &t.ContaDestinoID, &t.ValorCentavos, &t.Data, &t.Tipo, &t.Descricao); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type TransferenciaEntrada struct {
	ContaOrigemID  int64  `json:"conta_origem_id"`
	ContaDestinoID int64  `json:"conta_destino_id"`
	ValorCentavos  int64  `json:"valor_centavos"`
	Data           string `json:"data"`
	Tipo           string `json:"tipo"`
	Descricao      string `json:"descricao"`
}

func (s *Servico) CriarTransferencia(ctx context.Context, uid int64, e TransferenciaEntrada) (int64, error) {
	if e.Tipo == "" {
		e.Tipo = "movimentacao"
	}
	v := validador{}
	v.checar(e.ValorCentavos > 0, "valor_centavos", "O valor deve ser maior que zero.")
	v.checar(dataValida(e.Data), "data", "Data inválida.")
	v.checar(e.ContaOrigemID != e.ContaDestinoID, "conta_destino_id", "Escolha contas diferentes.")
	v.checar(e.Tipo == "movimentacao" || e.Tipo == "acerto_divisao", "tipo", "Tipo inválido.")
	v.checar(contaAtiva(ctx, s.DB, e.ContaOrigemID), "conta_origem_id", "Conta inválida ou inativa.")
	v.checar(contaAtiva(ctx, s.DB, e.ContaDestinoID), "conta_destino_id", "Conta inválida ou inativa.")
	if err := v.erro(); err != nil {
		return 0, err
	}
	if e.Tipo == "acerto_divisao" && !existe(ctx, s.DB, `SELECT 1 FROM contas o, contas d WHERE o.id=? AND d.id=?
		AND o.titular_usuario_id IS NOT NULL AND d.titular_usuario_id IS NOT NULL AND o.titular_usuario_id<>d.titular_usuario_id`,
		e.ContaOrigemID, e.ContaDestinoID) {
		return 0, errRegra("ACERTO_CONTAS_INVALIDAS", "Acerto exige contas de titulares diferentes.")
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO transferencias (conta_origem_id, conta_destino_id, valor_centavos, data, tipo, descricao,
			criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			e.ContaOrigemID, e.ContaDestinoID, e.ValorCentavos, e.Data, e.Tipo, strPtr(e.Descricao), uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "transferencias", id, "criar", nil, e)
	})
	return id, err
}

func (s *Servico) ExcluirTransferencia(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "transferencias", id)
}
