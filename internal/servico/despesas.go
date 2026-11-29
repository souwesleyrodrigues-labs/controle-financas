package servico

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"financas/internal/datas"
	"financas/internal/dinheiro"
)

type Despesa struct {
	ID                    int64   `json:"id"`
	Descricao             string  `json:"descricao"`
	ValorCentavos         int64   `json:"valor_centavos"`
	CategoriaID           int64   `json:"categoria_id"`
	CategoriaNome         string  `json:"categoria_nome"`
	TipoDespesa           string  `json:"tipo_despesa"`
	PagoPorUsuarioID      int64   `json:"pago_por_usuario_id"`
	Natureza              string  `json:"natureza"`
	BeneficiarioUsuarioID *int64  `json:"beneficiario_usuario_id"`
	DataCompra            *string `json:"data_compra"`
	Competencia           string  `json:"competencia"`
	DataVencimento        *string `json:"data_vencimento"`
	DataPagamento         *string `json:"data_pagamento"`
	FormaPagamento        string  `json:"forma_pagamento"`
	ContaID               *int64  `json:"conta_id"`
	Status                string  `json:"status"`
	StatusExibido         string  `json:"status_exibido"`
	GrupoParcelamento     *string `json:"grupo_parcelamento"`
	ParcelaNumero         *int    `json:"parcela_numero"`
	ParcelaTotal          *int    `json:"parcela_total"`
	RecorrenciaID         *int64  `json:"recorrencia_id"`
	Observacoes           *string `json:"observacoes"`
}

type FiltroDespesas struct {
	Competencia string
	Status      string
	PagoPor     int64
	CategoriaID int64
}

func (s *Servico) Despesas(ctx context.Context, f FiltroDespesas) ([]Despesa, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.descricao, d.valor_centavos, d.categoria_id,
		CASE WHEN p.id IS NULL THEN c.nome ELSE p.nome || ' › ' || c.nome END,
		d.tipo_despesa, d.pago_por_usuario_id, d.natureza, d.beneficiario_usuario_id, d.data_compra, d.competencia, d.data_vencimento,
		d.data_pagamento, d.forma_pagamento, d.conta_id, d.status, d.grupo_parcelamento, d.parcela_numero, d.parcela_total, d.observacoes, d.recorrencia_id
		FROM despesas d JOIN categorias c ON c.id=d.categoria_id LEFT JOIN categorias p ON p.id=c.categoria_pai_id
		WHERE d.excluido_em IS NULL AND (?='' OR d.competencia=?) AND (?='' OR d.status=?) AND (?=0 OR d.pago_por_usuario_id=?)
		  AND (?=0 OR d.categoria_id=? OR c.categoria_pai_id=?)
		ORDER BY COALESCE(d.data_vencimento, d.data_compra, d.competencia) DESC, d.id DESC`,
		f.Competencia, f.Competencia, f.Status, f.Status, f.PagoPor, f.PagoPor, f.CategoriaID, f.CategoriaID, f.CategoriaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hoje := s.hoje().String()
	out := []Despesa{}
	for rows.Next() {
		var d Despesa
		if err := rows.Scan(&d.ID, &d.Descricao, &d.ValorCentavos, &d.CategoriaID, &d.CategoriaNome, &d.TipoDespesa, &d.PagoPorUsuarioID,
			&d.Natureza, &d.BeneficiarioUsuarioID, &d.DataCompra, &d.Competencia, &d.DataVencimento, &d.DataPagamento,
			&d.FormaPagamento, &d.ContaID, &d.Status, &d.GrupoParcelamento, &d.ParcelaNumero, &d.ParcelaTotal, &d.Observacoes, &d.RecorrenciaID); err != nil {
			return nil, err
		}
		d.StatusExibido = d.Status
		if d.Status == "pendente" && d.DataVencimento != nil && *d.DataVencimento < hoje {
			d.StatusExibido = "atrasada"
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type DespesaEntrada struct {
	Descricao             string `json:"descricao"`
	ValorCentavos         int64  `json:"valor_centavos"`
	CategoriaID           int64  `json:"categoria_id"`
	TipoDespesa           string `json:"tipo_despesa"`
	PagoPorUsuarioID      int64  `json:"pago_por_usuario_id"`
	Natureza              string `json:"natureza"`
	BeneficiarioUsuarioID *int64 `json:"beneficiario_usuario_id"`
	DataCompra            string `json:"data_compra"`
	Competencia           string `json:"competencia"`
	DataVencimento        string `json:"data_vencimento"`
	FormaPagamento        string `json:"forma_pagamento"`
	ContaID               *int64 `json:"conta_id"`
	Status                string `json:"status"`
	DataPagamento         string `json:"data_pagamento"`
	NumParcelas           int    `json:"num_parcelas"` // ≥ 2 gera carnê (RN-DES-05), só na criação
	Observacoes           string `json:"observacoes"`
}

const formasDespesa = "|pix|boleto|debito|dinheiro|transferencia|debito_automatico|outro|"

func (s *Servico) validarDespesa(ctx context.Context, e *DespesaEntrada) error {
	if e.FormaPagamento == "cartao_credito" || e.FormaPagamento == "credito" {
		return errRegra("DESPESA_FORMA_CARTAO", "Compras no cartão de crédito são lançadas em compras de cartão.")
	}
	v := validador{}
	e.Descricao = strings.TrimSpace(e.Descricao)
	v.checar(e.Descricao != "", "descricao", "Informe a descrição.")
	v.checar(e.ValorCentavos > 0, "valor_centavos", "O valor deve ser maior que zero.")
	v.checar(strings.Contains("|fixa|variavel|eventual|", "|"+e.TipoDespesa+"|") && e.TipoDespesa != "", "tipo_despesa", "Tipo inválido.")
	v.checar(strings.Contains(formasDespesa, "|"+e.FormaPagamento+"|") && e.FormaPagamento != "", "forma_pagamento", "Forma de pagamento inválida.")
	// RN-DES-02
	if e.Natureza == "individual" {
		v.checar(e.BeneficiarioUsuarioID != nil, "beneficiario_usuario_id", "Informe o beneficiário.")
	} else {
		v.checar(e.Natureza == "compartilhada", "natureza", "Natureza inválida.")
		e.BeneficiarioUsuarioID = nil
	}
	v.checar(e.DataCompra == "" || dataValida(e.DataCompra), "data_compra", "Data inválida.")
	v.checar(e.DataVencimento == "" || dataValida(e.DataVencimento), "data_vencimento", "Data inválida.")
	// RN-DES-03: competência padrão
	if e.Competencia == "" {
		switch {
		case e.DataVencimento != "":
			e.Competencia = e.DataVencimento[:7]
		case e.DataCompra != "":
			e.Competencia = e.DataCompra[:7]
		default:
			e.Competencia = s.hoje().Competencia().String()
		}
	}
	v.checar(compValida(e.Competencia), "competencia", "Competência inválida.")
	if e.Status == "" {
		e.Status = "pendente"
	}
	v.checar(e.Status == "pendente" || e.Status == "paga", "status", "Status inválido.")
	if e.Status == "paga" {
		v.checar(dataValida(e.DataPagamento), "data_pagamento", "Informe a data de pagamento.")
		v.checar(e.ContaID != nil, "conta_id", "Informe a conta.")
	} else {
		e.DataPagamento = ""
	}
	if e.ContaID != nil {
		v.checar(contaAtiva(ctx, s.DB, *e.ContaID), "conta_id", "Conta inválida ou inativa.")
	}
	if e.NumParcelas > 1 {
		v.checar(e.NumParcelas <= 120, "num_parcelas", "Máximo de 120 parcelas.")
		v.checar(e.DataVencimento != "", "data_vencimento", "Parcelamento exige o vencimento da primeira parcela.")
	}
	if err := v.erro(); err != nil {
		return err
	}
	var tipo string
	err := s.DB.QueryRowContext(ctx, `SELECT tipo FROM categorias WHERE id=? AND ativa=1`, e.CategoriaID).Scan(&tipo)
	if errors.Is(err, sql.ErrNoRows) || tipo != "despesa" {
		return errRegra("CATEGORIA_INVALIDA", "Escolha uma categoria de despesa ativa.")
	}
	return err
}

func novoGrupo() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// CriarDespesa cria uma despesa avulsa ou N parcelas de carnê (RN-DES-05). Retorna os ids.
func (s *Servico) CriarDespesa(ctx context.Context, uid int64, e DespesaEntrada) ([]int64, error) {
	if err := s.validarDespesa(ctx, &e); err != nil {
		return nil, err
	}
	n := max(e.NumParcelas, 1)
	valores := []int64{e.ValorCentavos}
	var grupo *string
	if n > 1 {
		valores = dinheiro.Parcelar(e.ValorCentavos, n)
		g := novoGrupo()
		grupo = &g
	}
	var ids []int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		venc1, _ := datas.ParseData(e.DataVencimento)
		for k := 0; k < n; k++ {
			venc, comp, status, dataPag := e.DataVencimento, e.Competencia, e.Status, e.DataPagamento
			var num, tot *int
			desc := e.Descricao
			if n > 1 {
				vk := venc1.AddMeses(k)
				venc, comp = vk.String(), vk.Competencia().String()
				if k > 0 {
					status, dataPag = "pendente", ""
				}
				kk, nn := k+1, n
				num, tot = &kk, &nn
			}
			r, err := tx.ExecContext(ctx, `INSERT INTO despesas (descricao, valor_centavos, categoria_id, tipo_despesa, pago_por_usuario_id,
				natureza, beneficiario_usuario_id, data_compra, competencia, data_vencimento, data_pagamento, forma_pagamento, conta_id,
				status, grupo_parcelamento, parcela_numero, parcela_total, observacoes, criado_por, atualizado_por, criado_em, atualizado_em)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				desc, valores[k], e.CategoriaID, e.TipoDespesa, e.PagoPorUsuarioID, e.Natureza, e.BeneficiarioUsuarioID,
				strPtr(e.DataCompra), comp, strPtr(venc), strPtr(dataPag), e.FormaPagamento, e.ContaID, status, grupo, num, tot,
				strPtr(e.Observacoes), uid, uid, s.agora(), s.agora())
			if err != nil {
				return err
			}
			id, _ := r.LastInsertId()
			ids = append(ids, id)
			if err := s.auditar(ctx, tx, uid, "despesas", id, "criar", nil, e); err != nil {
				return err
			}
		}
		return nil
	})
	return ids, err
}

func (s *Servico) statusDespesa(ctx context.Context, id int64) (string, error) {
	var st string
	err := s.DB.QueryRowContext(ctx, `SELECT status FROM despesas WHERE id=? AND excluido_em IS NULL`, id).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNaoEncontrado("Despesa")
	}
	return st, err
}

func (s *Servico) AtualizarDespesa(ctx context.Context, uid, id int64, e DespesaEntrada) error {
	st, err := s.statusDespesa(ctx, id)
	if err != nil {
		return err
	}
	if st == "cancelada" {
		return errRegra("DESPESA_CANCELADA", "Despesa cancelada não pode ser editada.")
	}
	if e.Status == "" {
		e.Status = st
	}
	e.NumParcelas = 0
	if err := s.validarDespesa(ctx, &e); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE despesas SET descricao=?, valor_centavos=?, categoria_id=?, tipo_despesa=?, pago_por_usuario_id=?,
			natureza=?, beneficiario_usuario_id=?, data_compra=?, competencia=?, data_vencimento=?, data_pagamento=?, forma_pagamento=?,
			conta_id=?, status=?, observacoes=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
			e.Descricao, e.ValorCentavos, e.CategoriaID, e.TipoDespesa, e.PagoPorUsuarioID, e.Natureza, e.BeneficiarioUsuarioID,
			strPtr(e.DataCompra), e.Competencia, strPtr(e.DataVencimento), strPtr(e.DataPagamento), e.FormaPagamento, e.ContaID,
			e.Status, strPtr(e.Observacoes), uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "despesas", id, "atualizar", nil, e)
	})
}

type PagarEntrada struct {
	DataPagamento string `json:"data_pagamento"`
	ContaID       int64  `json:"conta_id"`
}

// PagarDespesa: pendente → paga (RN-DES-06).
func (s *Servico) PagarDespesa(ctx context.Context, uid, id int64, e PagarEntrada) error {
	st, err := s.statusDespesa(ctx, id)
	if err != nil {
		return err
	}
	if st != "pendente" {
		return errRegra("STATUS_INVALIDO", "Só despesas pendentes podem ser pagas.")
	}
	v := validador{}
	v.checar(dataValida(e.DataPagamento), "data_pagamento", "Data inválida.")
	v.checar(contaAtiva(ctx, s.DB, e.ContaID), "conta_id", "Conta inválida ou inativa.")
	if err := v.erro(); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE despesas SET status='paga', data_pagamento=?, conta_id=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
			e.DataPagamento, e.ContaID, uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "despesas", id, "pagar", nil, e)
	})
}

func (s *Servico) DesfazerPagamento(ctx context.Context, uid, id int64) error {
	st, err := s.statusDespesa(ctx, id)
	if err != nil {
		return err
	}
	if st != "paga" {
		return errRegra("STATUS_INVALIDO", "A despesa não está paga.")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE despesas SET status='pendente', data_pagamento=NULL, atualizado_por=?, atualizado_em=? WHERE id=?`,
			uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "despesas", id, "atualizar", map[string]string{"status": "paga"}, map[string]string{"status": "pendente"})
	})
}

func (s *Servico) CancelarDespesa(ctx context.Context, uid, id int64) error {
	if _, err := s.statusDespesa(ctx, id); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE despesas SET status='cancelada', data_pagamento=NULL, atualizado_por=?, atualizado_em=? WHERE id=?`,
			uid, s.agora(), id)
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "despesas", id, "atualizar", nil, map[string]string{"status": "cancelada"})
	})
}

func (s *Servico) ExcluirDespesa(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "despesas", id)
}
