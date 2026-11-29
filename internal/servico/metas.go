package servico

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"financas/internal/datas"
	"financas/internal/dinheiro"
	"financas/internal/dominio/metas"
)

type Meta struct {
	ID                         int64          `json:"id"`
	Nome                       string         `json:"nome"`
	Tipo                       string         `json:"tipo"`
	ValorAlvoCentavos          int64          `json:"valor_alvo_centavos"`
	Prazo                      *string        `json:"prazo"`
	ContribuicaoMensalCentavos int64          `json:"contribuicao_mensal_planejada_centavos"`
	ContaID                    *int64         `json:"conta_id"`
	Status                     string         `json:"status"`
	ConcluidaEm                *string        `json:"concluida_em"`
	Observacoes                *string        `json:"observacoes"`
	AcumuladoCentavos          int64          `json:"acumulado_centavos"`
	ProgressoBP                int64          `json:"progresso_bp"`
	Previsao                   metas.Previsao `json:"previsao"`
	AportadoNoMesCentavos      int64          `json:"aportado_no_mes_centavos"`
}

type Reserva struct {
	AcumuladoCentavos      int64   `json:"acumulado_centavos"`
	EssencialMedioCentavos int64   `json:"essencial_medio_centavos"`
	MesesCobertosDecimos   *int64  `json:"meses_cobertos_decimos"`
	JanelaDe               *string `json:"janela_de"`
	JanelaAte              *string `json:"janela_ate"`
	JanelaMeses            int     `json:"janela_meses"`
}

type ListaMetas struct {
	Itens   []Meta  `json:"itens"`
	Reserva Reserva `json:"reserva"`
}

func (s *Servico) Metas(ctx context.Context) (ListaMetas, error) {
	out := ListaMetas{Itens: []Meta{}}
	hoje := s.hoje()
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.nome, m.tipo, m.valor_alvo_centavos, m.prazo, m.contribuicao_mensal_planejada_centavos,
		m.conta_id, m.status, m.concluida_em, m.observacoes,
		COALESCE((SELECT SUM(valor_centavos) FROM contribuicoes_meta c WHERE c.meta_id=m.id AND c.excluido_em IS NULL), 0),
		COALESCE((SELECT SUM(valor_centavos) FROM contribuicoes_meta c WHERE c.meta_id=m.id AND c.excluido_em IS NULL
		          AND c.valor_centavos > 0 AND substr(c.data,1,7)=?), 0)
		FROM metas m WHERE m.excluido_em IS NULL
		ORDER BY CASE m.status WHEN 'ativa' THEN 0 WHEN 'pausada' THEN 1 ELSE 2 END, m.tipo<>'reserva_emergencia', m.id`, hoje.Competencia().String())
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var m Meta
		if err := rows.Scan(&m.ID, &m.Nome, &m.Tipo, &m.ValorAlvoCentavos, &m.Prazo, &m.ContribuicaoMensalCentavos, &m.ContaID, &m.Status,
			&m.ConcluidaEm, &m.Observacoes, &m.AcumuladoCentavos, &m.AportadoNoMesCentavos); err != nil {
			rows.Close()
			return out, err
		}
		m.ProgressoBP = metas.Progresso(m.AcumuladoCentavos, m.ValorAlvoCentavos)
		var prazo *datas.Data
		if m.Prazo != nil {
			p, _ := datas.ParseData(*m.Prazo)
			prazo = &p
		}
		contrib := m.ContribuicaoMensalCentavos
		if m.Status != "ativa" {
			contrib = 0 // pausada ou concluída não tem previsão
		}
		m.Previsao = metas.Prever(m.ValorAlvoCentavos, m.AcumuladoCentavos, contrib, hoje.Competencia(), prazo)
		if m.Tipo == "reserva_emergencia" {
			out.Reserva.AcumuladoCentavos += m.AcumuladoCentavos
		}
		out.Itens = append(out.Itens, m)
	}
	rows.Close()
	out.Reserva, err = s.reserva(ctx, out.Reserva.AcumuladoCentavos)
	return out, err
}

// reserva: meses de gasto essencial cobertos pela reserva de emergência (RN-MET-04).
func (s *Servico) reserva(ctx context.Context, acumulado int64) (Reserva, error) {
	r := Reserva{AcumuladoCentavos: acumulado}
	ini, fim, meses := s.janelaHistorico(ctx, s.hoje().Competencia())
	r.JanelaMeses = meses
	if meses > 0 {
		a, b := ini.String(), fim.String()
		r.JanelaDe, r.JanelaAte = &a, &b
		var soma int64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM v_gastos
			WHERE essencial=1 AND conta_como_consumo=1 AND competencia BETWEEN ? AND ?`, a, b).Scan(&soma); err != nil {
			return r, err
		}
		r.EssencialMedioCentavos = dinheiro.MediaInteira(soma, int64(meses))
	}
	r.MesesCobertosDecimos = metas.MesesCobertos(acumulado, r.EssencialMedioCentavos)
	return r, nil
}

type MetaEntrada struct {
	Nome                       string `json:"nome"`
	Tipo                       string `json:"tipo"`
	ValorAlvoCentavos          int64  `json:"valor_alvo_centavos"`
	Prazo                      string `json:"prazo"`
	ContribuicaoMensalCentavos int64  `json:"contribuicao_mensal_planejada_centavos"`
	ContaID                    *int64 `json:"conta_id"`
	Observacoes                string `json:"observacoes"`
}

const tiposMeta = "|reserva_emergencia|viagem|reforma|compra_bem|educacao|investimento|outro|"

func (s *Servico) validarMeta(ctx context.Context, e *MetaEntrada) error {
	v := validador{}
	e.Nome = strings.TrimSpace(e.Nome)
	v.checar(e.Nome != "", "nome", "Dê um nome à meta.")
	v.checar(e.Tipo != "" && strings.Contains(tiposMeta, "|"+e.Tipo+"|"), "tipo", "Tipo inválido.")
	v.checar(e.ValorAlvoCentavos > 0, "valor_alvo_centavos", "Informe quanto quer juntar.")
	v.checar(e.ContribuicaoMensalCentavos >= 0, "contribuicao_mensal_planejada_centavos", "Valor inválido.")
	v.checar(e.Prazo == "" || dataValida(e.Prazo), "prazo", "Data inválida.")
	if e.ContaID != nil {
		v.checar(contaAtiva(ctx, s.DB, *e.ContaID), "conta_id", "Conta inválida ou inativa.")
	}
	return v.erro()
}

func (s *Servico) CriarMeta(ctx context.Context, uid int64, e MetaEntrada) (int64, error) {
	if err := s.validarMeta(ctx, &e); err != nil {
		return 0, err
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO metas (nome, tipo, valor_alvo_centavos, prazo, contribuicao_mensal_planejada_centavos, conta_id,
			observacoes, criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			e.Nome, e.Tipo, e.ValorAlvoCentavos, strPtr(e.Prazo), e.ContribuicaoMensalCentavos, e.ContaID, strPtr(e.Observacoes),
			uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "metas", id, "criar", nil, e)
	})
	return id, err
}

func (s *Servico) AtualizarMeta(ctx context.Context, uid, id int64, e MetaEntrada) error {
	if err := s.validarMeta(ctx, &e); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE metas SET nome=?, tipo=?, valor_alvo_centavos=?, prazo=?, contribuicao_mensal_planejada_centavos=?,
			conta_id=?, observacoes=?, atualizado_por=?, atualizado_em=? WHERE id=? AND excluido_em IS NULL`,
			e.Nome, e.Tipo, e.ValorAlvoCentavos, strPtr(e.Prazo), e.ContribuicaoMensalCentavos, e.ContaID, strPtr(e.Observacoes), uid, s.agora(), id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Meta")
		}
		return s.auditar(ctx, tx, uid, "metas", id, "atualizar", nil, e)
	})
}

// MudarStatusMeta: ativa, pausada ou concluida. Concluir é sempre escolha da família (RN-MET-03).
func (s *Servico) MudarStatusMeta(ctx context.Context, uid, id int64, status string) error {
	if status != "ativa" && status != "pausada" && status != "concluida" {
		return errValidacao(map[string]string{"status": "Status inválido."})
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var concluida any
		if status == "concluida" {
			concluida = s.hoje().String()
		}
		r, err := tx.ExecContext(ctx, `UPDATE metas SET status=?, concluida_em=?, atualizado_por=?, atualizado_em=? WHERE id=? AND excluido_em IS NULL`,
			status, concluida, uid, s.agora(), id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Meta")
		}
		return s.auditar(ctx, tx, uid, "metas", id, "atualizar", nil, map[string]string{"status": status})
	})
}

func (s *Servico) ExcluirMeta(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "metas", id)
}

// ---------- contribuições ----------

type Contribuicao struct {
	ID              int64   `json:"id"`
	MetaID          int64   `json:"meta_id"`
	UsuarioID       int64   `json:"usuario_id"`
	ValorCentavos   int64   `json:"valor_centavos"` // + aporte, − retirada
	Data            string  `json:"data"`
	TransferenciaID *int64  `json:"transferencia_id"`
	ContaOutraID    *int64  `json:"conta_outra_id"` // conta de onde saiu / para onde voltou o dinheiro
	Observacoes     *string `json:"observacoes"`
}

func (s *Servico) Contribuicoes(ctx context.Context, metaID int64) ([]Contribuicao, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.meta_id, c.usuario_id, c.valor_centavos, c.data, c.transferencia_id,
		CASE WHEN c.valor_centavos > 0 THEN t.conta_origem_id ELSE t.conta_destino_id END, c.observacoes
		FROM contribuicoes_meta c LEFT JOIN transferencias t ON t.id=c.transferencia_id
		WHERE c.meta_id=? AND c.excluido_em IS NULL ORDER BY c.data DESC, c.id DESC`, metaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contribuicao{}
	for rows.Next() {
		var c Contribuicao
		if err := rows.Scan(&c.ID, &c.MetaID, &c.UsuarioID, &c.ValorCentavos, &c.Data, &c.TransferenciaID, &c.ContaOutraID, &c.Observacoes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type ContribuicaoEntrada struct {
	Tipo          string `json:"tipo"` // aporte | retirada
	ValorCentavos int64  `json:"valor_centavos"`
	Data          string `json:"data"`
	UsuarioID     int64  `json:"usuario_id"`
	Movimentar    bool   `json:"movimentar"` // move dinheiro entre contas (RN-MET-02)
	ContaID       *int64 `json:"conta_id"`   // de onde sai (aporte) / para onde vai (retirada)
	Observacoes   string `json:"observacoes"`
}

func acumuladoMeta(ctx context.Context, q querier, metaID int64) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM contribuicoes_meta WHERE meta_id=? AND excluido_em IS NULL`, metaID).Scan(&v)
	return v, err
}

func (s *Servico) Contribuir(ctx context.Context, uid, metaID int64, e ContribuicaoEntrada) (int64, error) {
	var contaMeta *int64
	var status string
	err := s.DB.QueryRowContext(ctx, `SELECT conta_id, status FROM metas WHERE id=? AND excluido_em IS NULL`, metaID).Scan(&contaMeta, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNaoEncontrado("Meta")
	}
	if err != nil {
		return 0, err
	}
	if e.UsuarioID == 0 {
		e.UsuarioID = uid
	}
	v := validador{}
	v.checar(e.Tipo == "aporte" || e.Tipo == "retirada", "tipo", "Escolha aporte ou retirada.")
	v.checar(e.ValorCentavos > 0, "valor_centavos", "O valor deve ser maior que zero.")
	v.checar(dataValida(e.Data), "data", "Data inválida.")
	if e.Movimentar {
		v.checar(contaMeta != nil, "movimentar", "Esta meta não tem conta; o aporte fica só como reserva.")
		v.checar(e.ContaID != nil && contaAtiva(ctx, s.DB, *e.ContaID), "conta_id", "Escolha a conta.")
		v.checar(e.ContaID == nil || contaMeta == nil || *e.ContaID != *contaMeta, "conta_id", "Escolha uma conta diferente da conta da meta.")
	}
	if err := v.erro(); err != nil {
		return 0, err
	}
	if status == "concluida" && e.Tipo == "aporte" {
		return 0, errRegra("META_CONCLUIDA", "Meta concluída não recebe aportes. Reative-a primeiro.")
	}
	valor := e.ValorCentavos
	if e.Tipo == "retirada" {
		valor = -valor
	}
	var id int64
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		acum, err := acumuladoMeta(ctx, tx, metaID)
		if err != nil {
			return err
		}
		if acum+valor < 0 {
			return errRegra("RETIRADA_MAIOR_QUE_SALDO", "A retirada é maior que o valor guardado na meta.")
		}
		var transf *int64
		if e.Movimentar {
			origem, destino, tipo := *e.ContaID, *contaMeta, "aporte_meta"
			if valor < 0 {
				origem, destino, tipo = *contaMeta, *e.ContaID, "resgate_meta"
			}
			r, err := tx.ExecContext(ctx, `INSERT INTO transferencias (conta_origem_id, conta_destino_id, valor_centavos, data, tipo, meta_id, descricao,
				criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
				origem, destino, e.ValorCentavos, e.Data, tipo, metaID, strPtr(e.Observacoes), uid, uid, s.agora(), s.agora())
			if err != nil {
				return err
			}
			t, _ := r.LastInsertId()
			transf = &t
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO contribuicoes_meta (meta_id, usuario_id, valor_centavos, data, transferencia_id, observacoes,
			criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			metaID, e.UsuarioID, valor, e.Data, transf, strPtr(e.Observacoes), uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "contribuicoes_meta", id, "criar", nil, e)
	})
	return id, err
}

// ExcluirContribuicao desfaz também a transferência vinculada; o acumulado não pode ficar negativo.
func (s *Servico) ExcluirContribuicao(ctx context.Context, uid, id int64) error {
	var metaID, valor int64
	var transf *int64
	err := s.DB.QueryRowContext(ctx, `SELECT meta_id, valor_centavos, transferencia_id FROM contribuicoes_meta WHERE id=? AND excluido_em IS NULL`, id).
		Scan(&metaID, &valor, &transf)
	if errors.Is(err, sql.ErrNoRows) {
		return errNaoEncontrado("Contribuição")
	}
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		acum, err := acumuladoMeta(ctx, tx, metaID)
		if err != nil {
			return err
		}
		if acum-valor < 0 {
			return errRegra("RETIRADA_MAIOR_QUE_SALDO", "Sem este aporte o saldo da meta ficaria negativo. Exclua antes a retirada.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE contribuicoes_meta SET excluido_em=?, excluido_por=?, atualizado_em=?, atualizado_por=? WHERE id=?`,
			s.agora(), uid, s.agora(), uid, id); err != nil {
			return err
		}
		if transf != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE transferencias SET excluido_em=?, excluido_por=?, atualizado_em=?, atualizado_por=? WHERE id=?`,
				s.agora(), uid, s.agora(), uid, *transf); err != nil {
				return err
			}
		}
		return s.auditar(ctx, tx, uid, "contribuicoes_meta", id, "excluir", nil, nil)
	})
}
