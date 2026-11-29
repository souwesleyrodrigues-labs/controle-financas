package servico

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"financas/internal/datas"
)

type Receita struct {
	ID                   int64   `json:"id"`
	Descricao            string  `json:"descricao"`
	ValorBrutoCentavos   int64   `json:"valor_bruto_centavos"`
	ValorLiquidoCentavos int64   `json:"valor_liquido_centavos"`
	UsuarioID            int64   `json:"usuario_id"`
	CategoriaID          int64   `json:"categoria_id"`
	CategoriaNome        string  `json:"categoria_nome"`
	Origem               *string `json:"origem"`
	TipoRenda            string  `json:"tipo_renda"`
	DataPrevista         string  `json:"data_prevista"`
	DataRecebimento      *string `json:"data_recebimento"`
	Competencia          string  `json:"competencia"`
	Status               string  `json:"status"`
	StatusExibido        string  `json:"status_exibido"` // inclui "atrasada" (derivado, RN-GER-07)
	ContaID              *int64  `json:"conta_id"`
	RecorrenciaID        *int64  `json:"recorrencia_id"`
	Observacoes          *string `json:"observacoes"`
}

type FiltroReceitas struct {
	Competencia string
	UsuarioID   int64
	Status      string
	TipoRenda   string
}

func (s *Servico) Receitas(ctx context.Context, f FiltroReceitas) ([]Receita, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.descricao, r.valor_bruto_centavos, r.valor_liquido_centavos, r.usuario_id,
		r.categoria_id, c.nome, r.origem, r.tipo_renda, r.data_prevista, r.data_recebimento, r.competencia, r.status, r.conta_id, r.observacoes, r.recorrencia_id
		FROM receitas r JOIN categorias c ON c.id=r.categoria_id
		WHERE r.excluido_em IS NULL AND (?='' OR r.competencia=?) AND (?=0 OR r.usuario_id=?)
		  AND (?='' OR r.status=?) AND (?='' OR r.tipo_renda=?)
		ORDER BY COALESCE(r.data_recebimento, r.data_prevista) DESC, r.id DESC`,
		f.Competencia, f.Competencia, f.UsuarioID, f.UsuarioID, f.Status, f.Status, f.TipoRenda, f.TipoRenda)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hoje := s.hoje().String()
	out := []Receita{}
	for rows.Next() {
		var r Receita
		if err := rows.Scan(&r.ID, &r.Descricao, &r.ValorBrutoCentavos, &r.ValorLiquidoCentavos, &r.UsuarioID, &r.CategoriaID,
			&r.CategoriaNome, &r.Origem, &r.TipoRenda, &r.DataPrevista, &r.DataRecebimento, &r.Competencia, &r.Status,
			&r.ContaID, &r.Observacoes, &r.RecorrenciaID); err != nil {
			return nil, err
		}
		r.StatusExibido = r.Status
		if r.Status == "prevista" && r.DataPrevista < hoje {
			r.StatusExibido = "atrasada"
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type ReceitaEntrada struct {
	Descricao            string `json:"descricao"`
	ValorBrutoCentavos   int64  `json:"valor_bruto_centavos"`
	ValorLiquidoCentavos int64  `json:"valor_liquido_centavos"`
	UsuarioID            int64  `json:"usuario_id"`
	CategoriaID          int64  `json:"categoria_id"`
	Origem               string `json:"origem"`
	TipoRenda            string `json:"tipo_renda"`
	DataPrevista         string `json:"data_prevista"`
	Status               string `json:"status"` // na criação: prevista ou recebida
	DataRecebimento      string `json:"data_recebimento"`
	ContaID              *int64 `json:"conta_id"`
	Observacoes          string `json:"observacoes"`
}

// validar aplica RN-REC-01 e RN-REC-02.
func (s *Servico) validarReceita(ctx context.Context, e *ReceitaEntrada) error {
	v := validador{}
	e.Descricao = strings.TrimSpace(e.Descricao)
	v.checar(e.Descricao != "", "descricao", "Informe a descrição.")
	v.checar(e.ValorLiquidoCentavos > 0, "valor_liquido_centavos", "O valor líquido deve ser maior que zero.")
	if e.ValorBrutoCentavos == 0 {
		e.ValorBrutoCentavos = e.ValorLiquidoCentavos
	}
	v.checar(e.ValorBrutoCentavos >= e.ValorLiquidoCentavos, "valor_bruto_centavos", "O bruto não pode ser menor que o líquido.")
	v.checar(e.TipoRenda == "fixa" || e.TipoRenda == "variavel", "tipo_renda", "Escolha fixa ou variável.")
	v.checar(dataValida(e.DataPrevista), "data_prevista", "Data inválida.")
	if e.Status == "" {
		e.Status = "prevista"
	}
	v.checar(e.Status == "prevista" || e.Status == "recebida", "status", "Status inválido.")
	if e.Status == "recebida" {
		v.checar(dataValida(e.DataRecebimento), "data_recebimento", "Informe a data de recebimento.")
		v.checar(e.ContaID != nil, "conta_id", "Informe a conta.")
	} else {
		e.DataRecebimento = ""
	}
	if e.ContaID != nil {
		v.checar(contaAtiva(ctx, s.DB, *e.ContaID), "conta_id", "Conta inválida ou inativa.")
	}
	if err := v.erro(); err != nil {
		return err
	}
	var tipo string
	var dono *int64
	err := s.DB.QueryRowContext(ctx, `SELECT tipo, usuario_id FROM categorias WHERE id=?`, e.CategoriaID).Scan(&tipo, &dono)
	if errors.Is(err, sql.ErrNoRows) || tipo != "receita" || (dono != nil && *dono != e.UsuarioID) {
		return errRegra("CATEGORIA_INVALIDA", "A categoria precisa ser de receita e do responsável.")
	}
	return err
}

// competenciaReceita: RN-REC-03.
func competenciaReceita(prevista, recebimento string) string {
	d := prevista
	if recebimento != "" {
		d = recebimento
	}
	x, _ := datas.ParseData(d)
	return x.Competencia().String()
}

func (s *Servico) CriarReceita(ctx context.Context, uid int64, e ReceitaEntrada) (int64, error) {
	if err := s.validarReceita(ctx, &e); err != nil {
		return 0, err
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO receitas (descricao, valor_bruto_centavos, valor_liquido_centavos, usuario_id, categoria_id,
			origem, tipo_renda, data_prevista, data_recebimento, competencia, status, conta_id, observacoes,
			criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			e.Descricao, e.ValorBrutoCentavos, e.ValorLiquidoCentavos, e.UsuarioID, e.CategoriaID, strPtr(e.Origem), e.TipoRenda,
			e.DataPrevista, strPtr(e.DataRecebimento), competenciaReceita(e.DataPrevista, e.DataRecebimento), e.Status, e.ContaID,
			strPtr(e.Observacoes), uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "receitas", id, "criar", nil, e)
	})
	return id, err
}

func (s *Servico) statusReceita(ctx context.Context, id int64) (string, error) {
	var st string
	err := s.DB.QueryRowContext(ctx, `SELECT status FROM receitas WHERE id=? AND excluido_em IS NULL`, id).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNaoEncontrado("Receita")
	}
	return st, err
}

func (s *Servico) AtualizarReceita(ctx context.Context, uid, id int64, e ReceitaEntrada) error {
	st, err := s.statusReceita(ctx, id)
	if err != nil {
		return err
	}
	if st == "cancelada" {
		return errRegra("RECEITA_CANCELADA", "Receita cancelada não pode ser editada.")
	}
	if e.Status == "" {
		e.Status = st
	}
	if err := s.validarReceita(ctx, &e); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE receitas SET descricao=?, valor_bruto_centavos=?, valor_liquido_centavos=?, usuario_id=?,
			categoria_id=?, origem=?, tipo_renda=?, data_prevista=?, data_recebimento=?, competencia=?, status=?, conta_id=?,
			observacoes=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
			e.Descricao, e.ValorBrutoCentavos, e.ValorLiquidoCentavos, e.UsuarioID, e.CategoriaID, strPtr(e.Origem), e.TipoRenda,
			e.DataPrevista, strPtr(e.DataRecebimento), competenciaReceita(e.DataPrevista, e.DataRecebimento), e.Status, e.ContaID,
			strPtr(e.Observacoes), uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "receitas", id, "atualizar", nil, e)
	})
}

type ReceberEntrada struct {
	DataRecebimento      string `json:"data_recebimento"`
	ContaID              int64  `json:"conta_id"`
	ValorLiquidoCentavos int64  `json:"valor_liquido_centavos"` // opcional: ajuste do valor final
}

// Receber: prevista → recebida (RN-REC-02).
func (s *Servico) ReceberReceita(ctx context.Context, uid, id int64, e ReceberEntrada) error {
	st, err := s.statusReceita(ctx, id)
	if err != nil {
		return err
	}
	if st != "prevista" {
		return errRegra("STATUS_INVALIDO", "Só receitas previstas podem ser recebidas.")
	}
	v := validador{}
	v.checar(dataValida(e.DataRecebimento), "data_recebimento", "Data inválida.")
	v.checar(contaAtiva(ctx, s.DB, e.ContaID), "conta_id", "Conta inválida ou inativa.")
	v.checar(e.ValorLiquidoCentavos >= 0, "valor_liquido_centavos", "Valor inválido.")
	if err := v.erro(); err != nil {
		return err
	}
	comp, _ := datas.ParseData(e.DataRecebimento)
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE receitas SET status='recebida', data_recebimento=?, conta_id=?, competencia=?,
			valor_liquido_centavos = CASE WHEN ?>0 THEN ? ELSE valor_liquido_centavos END,
			valor_bruto_centavos = MAX(valor_bruto_centavos, CASE WHEN ?>0 THEN ? ELSE valor_liquido_centavos END),
			atualizado_por=?, atualizado_em=? WHERE id=?`,
			e.DataRecebimento, e.ContaID, comp.Competencia().String(), e.ValorLiquidoCentavos, e.ValorLiquidoCentavos,
			e.ValorLiquidoCentavos, e.ValorLiquidoCentavos, uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "receitas", id, "receber", nil, e)
	})
}

func (s *Servico) DesfazerRecebimento(ctx context.Context, uid, id int64) error {
	st, err := s.statusReceita(ctx, id)
	if err != nil {
		return err
	}
	if st != "recebida" {
		return errRegra("STATUS_INVALIDO", "A receita não está recebida.")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE receitas SET status='prevista', data_recebimento=NULL, competencia=substr(data_prevista,1,7),
			atualizado_por=?, atualizado_em=? WHERE id=?`, uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "receitas", id, "atualizar", map[string]string{"status": "recebida"}, map[string]string{"status": "prevista"})
	})
}

func (s *Servico) CancelarReceita(ctx context.Context, uid, id int64) error {
	if _, err := s.statusReceita(ctx, id); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE receitas SET status='cancelada', data_recebimento=NULL, competencia=substr(data_prevista,1,7),
			atualizado_por=?, atualizado_em=? WHERE id=?`, uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "receitas", id, "atualizar", nil, map[string]string{"status": "cancelada"})
	})
}

func (s *Servico) ExcluirReceita(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "receitas", id)
}
