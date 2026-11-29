package servico

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	"financas/internal/datas"
	"financas/internal/dominio/cartao"
	"financas/internal/dominio/recorrencia"
)

// ---------- leitura do modelo ----------

// rec é o modelo como está no banco, usado na geração e na edição.
type rec struct {
	id, valor, categoriaID, usuarioID, criadoPor int64
	alvo, descricao, frequencia, dataInicio      string
	valorBruto, beneficiario, contaID, cartaoID  *int64
	dia                                          int
	mes                                          *int
	dataFim, natureza, tipoRenda, tipoDespesa    *string
	formaPagamento, origem, observacoes          *string
	ativa                                        bool
	excluida                                     bool
}

const colunasRec = `id, alvo, descricao, valor_centavos, valor_bruto_centavos, frequencia, dia, mes, data_inicio, data_fim,
	categoria_id, usuario_id, natureza, beneficiario_usuario_id, tipo_renda, tipo_despesa, forma_pagamento, conta_id, cartao_id,
	origem, ativa, observacoes, criado_por, excluido_em IS NOT NULL`

func scanRec(sc interface{ Scan(...any) error }) (rec, error) {
	var r rec
	err := sc.Scan(&r.id, &r.alvo, &r.descricao, &r.valor, &r.valorBruto, &r.frequencia, &r.dia, &r.mes, &r.dataInicio, &r.dataFim,
		&r.categoriaID, &r.usuarioID, &r.natureza, &r.beneficiario, &r.tipoRenda, &r.tipoDespesa, &r.formaPagamento, &r.contaID,
		&r.cartaoID, &r.origem, &r.ativa, &r.observacoes, &r.criadoPor, &r.excluida)
	return r, err
}

func carregarRec(ctx context.Context, q querier, id int64) (rec, error) {
	r, err := scanRec(q.QueryRowContext(ctx, `SELECT `+colunasRec+` FROM recorrencias WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && r.excluida) {
		return r, errNaoEncontrado("Recorrência")
	}
	return r, err
}

func (r rec) modelo() recorrencia.Modelo {
	m := recorrencia.Modelo{Mensal: r.frequencia == "mensal", Dia: r.dia, Mes: deref(r.mes)}
	m.Inicio, _ = datas.ParseData(r.dataInicio)
	if r.dataFim != nil {
		f, _ := datas.ParseData(*r.dataFim)
		m.Fim = &f
	}
	return m
}

func (r rec) tabela() string {
	switch r.alvo {
	case "receita":
		return "receitas"
	case "despesa":
		return "despesas"
	}
	return "compras_cartao"
}

// ---------- listagem ----------

type Recorrencia struct {
	ID                    int64   `json:"id"`
	Alvo                  string  `json:"alvo"`
	Descricao             string  `json:"descricao"`
	ValorCentavos         int64   `json:"valor_centavos"`
	ValorBrutoCentavos    *int64  `json:"valor_bruto_centavos"`
	Frequencia            string  `json:"frequencia"`
	Dia                   int     `json:"dia"`
	Mes                   *int    `json:"mes"`
	DataInicio            string  `json:"data_inicio"`
	DataFim               *string `json:"data_fim"`
	CategoriaID           int64   `json:"categoria_id"`
	CategoriaNome         string  `json:"categoria_nome"`
	UsuarioID             int64   `json:"usuario_id"`
	Natureza              *string `json:"natureza"`
	BeneficiarioUsuarioID *int64  `json:"beneficiario_usuario_id"`
	TipoRenda             *string `json:"tipo_renda"`
	TipoDespesa           *string `json:"tipo_despesa"`
	FormaPagamento        *string `json:"forma_pagamento"`
	ContaID               *int64  `json:"conta_id"`
	CartaoID              *int64  `json:"cartao_id"`
	CartaoNome            *string `json:"cartao_nome"`
	Origem                *string `json:"origem"`
	Ativa                 bool    `json:"ativa"`
	Encerrada             bool    `json:"encerrada"` // data_fim já passou
	Observacoes           *string `json:"observacoes"`
	CustoMensalCentavos   int64   `json:"custo_mensal_centavos"`
	ProximaOcorrencia     *string `json:"proxima_ocorrencia"`
	OcorrenciasGeradas    int     `json:"ocorrencias_geradas"`
}

type ListaRecorrencias struct {
	Itens                 []Recorrencia `json:"itens"`
	RendaMensalCentavos   int64         `json:"renda_mensal_centavos"`   // receitas ativas, custo mensal equivalente
	DespesaMensalCentavos int64         `json:"despesa_mensal_centavos"` // despesas + cartão ativos
}

func (s *Servico) Recorrencias(ctx context.Context) (ListaRecorrencias, error) {
	out := ListaRecorrencias{Itens: []Recorrencia{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.alvo, r.descricao, r.valor_centavos, r.valor_bruto_centavos, r.frequencia, r.dia, r.mes,
		r.data_inicio, r.data_fim, r.categoria_id, CASE WHEN p.id IS NULL THEN c.nome ELSE p.nome || ' › ' || c.nome END,
		r.usuario_id, r.natureza, r.beneficiario_usuario_id, r.tipo_renda, r.tipo_despesa, r.forma_pagamento, r.conta_id, r.cartao_id,
		ct.nome, r.origem, r.ativa, r.observacoes,
		(SELECT COUNT(*) FROM receitas x WHERE x.recorrencia_id=r.id AND x.excluido_em IS NULL)
		+ (SELECT COUNT(*) FROM despesas x WHERE x.recorrencia_id=r.id AND x.excluido_em IS NULL)
		+ (SELECT COUNT(*) FROM compras_cartao x WHERE x.recorrencia_id=r.id AND x.excluido_em IS NULL)
		FROM recorrencias r JOIN categorias c ON c.id=r.categoria_id LEFT JOIN categorias p ON p.id=c.categoria_pai_id
		LEFT JOIN cartoes ct ON ct.id=r.cartao_id
		WHERE r.excluido_em IS NULL ORDER BY r.ativa DESC, r.alvo, r.dia, r.descricao`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	hoje := s.hoje()
	for rows.Next() {
		var r Recorrencia
		if err := rows.Scan(&r.ID, &r.Alvo, &r.Descricao, &r.ValorCentavos, &r.ValorBrutoCentavos, &r.Frequencia, &r.Dia, &r.Mes,
			&r.DataInicio, &r.DataFim, &r.CategoriaID, &r.CategoriaNome, &r.UsuarioID, &r.Natureza, &r.BeneficiarioUsuarioID,
			&r.TipoRenda, &r.TipoDespesa, &r.FormaPagamento, &r.ContaID, &r.CartaoID, &r.CartaoNome, &r.Origem, &r.Ativa,
			&r.Observacoes, &r.OcorrenciasGeradas); err != nil {
			return out, err
		}
		m := rec{frequencia: r.Frequencia, dia: r.Dia, mes: r.Mes, dataInicio: r.DataInicio, dataFim: r.DataFim}.modelo()
		r.CustoMensalCentavos = recorrencia.CustoMensal(r.ValorCentavos, m.Mensal)
		r.Encerrada = m.Fim != nil && m.Fim.Antes(hoje)
		if p, ok := m.Proxima(hoje); ok && r.Ativa {
			x := p.Data.String()
			r.ProximaOcorrencia = &x
		}
		if r.Ativa && !r.Encerrada {
			if r.Alvo == "receita" {
				out.RendaMensalCentavos += r.CustoMensalCentavos
			} else {
				out.DespesaMensalCentavos += r.CustoMensalCentavos
			}
		}
		out.Itens = append(out.Itens, r)
	}
	return out, rows.Err()
}

// ---------- criação e edição ----------

type RecorrenciaEntrada struct {
	Alvo                  string `json:"alvo"`
	Descricao             string `json:"descricao"`
	ValorCentavos         int64  `json:"valor_centavos"`
	ValorBrutoCentavos    int64  `json:"valor_bruto_centavos"`
	Frequencia            string `json:"frequencia"`
	Dia                   int    `json:"dia"`
	Mes                   int    `json:"mes"`
	DataInicio            string `json:"data_inicio"`
	DataFim               string `json:"data_fim"`
	CategoriaID           int64  `json:"categoria_id"`
	UsuarioID             int64  `json:"usuario_id"` // receita: dono; demais: quem paga
	Natureza              string `json:"natureza"`
	BeneficiarioUsuarioID *int64 `json:"beneficiario_usuario_id"`
	TipoRenda             string `json:"tipo_renda"`
	TipoDespesa           string `json:"tipo_despesa"`
	FormaPagamento        string `json:"forma_pagamento"`
	ContaID               *int64 `json:"conta_id"`
	CartaoID              *int64 `json:"cartao_id"`
	Origem                string `json:"origem"`
	Observacoes           string `json:"observacoes"`
	Ativa                 *bool  `json:"ativa"`
	AplicarFuturas        bool   `json:"aplicar_futuras"` // só na edição (RN-RCR-03)
}

// validarRecorrencia normaliza a entrada e zera os campos que não valem para o alvo.
func (s *Servico) validarRecorrencia(ctx context.Context, e *RecorrenciaEntrada) error {
	if e.Alvo == "despesa" && (e.FormaPagamento == "cartao_credito" || e.FormaPagamento == "credito") {
		return errRegra("DESPESA_FORMA_CARTAO", "Recorrências no cartão de crédito usam o tipo cartão.")
	}
	v := validador{}
	e.Descricao = strings.TrimSpace(e.Descricao)
	v.checar(e.Alvo == "receita" || e.Alvo == "despesa" || e.Alvo == "compra_cartao", "alvo", "Tipo inválido.")
	v.checar(e.Descricao != "", "descricao", "Informe a descrição.")
	v.checar(e.ValorCentavos > 0, "valor_centavos", "O valor deve ser maior que zero.")
	if e.Frequencia == "" {
		e.Frequencia = "mensal"
	}
	v.checar(e.Frequencia == "mensal" || e.Frequencia == "anual", "frequencia", "Frequência inválida.")
	v.checar(e.Dia >= 1 && e.Dia <= 31, "dia", "Dia entre 1 e 31.")
	if e.Frequencia == "anual" {
		v.checar(e.Mes >= 1 && e.Mes <= 12, "mes", "Informe o mês.")
	} else {
		e.Mes = 0
	}
	v.checar(dataValida(e.DataInicio), "data_inicio", "Data inválida.")
	if e.DataFim != "" {
		v.checar(dataValida(e.DataFim), "data_fim", "Data inválida.")
		v.checar(e.DataFim >= e.DataInicio, "data_fim", "O fim deve ser depois do início.")
	}
	v.checar(existe(ctx, s.DB, `SELECT 1 FROM usuarios WHERE id=? AND ativo=1`, e.UsuarioID), "usuario_id", "Escolha a pessoa.")
	if e.ContaID != nil {
		v.checar(contaAtiva(ctx, s.DB, *e.ContaID), "conta_id", "Conta inválida ou inativa.")
	}
	switch e.Alvo {
	case "receita":
		v.checar(e.TipoRenda == "fixa" || e.TipoRenda == "variavel", "tipo_renda", "Escolha fixa ou variável.")
		if e.ValorBrutoCentavos != 0 {
			v.checar(e.ValorBrutoCentavos >= e.ValorCentavos, "valor_bruto_centavos", "O bruto não pode ser menor que o líquido.")
		}
		e.Natureza, e.BeneficiarioUsuarioID, e.TipoDespesa, e.FormaPagamento, e.CartaoID = "", nil, "", "", nil
	case "despesa", "compra_cartao":
		if e.Natureza == "" {
			e.Natureza = "compartilhada"
		}
		if e.Natureza == "individual" {
			v.checar(e.BeneficiarioUsuarioID != nil, "beneficiario_usuario_id", "Informe o beneficiário.")
		} else {
			v.checar(e.Natureza == "compartilhada", "natureza", "Natureza inválida.")
			e.BeneficiarioUsuarioID = nil
		}
		e.TipoRenda, e.ValorBrutoCentavos, e.Origem = "", 0, ""
		if e.Alvo == "despesa" {
			v.checar(strings.Contains("|fixa|variavel|eventual|", "|"+e.TipoDespesa+"|") && e.TipoDespesa != "", "tipo_despesa", "Tipo inválido.")
			v.checar(strings.Contains(formasDespesa, "|"+e.FormaPagamento+"|") && e.FormaPagamento != "", "forma_pagamento", "Forma de pagamento inválida.")
			e.CartaoID = nil
		} else {
			v.checar(e.CartaoID != nil && existe(ctx, s.DB, `SELECT 1 FROM cartoes WHERE id=? AND excluido_em IS NULL`, deref(e.CartaoID)),
				"cartao_id", "Escolha o cartão.")
			e.TipoDespesa, e.FormaPagamento, e.ContaID = "", "", nil
		}
	}
	if err := v.erro(); err != nil {
		return err
	}
	var tipo string
	var dono *int64
	err := s.DB.QueryRowContext(ctx, `SELECT tipo, usuario_id FROM categorias WHERE id=? AND ativa=1`, e.CategoriaID).Scan(&tipo, &dono)
	quer := "despesa"
	if e.Alvo == "receita" {
		quer = "receita"
	}
	if errors.Is(err, sql.ErrNoRows) || tipo != quer || (quer == "receita" && dono != nil && *dono != e.UsuarioID) {
		return errRegra("CATEGORIA_INVALIDA", "Escolha uma categoria compatível com o tipo e a pessoa.")
	}
	if e.Ativa == nil {
		a := true
		e.Ativa = &a
	}
	return err
}

func intPtr(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

func int64Ptr(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

type RecorrenciaCriada struct {
	ID      int64 `json:"id"`
	Geradas int   `json:"geradas"`
}

func (s *Servico) CriarRecorrencia(ctx context.Context, uid int64, e RecorrenciaEntrada) (RecorrenciaCriada, error) {
	var out RecorrenciaCriada
	if err := s.validarRecorrencia(ctx, &e); err != nil {
		return out, err
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO recorrencias (alvo, descricao, valor_centavos, valor_bruto_centavos, frequencia, dia, mes,
			data_inicio, data_fim, categoria_id, usuario_id, natureza, beneficiario_usuario_id, tipo_renda, tipo_despesa, forma_pagamento,
			conta_id, cartao_id, origem, ativa, observacoes, criado_por, atualizado_por, criado_em, atualizado_em)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			e.Alvo, e.Descricao, e.ValorCentavos, int64Ptr(e.ValorBrutoCentavos), e.Frequencia, e.Dia, intPtr(e.Mes), e.DataInicio,
			strPtr(e.DataFim), e.CategoriaID, e.UsuarioID, strPtr(e.Natureza), e.BeneficiarioUsuarioID, strPtr(e.TipoRenda),
			strPtr(e.TipoDespesa), strPtr(e.FormaPagamento), e.ContaID, e.CartaoID, strPtr(e.Origem), *e.Ativa, strPtr(e.Observacoes),
			uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		out.ID, _ = r.LastInsertId()
		if err := s.auditar(ctx, tx, uid, "recorrencias", out.ID, "criar", nil, e); err != nil {
			return err
		}
		m, err := carregarRec(ctx, tx, out.ID)
		if err != nil {
			return err
		}
		out.Geradas, err = s.gerarModelo(ctx, tx, uid, m)
		return err
	})
	return out, err
}

// AtualizarRecorrencia afeta o que ainda não foi gerado. Com AplicarFuturas,
// atualiza também as ocorrências prevista/pendente com data ≥ hoje (RN-RCR-03).
func (s *Servico) AtualizarRecorrencia(ctx context.Context, uid, id int64, e RecorrenciaEntrada) (RecorrenciaCriada, error) {
	out := RecorrenciaCriada{ID: id}
	atual, err := carregarRec(ctx, s.DB, id)
	if err != nil {
		return out, err
	}
	e.Alvo = atual.alvo // o alvo não muda
	if err := s.validarRecorrencia(ctx, &e); err != nil {
		return out, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE recorrencias SET descricao=?, valor_centavos=?, valor_bruto_centavos=?, frequencia=?, dia=?, mes=?,
			data_inicio=?, data_fim=?, categoria_id=?, usuario_id=?, natureza=?, beneficiario_usuario_id=?, tipo_renda=?, tipo_despesa=?,
			forma_pagamento=?, conta_id=?, cartao_id=?, origem=?, ativa=?, observacoes=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
			e.Descricao, e.ValorCentavos, int64Ptr(e.ValorBrutoCentavos), e.Frequencia, e.Dia, intPtr(e.Mes), e.DataInicio, strPtr(e.DataFim),
			e.CategoriaID, e.UsuarioID, strPtr(e.Natureza), e.BeneficiarioUsuarioID, strPtr(e.TipoRenda), strPtr(e.TipoDespesa),
			strPtr(e.FormaPagamento), e.ContaID, e.CartaoID, strPtr(e.Origem), *e.Ativa, strPtr(e.Observacoes), uid, s.agora(), id)
		if err != nil {
			return err
		}
		if err := s.auditar(ctx, tx, uid, "recorrencias", id, "atualizar", nil, e); err != nil {
			return err
		}
		novo, err := carregarRec(ctx, tx, id)
		if err != nil {
			return err
		}
		if e.AplicarFuturas {
			if err := s.aplicarFuturas(ctx, tx, uid, novo, false); err != nil {
				return err
			}
		}
		out.Geradas, err = s.gerarModelo(ctx, tx, uid, novo)
		return err
	})
	return out, err
}

func (s *Servico) AtivarRecorrencia(ctx context.Context, uid, id int64, ativa bool) error {
	if _, err := carregarRec(ctx, s.DB, id); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE recorrencias SET ativa=?, atualizado_por=?, atualizado_em=? WHERE id=?`, ativa, uid, s.agora(), id); err != nil {
			return err
		}
		if err := s.auditar(ctx, tx, uid, "recorrencias", id, "atualizar", nil, map[string]bool{"ativa": ativa}); err != nil {
			return err
		}
		if !ativa {
			return nil
		}
		m, err := carregarRec(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = s.gerarModelo(ctx, tx, uid, m)
		return err
	})
}

// ExcluirRecorrencia: exclusão lógica do modelo. O histórico fica; com cancelarFuturas,
// as ocorrências pendentes com data ≥ hoje são canceladas.
func (s *Servico) ExcluirRecorrencia(ctx context.Context, uid, id int64, cancelarFuturas bool) error {
	r, err := carregarRec(ctx, s.DB, id)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE recorrencias SET excluido_em=?, excluido_por=?, atualizado_em=?, atualizado_por=? WHERE id=?`,
			s.agora(), uid, s.agora(), uid, id); err != nil {
			return err
		}
		if cancelarFuturas {
			if err := s.aplicarFuturas(ctx, tx, uid, r, true); err != nil {
				return err
			}
		}
		return s.auditar(ctx, tx, uid, "recorrencias", id, "excluir", nil, map[string]bool{"cancelar_futuras": cancelarFuturas})
	})
}

// aplicarFuturas propaga o modelo às ocorrências prevista/pendente com data ≥ hoje.
// Ocorrências que o modelo não prevê mais (fim antecipado, mês trocado, desativado
// ou cancelarTudo) são canceladas; compras de cartão só mudam se a fatura não fechou.
func (s *Servico) aplicarFuturas(ctx context.Context, tx *sql.Tx, uid int64, r rec, cancelarTudo bool) error {
	hoje := s.hoje().String()
	m := r.modelo()
	var colData, filtro string
	switch r.alvo {
	case "receita":
		colData, filtro = "data_prevista", "status='prevista'"
	case "despesa":
		colData, filtro = "data_vencimento", "status='pendente'"
	default:
		colData, filtro = "data_compra", "1=1"
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, recorrencia_competencia FROM `+r.tabela()+`
		WHERE recorrencia_id=? AND excluido_em IS NULL AND `+filtro+` AND `+colData+` >= ?`, r.id, hoje)
	if err != nil {
		return err
	}
	type alvo struct {
		id   int64
		vaga string
	}
	var alvos []alvo
	for rows.Next() {
		var a alvo
		if err := rows.Scan(&a.id, &a.vaga); err != nil {
			rows.Close()
			return err
		}
		alvos = append(alvos, a)
	}
	rows.Close()

	for _, a := range alvos {
		vaga, _ := datas.ParseCompetencia(a.vaga)
		o, prevista := m.NaVaga(vaga)
		manter := prevista && r.ativa && !cancelarTudo
		switch r.alvo {
		case "receita":
			if !manter {
				_, err = tx.ExecContext(ctx, `UPDATE receitas SET status='cancelada', atualizado_por=?, atualizado_em=? WHERE id=?`, uid, s.agora(), a.id)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE receitas SET descricao=?, valor_liquido_centavos=?, valor_bruto_centavos=?, usuario_id=?,
					categoria_id=?, origem=?, tipo_renda=?, data_prevista=?, competencia=?, conta_id=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
					r.descricao, r.valor, brutoOu(r), r.usuarioID, r.categoriaID, r.origem, r.tipoRenda, o.Data.String(),
					o.Data.Competencia().String(), r.contaID, uid, s.agora(), a.id)
			}
		case "despesa":
			if !manter {
				_, err = tx.ExecContext(ctx, `UPDATE despesas SET status='cancelada', atualizado_por=?, atualizado_em=? WHERE id=?`, uid, s.agora(), a.id)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE despesas SET descricao=?, valor_centavos=?, categoria_id=?, tipo_despesa=?, pago_por_usuario_id=?,
					natureza=?, beneficiario_usuario_id=?, data_vencimento=?, competencia=?, forma_pagamento=?, conta_id=?,
					atualizado_por=?, atualizado_em=? WHERE id=?`,
					r.descricao, r.valor, r.categoriaID, r.tipoDespesa, r.usuarioID, r.natureza, r.beneficiario, o.Data.String(),
					o.Data.Competencia().String(), r.formaPagamento, r.contaID, uid, s.agora(), a.id)
			}
		default:
			trav, err2 := s.compraTravada(ctx, tx, a.id)
			if err2 != nil {
				return err2
			}
			if trav {
				continue
			}
			if !manter {
				_, err = tx.ExecContext(ctx, `UPDATE compras_cartao SET excluido_em=?, excluido_por=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
					s.agora(), uid, uid, s.agora(), a.id)
			} else {
				err = s.reescreverCompra(ctx, tx, uid, a.id, r, o.Data)
			}
		}
		if err != nil {
			return err
		}
		acao := "atualizar"
		if !manter && r.alvo == "compra_cartao" {
			acao = "excluir"
		}
		if err := s.auditar(ctx, tx, uid, r.tabela(), a.id, acao, nil, map[string]any{"recorrencia_id": r.id, "aplicar_futuras": true}); err != nil {
			return err
		}
	}
	return nil
}

func brutoOu(r rec) int64 {
	if r.valorBruto != nil {
		return *r.valorBruto
	}
	return r.valor
}

// reescreverCompra atualiza uma compra 1x gerada e regera sua parcela.
func (s *Servico) reescreverCompra(ctx context.Context, tx *sql.Tx, uid, compraID int64, r rec, data datas.Data) error {
	info, err := carregarCartao(ctx, tx, *r.cartaoID)
	if err != nil {
		return err
	}
	primeira := info.ciclo.PrimeiraFatura(data)
	if _, err := tx.ExecContext(ctx, `UPDATE compras_cartao SET cartao_id=?, descricao=?, valor_total_centavos=?, data_compra=?,
		competencia_primeira_fatura=?, categoria_id=?, pago_por_usuario_id=?, natureza=?, beneficiario_usuario_id=?,
		estabelecimento=?, atualizado_por=?, atualizado_em=? WHERE id=?`,
		*r.cartaoID, r.descricao, r.valor, data.String(), primeira.String(), r.categoriaID, r.usuarioID, r.natureza, r.beneficiario,
		estabelecimentoDe(r.descricao), uid, s.agora(), compraID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM parcelas_cartao WHERE compra_id=?`, compraID); err != nil {
		return err
	}
	return s.inserirParcelas(ctx, tx, *r.cartaoID, info.ciclo, compraID, cartao.GerarParcelas(r.valor, 1, primeira, 0))
}

// ---------- materialização (RN-RCR-02) ----------

// GerarRecorrencias materializa as ocorrências de todos os modelos ativos até o
// mês atual + 1. Idempotente: uma vaga já usada (mesmo excluída) não volta.
func (s *Servico) GerarRecorrencias(ctx context.Context, uid int64) (int, error) {
	total := 0
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT `+colunasRec+` FROM recorrencias WHERE ativa=1 AND excluido_em IS NULL ORDER BY id`)
		if err != nil {
			return err
		}
		var ms []rec
		for rows.Next() {
			r, err := scanRec(rows)
			if err != nil {
				rows.Close()
				return err
			}
			ms = append(ms, r)
		}
		rows.Close()
		for _, r := range ms {
			n, err := s.gerarModelo(ctx, tx, uid, r)
			if err != nil {
				var e *Erro
				if errors.As(err, &e) { // modelo inconsistente (ex.: cartão excluído): registra e segue
					slog.Warn("recorrência não gerada", "id", r.id, "erro", e.Codigo)
					continue
				}
				return err
			}
			total += n
		}
		return nil
	})
	return total, err
}

func (s *Servico) gerarModelo(ctx context.Context, tx *sql.Tx, uid int64, r rec) (int, error) {
	if !r.ativa || r.excluida {
		return 0, nil
	}
	ate := s.hoje().Competencia().AddMeses(1)
	m := r.modelo()
	ocs := m.Ocorrencias(m.Inicio.Competencia(), ate)
	if len(ocs) == 0 {
		return 0, nil
	}
	// vagas já ocupadas, inclusive por registros excluídos
	usadas := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT recorrencia_competencia FROM `+r.tabela()+` WHERE recorrencia_id=?`, r.id)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return 0, err
		}
		usadas[v] = true
	}
	rows.Close()

	var info infoCartao
	if r.alvo == "compra_cartao" {
		if info, err = carregarCartao(ctx, tx, deref(r.cartaoID)); err != nil {
			return 0, err
		}
	}
	n := 0
	for _, o := range ocs {
		vaga := o.Vaga.String()
		if usadas[vaga] {
			continue
		}
		var res sql.Result
		switch r.alvo {
		case "receita":
			res, err = tx.ExecContext(ctx, `INSERT INTO receitas (descricao, valor_bruto_centavos, valor_liquido_centavos, usuario_id, categoria_id,
				origem, tipo_renda, data_prevista, competencia, status, conta_id, recorrencia_id, recorrencia_competencia, observacoes,
				criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?, 'prevista', ?,?,?,?,?,?,?,?)`,
				r.descricao, brutoOu(r), r.valor, r.usuarioID, r.categoriaID, r.origem, r.tipoRenda, o.Data.String(),
				o.Data.Competencia().String(), r.contaID, r.id, vaga, r.observacoes, r.criadoPor, r.criadoPor, s.agora(), s.agora())
		case "despesa":
			res, err = tx.ExecContext(ctx, `INSERT INTO despesas (descricao, valor_centavos, categoria_id, tipo_despesa, pago_por_usuario_id,
				natureza, beneficiario_usuario_id, competencia, data_vencimento, forma_pagamento, conta_id, status, recorrencia_id,
				recorrencia_competencia, observacoes, criado_por, atualizado_por, criado_em, atualizado_em)
				VALUES (?,?,?,?,?,?,?,?,?,?,?, 'pendente', ?,?,?,?,?,?,?)`,
				r.descricao, r.valor, r.categoriaID, r.tipoDespesa, r.usuarioID, r.natureza, r.beneficiario, o.Data.Competencia().String(),
				o.Data.String(), r.formaPagamento, r.contaID, r.id, vaga, r.observacoes, r.criadoPor, r.criadoPor, s.agora(), s.agora())
		default:
			primeira := info.ciclo.PrimeiraFatura(o.Data)
			res, err = tx.ExecContext(ctx, `INSERT INTO compras_cartao (cartao_id, descricao, valor_total_centavos, data_compra,
				competencia_primeira_fatura, categoria_id, pago_por_usuario_id, natureza, beneficiario_usuario_id, recorrencia_id,
				recorrencia_competencia, observacoes, estabelecimento, criado_por, atualizado_por, criado_em, atualizado_em)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				*r.cartaoID, r.descricao, r.valor, o.Data.String(), primeira.String(), r.categoriaID, r.usuarioID, r.natureza, r.beneficiario,
				r.id, vaga, r.observacoes, estabelecimentoDe(r.descricao), r.criadoPor, r.criadoPor, s.agora(), s.agora())
			if err == nil {
				id, _ := res.LastInsertId()
				err = s.inserirParcelas(ctx, tx, *r.cartaoID, info.ciclo, id, cartao.GerarParcelas(r.valor, 1, primeira, 0))
			}
		}
		if err != nil {
			return n, err
		}
		id, _ := res.LastInsertId()
		if err := s.auditar(ctx, tx, uid, r.tabela(), id, "criar", nil, map[string]any{"recorrencia_id": r.id, "vaga": vaga}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// LimparSessoes remove sessões expiradas e revogadas (agenda, 04:00).
func (s *Servico) LimparSessoes(ctx context.Context) (int64, error) {
	r, err := s.DB.ExecContext(ctx, `DELETE FROM sessoes WHERE expira_em < ? OR revogada_em IS NOT NULL`, s.agora())
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}
