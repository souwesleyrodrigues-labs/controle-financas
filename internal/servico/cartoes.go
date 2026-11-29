package servico

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"financas/internal/datas"
	"financas/internal/dominio/cartao"
)

// ---------- Cartões ----------

type Cartao struct {
	ID                        int64   `json:"id"`
	Nome                      string  `json:"nome"`
	Instituicao               string  `json:"instituicao"`
	Bandeira                  *string `json:"bandeira"`
	FinalNumero               *string `json:"final_numero"`
	TitularUsuarioID          int64   `json:"titular_usuario_id"`
	LimiteCentavos            int64   `json:"limite_centavos"`
	DiaFechamento             int     `json:"dia_fechamento"`
	DiaVencimento             int     `json:"dia_vencimento"`
	Cor                       string  `json:"cor"`
	ContaPagamentoPadraoID    *int64  `json:"conta_pagamento_padrao_id"`
	CompetenciaInicioControle string  `json:"competencia_inicio_controle"`
	Ativo                     bool    `json:"ativo"`
	// Derivados (RN-CAR-09, RN-CAR-14)
	ComprometidoCentavos     int64  `json:"comprometido_centavos"`
	LimiteDisponivelCentavos int64  `json:"limite_disponivel_centavos"`
	FaturaAtual              Fatura `json:"fatura_atual"`
}

type Fatura struct {
	ID                   *int64              `json:"id"` // nil = ainda não existe (sem lançamentos)
	CartaoID             int64               `json:"cartao_id"`
	Competencia          string              `json:"competencia"`
	DataFechamento       string              `json:"data_fechamento"`
	DataVencimento       string              `json:"data_vencimento"`
	TotalCentavos        int64               `json:"total_centavos"`
	PagoCentavos         int64               `json:"pago_centavos"`
	SaldoDevedorCentavos int64               `json:"saldo_devedor_centavos"`
	CreditoCentavos      int64               `json:"credito_centavos"`
	Status               cartao.StatusFatura `json:"status"`
}

type infoCartao struct {
	ciclo   cartao.Ciclo
	inicio  datas.Competencia
	titular int64
	limite  int64
}

func carregarCartao(ctx context.Context, q querier, id int64) (infoCartao, error) {
	var i infoCartao
	var ini string
	err := q.QueryRowContext(ctx, `SELECT dia_fechamento, dia_vencimento, competencia_inicio_controle, titular_usuario_id, limite_centavos
		FROM cartoes WHERE id=? AND excluido_em IS NULL`, id).Scan(&i.ciclo.DiaFechamento, &i.ciclo.DiaVencimento, &ini, &i.titular, &i.limite)
	if errors.Is(err, sql.ErrNoRows) {
		return i, errNaoEncontrado("Cartão")
	}
	i.inicio, _ = datas.ParseCompetencia(ini)
	return i, err
}

func (f *Fatura) derivar(inicio datas.Competencia, hoje datas.Data) {
	c, _ := datas.ParseCompetencia(f.Competencia)
	fe, _ := datas.ParseData(f.DataFechamento)
	ve, _ := datas.ParseData(f.DataVencimento)
	f.Status = cartao.Status(cartao.DadosFatura{Competencia: c, InicioControle: inicio, Fechamento: fe, Vencimento: ve,
		Total: f.TotalCentavos, Pago: f.PagoCentavos}, hoje)
	f.SaldoDevedorCentavos = cartao.SaldoDevedor(f.TotalCentavos, f.PagoCentavos)
	f.CreditoCentavos = cartao.Credito(f.TotalCentavos, f.PagoCentavos)
	if f.Status == cartao.AnteriorAoControle {
		f.SaldoDevedorCentavos = 0
	}
}

// faturas lê v_faturas_resumo de um cartão (ou de todos, com cartaoID=0).
func (s *Servico) faturas(ctx context.Context, q querier, cartaoID int64, competencia string) ([]Fatura, error) {
	rows, err := q.QueryContext(ctx, `SELECT fr.fatura_id, fr.cartao_id, fr.competencia, fr.data_fechamento, fr.data_vencimento,
		fr.total_centavos, fr.pago_centavos, ct.competencia_inicio_controle
		FROM v_faturas_resumo fr JOIN cartoes ct ON ct.id=fr.cartao_id
		WHERE ct.excluido_em IS NULL AND (?=0 OR fr.cartao_id=?) AND (?='' OR fr.competencia=?)
		ORDER BY fr.competencia DESC`, cartaoID, cartaoID, competencia, competencia)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hoje := s.hoje()
	out := []Fatura{}
	for rows.Next() {
		var f Fatura
		var id int64
		var ini string
		if err := rows.Scan(&id, &f.CartaoID, &f.Competencia, &f.DataFechamento, &f.DataVencimento, &f.TotalCentavos, &f.PagoCentavos, &ini); err != nil {
			return nil, err
		}
		f.ID = &id
		ic, _ := datas.ParseCompetencia(ini)
		f.derivar(ic, hoje)
		out = append(out, f)
	}
	return out, rows.Err()
}

// faturaOuVirtual devolve a fatura gravada ou uma calculada (sem id) para a competência.
func (s *Servico) faturaOuVirtual(ctx context.Context, q querier, cartaoID int64, info infoCartao, c datas.Competencia) (Fatura, error) {
	fs, err := s.faturas(ctx, q, cartaoID, c.String())
	if err != nil || len(fs) > 0 {
		if len(fs) > 0 {
			return fs[0], nil
		}
		return Fatura{}, err
	}
	f := Fatura{CartaoID: cartaoID, Competencia: c.String(),
		DataFechamento: info.ciclo.Fechamento(c).String(), DataVencimento: info.ciclo.Vencimento(c).String()}
	f.derivar(info.inicio, s.hoje())
	return f, nil
}

func (s *Servico) comprometido(ctx context.Context, q querier, cartaoID int64) (int64, error) {
	// RN-CAR-09
	var v int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(fr.total_centavos - fr.pago_centavos),0)
		FROM v_faturas_resumo fr WHERE fr.cartao_id=? AND fr.anterior_ao_controle=0`, cartaoID).Scan(&v)
	return v, err
}

func (s *Servico) Cartoes(ctx context.Context) ([]Cartao, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, nome, instituicao, bandeira, final_numero, titular_usuario_id, limite_centavos,
		dia_fechamento, dia_vencimento, cor, conta_pagamento_padrao_id, competencia_inicio_controle, ativo
		FROM cartoes WHERE excluido_em IS NULL ORDER BY ativo DESC, id`)
	if err != nil {
		return nil, err
	}
	out := []Cartao{}
	for rows.Next() {
		var c Cartao
		if err := rows.Scan(&c.ID, &c.Nome, &c.Instituicao, &c.Bandeira, &c.FinalNumero, &c.TitularUsuarioID, &c.LimiteCentavos,
			&c.DiaFechamento, &c.DiaVencimento, &c.Cor, &c.ContaPagamentoPadraoID, &c.CompetenciaInicioControle, &c.Ativo); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	rows.Close()
	for i := range out {
		if err := s.completarCartao(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Servico) completarCartao(ctx context.Context, c *Cartao) error {
	info, err := carregarCartao(ctx, s.DB, c.ID)
	if err != nil {
		return err
	}
	c.ComprometidoCentavos, err = s.comprometido(ctx, s.DB, c.ID)
	if err != nil {
		return err
	}
	c.LimiteDisponivelCentavos = c.LimiteCentavos - c.ComprometidoCentavos
	// Fatura atual (RN-CAR-14): a primeira fatura de uma compra feita hoje.
	c.FaturaAtual, err = s.faturaOuVirtual(ctx, s.DB, c.ID, info, info.ciclo.PrimeiraFatura(s.hoje()))
	return err
}

type CartaoEntrada struct {
	Nome                      string `json:"nome"`
	Instituicao               string `json:"instituicao"`
	Bandeira                  string `json:"bandeira"`
	FinalNumero               string `json:"final_numero"`
	TitularUsuarioID          int64  `json:"titular_usuario_id"`
	LimiteCentavos            int64  `json:"limite_centavos"`
	DiaFechamento             int    `json:"dia_fechamento"`
	DiaVencimento             int    `json:"dia_vencimento"`
	Cor                       string `json:"cor"`
	ContaPagamentoPadraoID    *int64 `json:"conta_pagamento_padrao_id"`
	CompetenciaInicioControle string `json:"competencia_inicio_controle"`
	Ativo                     *bool  `json:"ativo"`
}

func (s *Servico) validarCartao(e *CartaoEntrada) error {
	v := validador{}
	e.Nome, e.Instituicao = strings.TrimSpace(e.Nome), strings.TrimSpace(e.Instituicao)
	v.checar(e.Nome != "", "nome", "Informe o nome.")
	v.checar(e.Instituicao != "", "instituicao", "Informe a instituição.")
	v.checar(e.LimiteCentavos >= 0, "limite_centavos", "Limite inválido.")
	v.checar(e.DiaFechamento >= 1 && e.DiaFechamento <= 31, "dia_fechamento", "Dia entre 1 e 31.")
	v.checar(e.DiaVencimento >= 1 && e.DiaVencimento <= 31, "dia_vencimento", "Dia entre 1 e 31.")
	v.checar(e.DiaFechamento != e.DiaVencimento, "dia_vencimento", "Fechamento e vencimento devem ser diferentes.")
	fn := strings.TrimSpace(e.FinalNumero)
	v.checar(fn == "" || (len(fn) == 4 && strings.Trim(fn, "0123456789") == ""), "final_numero", "Informe só os 4 últimos dígitos.")
	e.FinalNumero = fn
	if e.Cor == "" {
		e.Cor = "#334155"
	}
	if e.Ativo == nil {
		a := true
		e.Ativo = &a
	}
	if e.CompetenciaInicioControle == "" && e.DiaFechamento >= 1 && e.DiaVencimento >= 1 {
		// RN-CAR-01: padrão = fatura aberta hoje
		k := cartao.Ciclo{DiaFechamento: e.DiaFechamento, DiaVencimento: e.DiaVencimento}
		e.CompetenciaInicioControle = k.PrimeiraFatura(s.hoje()).String()
	}
	v.checar(compValida(e.CompetenciaInicioControle), "competencia_inicio_controle", "Competência inválida.")
	return v.erro()
}

func (s *Servico) CriarCartao(ctx context.Context, uid int64, e CartaoEntrada) (int64, error) {
	if err := s.validarCartao(&e); err != nil {
		return 0, err
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO cartoes (nome, instituicao, bandeira, final_numero, titular_usuario_id, limite_centavos,
			dia_fechamento, dia_vencimento, cor, conta_pagamento_padrao_id, competencia_inicio_controle, ativo,
			criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			e.Nome, e.Instituicao, strPtr(e.Bandeira), strPtr(e.FinalNumero), e.TitularUsuarioID, e.LimiteCentavos, e.DiaFechamento,
			e.DiaVencimento, e.Cor, e.ContaPagamentoPadraoID, e.CompetenciaInicioControle, *e.Ativo, uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "cartoes", id, "criar", nil, e)
	})
	return id, err
}

// AtualizarCartao: mudar os dias não move faturas já criadas (datas gravadas).
func (s *Servico) AtualizarCartao(ctx context.Context, uid, id int64, e CartaoEntrada) error {
	if err := s.validarCartao(&e); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE cartoes SET nome=?, instituicao=?, bandeira=?, final_numero=?, titular_usuario_id=?, limite_centavos=?,
			dia_fechamento=?, dia_vencimento=?, cor=?, conta_pagamento_padrao_id=?, competencia_inicio_controle=?, ativo=?,
			atualizado_por=?, atualizado_em=? WHERE id=? AND excluido_em IS NULL`,
			e.Nome, e.Instituicao, strPtr(e.Bandeira), strPtr(e.FinalNumero), e.TitularUsuarioID, e.LimiteCentavos, e.DiaFechamento,
			e.DiaVencimento, e.Cor, e.ContaPagamentoPadraoID, e.CompetenciaInicioControle, *e.Ativo, uid, s.agora(), id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Cartão")
		}
		return s.auditar(ctx, tx, uid, "cartoes", id, "atualizar", nil, e)
	})
}

func (s *Servico) ExcluirCartao(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "cartoes", id)
}

type ParcelamentoAtivo struct {
	CompraID              int64  `json:"compra_id"`
	Descricao             string `json:"descricao"`
	NumParcelas           int    `json:"num_parcelas"`
	ValorTotalCentavos    int64  `json:"valor_total_centavos"`
	ParcelasRestantes     int    `json:"parcelas_restantes"`
	ValorRestanteCentavos int64  `json:"valor_restante_centavos"`
	UltimaCompetencia     string `json:"ultima_competencia"`
}

type PontoCompetencia struct {
	Competencia   string `json:"competencia"`
	ValorCentavos int64  `json:"valor_centavos"`
}

type CartaoDetalhe struct {
	Cartao
	Faturas            []Fatura            `json:"faturas"`
	Parcelamentos      []ParcelamentoAtivo `json:"parcelamentos_ativos"`
	Comprometimento12m []PontoCompetencia  `json:"comprometimento_12m"`
}

func (s *Servico) CartaoDetalhe(ctx context.Context, id int64) (CartaoDetalhe, error) {
	var d CartaoDetalhe
	cs, err := s.Cartoes(ctx)
	if err != nil {
		return d, err
	}
	achou := false
	for _, c := range cs {
		if c.ID == id {
			d.Cartao, achou = c, true
		}
	}
	if !achou {
		return d, errNaoEncontrado("Cartão")
	}
	if d.Faturas, err = s.faturas(ctx, s.DB, id, ""); err != nil {
		return d, err
	}
	mes := s.hoje().Competencia()
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.descricao, c.num_parcelas, c.valor_total_centavos, COUNT(p.id), SUM(p.valor_centavos), MAX(p.competencia)
		FROM compras_cartao c JOIN parcelas_cartao p ON p.compra_id=c.id AND p.status='ativa' AND p.competencia >= ?
		WHERE c.cartao_id=? AND c.excluido_em IS NULL AND c.num_parcelas > 1
		GROUP BY c.id ORDER BY MAX(p.competencia), c.id`, mes.String(), id)
	if err != nil {
		return d, err
	}
	d.Parcelamentos = []ParcelamentoAtivo{}
	for rows.Next() {
		var p ParcelamentoAtivo
		if err := rows.Scan(&p.CompraID, &p.Descricao, &p.NumParcelas, &p.ValorTotalCentavos, &p.ParcelasRestantes, &p.ValorRestanteCentavos, &p.UltimaCompetencia); err != nil {
			rows.Close()
			return d, err
		}
		d.Parcelamentos = append(d.Parcelamentos, p)
	}
	rows.Close()
	d.Comprometimento12m, err = s.serieCartao(ctx, id, mes, mes.AddMeses(11))
	return d, err
}

// serieCartao: Σ parcelas ativas por competência num intervalo (cartaoID 0 = todos).
func (s *Servico) serieCartao(ctx context.Context, cartaoID int64, de, ate datas.Competencia) ([]PontoCompetencia, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT competencia, SUM(valor_centavos) FROM v_gastos
		WHERE cartao_id IS NOT NULL AND (?=0 OR cartao_id=?) AND competencia BETWEEN ? AND ? GROUP BY competencia`,
		cartaoID, cartaoID, de.String(), ate.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var c string
		var v int64
		if err := rows.Scan(&c, &v); err != nil {
			return nil, err
		}
		m[c] = v
	}
	out := []PontoCompetencia{}
	for c := de; c.Comparar(ate) <= 0; c = c.AddMeses(1) {
		out = append(out, PontoCompetencia{c.String(), m[c.String()]})
	}
	return out, rows.Err()
}

// ---------- Faturas ----------

type ParcelaFatura struct {
	ID                    int64  `json:"id"`
	CompraID              int64  `json:"compra_id"`
	Tipo                  string `json:"tipo"`
	Descricao             string `json:"descricao"`
	DataCompra            string `json:"data_compra"`
	Numero                int    `json:"numero"`
	NumParcelas           int    `json:"num_parcelas"`
	ValorCentavos         int64  `json:"valor_centavos"`
	CategoriaID           int64  `json:"categoria_id"`
	CategoriaNome         string `json:"categoria_nome"`
	Natureza              string `json:"natureza"`
	PagoPorUsuarioID      int64  `json:"pago_por_usuario_id"`
	BeneficiarioUsuarioID *int64 `json:"beneficiario_usuario_id"`
	Estornada             bool   `json:"estornada"`
	Recorrente            bool   `json:"recorrente"`
}

type PagamentoFatura struct {
	ID               int64   `json:"id"`
	ContaID          int64   `json:"conta_id"`
	PagoPorUsuarioID int64   `json:"pago_por_usuario_id"`
	ValorCentavos    int64   `json:"valor_centavos"`
	DataPagamento    string  `json:"data_pagamento"`
	Observacoes      *string `json:"observacoes"`
}

type FaturaDetalhe struct {
	Fatura
	CartaoNome string            `json:"cartao_nome"`
	Parcelas   []ParcelaFatura   `json:"parcelas"`
	Pagamentos []PagamentoFatura `json:"pagamentos"`
}

func (s *Servico) FaturaDetalhe(ctx context.Context, cartaoID int64, competencia string) (FaturaDetalhe, error) {
	var d FaturaDetalhe
	c, err := datas.ParseCompetencia(competencia)
	if err != nil {
		return d, errValidacao(map[string]string{"competencia": "Competência inválida."})
	}
	info, err := carregarCartao(ctx, s.DB, cartaoID)
	if err != nil {
		return d, err
	}
	if d.Fatura, err = s.faturaOuVirtual(ctx, s.DB, cartaoID, info, c); err != nil {
		return d, err
	}
	s.DB.QueryRowContext(ctx, `SELECT nome FROM cartoes WHERE id=?`, cartaoID).Scan(&d.CartaoNome)
	d.Parcelas, d.Pagamentos = []ParcelaFatura{}, []PagamentoFatura{}
	if d.ID == nil {
		return d, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, c.id, c.tipo, c.descricao, c.data_compra, p.numero, c.num_parcelas, p.valor_centavos,
		c.categoria_id, CASE WHEN pai.id IS NULL THEN cat.nome ELSE pai.nome || ' › ' || cat.nome END,
		c.natureza, c.pago_por_usuario_id, c.beneficiario_usuario_id,
		EXISTS (SELECT 1 FROM compras_cartao e WHERE e.compra_original_id=c.id AND e.excluido_em IS NULL), c.recorrencia_id IS NOT NULL
		FROM parcelas_cartao p JOIN compras_cartao c ON c.id=p.compra_id
		JOIN categorias cat ON cat.id=c.categoria_id LEFT JOIN categorias pai ON pai.id=cat.categoria_pai_id
		WHERE p.fatura_id=? AND p.status='ativa' AND c.excluido_em IS NULL ORDER BY c.data_compra, p.id`, *d.ID)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var p ParcelaFatura
		if err := rows.Scan(&p.ID, &p.CompraID, &p.Tipo, &p.Descricao, &p.DataCompra, &p.Numero, &p.NumParcelas, &p.ValorCentavos,
			&p.CategoriaID, &p.CategoriaNome, &p.Natureza, &p.PagoPorUsuarioID, &p.BeneficiarioUsuarioID, &p.Estornada, &p.Recorrente); err != nil {
			rows.Close()
			return d, err
		}
		d.Parcelas = append(d.Parcelas, p)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id, conta_id, pago_por_usuario_id, valor_centavos, data_pagamento, observacoes
		FROM pagamentos_fatura WHERE fatura_id=? AND excluido_em IS NULL ORDER BY data_pagamento, id`, *d.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var p PagamentoFatura
		if err := rows.Scan(&p.ID, &p.ContaID, &p.PagoPorUsuarioID, &p.ValorCentavos, &p.DataPagamento, &p.Observacoes); err != nil {
			return d, err
		}
		d.Pagamentos = append(d.Pagamentos, p)
	}
	return d, rows.Err()
}

// obterOuCriarFatura (RN-CAR-04), dentro da transação da compra.
func (s *Servico) obterOuCriarFatura(ctx context.Context, tx *sql.Tx, cartaoID int64, k cartao.Ciclo, c datas.Competencia) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM faturas WHERE cartao_id=? AND competencia=?`, cartaoID, c.String()).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	r, err := tx.ExecContext(ctx, `INSERT INTO faturas (cartao_id, competencia, data_fechamento, data_vencimento, criado_em, atualizado_em)
		VALUES (?,?,?,?,?,?)`, cartaoID, c.String(), k.Fechamento(c).String(), k.Vencimento(c).String(), s.agora(), s.agora())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// ---------- Compras de cartão ----------

type CompraEntrada struct {
	CartaoID                      int64  `json:"cartao_id"`
	Tipo                          string `json:"tipo"`
	Descricao                     string `json:"descricao"`
	ValorTotalCentavos            int64  `json:"valor_total_centavos"`
	NumParcelas                   int    `json:"num_parcelas"`
	ValorParcelaInformadoCentavos int64  `json:"valor_parcela_informado_centavos"`
	DataCompra                    string `json:"data_compra"`
	CompetenciaPrimeiraFatura     string `json:"competencia_primeira_fatura"`
	CategoriaID                   int64  `json:"categoria_id"`
	PagoPorUsuarioID              int64  `json:"pago_por_usuario_id"`
	Natureza                      string `json:"natureza"`
	BeneficiarioUsuarioID         *int64 `json:"beneficiario_usuario_id"`
	Observacoes                   string `json:"observacoes"`
}

type CompraCriada struct {
	ID                        int64  `json:"id"`
	CompetenciaPrimeiraFatura string `json:"competencia_primeira_fatura"`
	Parcelas                  int    `json:"parcelas"`
}

// PrimeiraFatura sugere a fatura de uma compra na data (pré-preenchimento do formulário).
func (s *Servico) PrimeiraFatura(ctx context.Context, cartaoID int64, data string) (Fatura, error) {
	d, err := datas.ParseData(data)
	if err != nil {
		return Fatura{}, errValidacao(map[string]string{"data": "Data inválida."})
	}
	info, err := carregarCartao(ctx, s.DB, cartaoID)
	if err != nil {
		return Fatura{}, err
	}
	return s.faturaOuVirtual(ctx, s.DB, cartaoID, info, info.ciclo.PrimeiraFatura(d))
}

func (s *Servico) CriarCompra(ctx context.Context, uid int64, e CompraEntrada) (CompraCriada, error) {
	var out CompraCriada
	info, err := carregarCartao(ctx, s.DB, e.CartaoID)
	if err != nil {
		return out, err
	}
	if e.Tipo == "" {
		e.Tipo = "compra"
	}
	if e.NumParcelas == 0 {
		e.NumParcelas = 1
	}
	if e.PagoPorUsuarioID == 0 {
		e.PagoPorUsuarioID = info.titular
	}
	if e.Natureza == "" {
		e.Natureza = "compartilhada"
	}
	v := validador{}
	e.Descricao = strings.TrimSpace(e.Descricao)
	v.checar(e.Descricao != "", "descricao", "Informe a descrição.")
	v.checar(e.Tipo == "compra" || e.Tipo == "encargo" || e.Tipo == "tarifa", "tipo", "Tipo inválido (estornos usam a ação estornar).")
	v.checar(e.NumParcelas >= 1 && e.NumParcelas <= 48, "num_parcelas", "Entre 1 e 48 parcelas.")
	v.checar(e.Tipo == "compra" || e.NumParcelas == 1, "num_parcelas", "Encargos e tarifas são sempre 1x.")
	if e.ValorParcelaInformadoCentavos > 0 {
		e.ValorTotalCentavos = e.ValorParcelaInformadoCentavos * int64(e.NumParcelas)
	}
	v.checar(e.ValorTotalCentavos > 0, "valor_total_centavos", "O valor deve ser maior que zero.")
	v.checar(e.ValorTotalCentavos >= int64(e.NumParcelas), "valor_total_centavos", "Valor menor que o número de parcelas.")
	d, errData := datas.ParseData(e.DataCompra)
	v.checar(errData == nil, "data_compra", "Data inválida.")
	if e.Natureza == "individual" {
		v.checar(e.BeneficiarioUsuarioID != nil, "beneficiario_usuario_id", "Informe o beneficiário.")
	} else {
		v.checar(e.Natureza == "compartilhada", "natureza", "Natureza inválida.")
		e.BeneficiarioUsuarioID = nil
	}
	if e.CompetenciaPrimeiraFatura != "" {
		v.checar(compValida(e.CompetenciaPrimeiraFatura), "competencia_primeira_fatura", "Competência inválida.")
	}
	if err := v.erro(); err != nil {
		return out, err
	}
	if e.CompetenciaPrimeiraFatura == "" {
		e.CompetenciaPrimeiraFatura = info.ciclo.PrimeiraFatura(d).String() // RN-CAR-03
	}
	if e.CategoriaID == 0 && e.Tipo != "compra" {
		e.CategoriaID, _ = categoriaPorNome(ctx, s.DB, "despesa", "Tarifas e encargos") // RN-CAR-12
	}
	var tipoCat string
	if err := s.DB.QueryRowContext(ctx, `SELECT tipo FROM categorias WHERE id=? AND ativa=1`, e.CategoriaID).Scan(&tipoCat); err != nil || tipoCat != "despesa" {
		return out, errRegra("CATEGORIA_INVALIDA", "Escolha uma categoria de despesa ativa.")
	}
	primeira, _ := datas.ParseCompetencia(e.CompetenciaPrimeiraFatura)
	modo := "calculado"
	var informado *int64
	if e.ValorParcelaInformadoCentavos > 0 {
		modo, informado = "informado", &e.ValorParcelaInformadoCentavos
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO compras_cartao (cartao_id, tipo, descricao, valor_total_centavos, num_parcelas, modo_valor_parcela,
			valor_parcela_informado_centavos, data_compra, competencia_primeira_fatura, categoria_id, pago_por_usuario_id, natureza,
			beneficiario_usuario_id, observacoes, estabelecimento, criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			e.CartaoID, e.Tipo, e.Descricao, e.ValorTotalCentavos, e.NumParcelas, modo, informado, e.DataCompra, e.CompetenciaPrimeiraFatura,
			e.CategoriaID, e.PagoPorUsuarioID, e.Natureza, e.BeneficiarioUsuarioID, strPtr(e.Observacoes), estabelecimentoDe(e.Descricao),
			uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		out.ID, _ = r.LastInsertId()
		ps := cartao.GerarParcelas(e.ValorTotalCentavos, e.NumParcelas, primeira, e.ValorParcelaInformadoCentavos)
		if err := s.inserirParcelas(ctx, tx, e.CartaoID, info.ciclo, out.ID, ps); err != nil {
			return err
		}
		out.CompetenciaPrimeiraFatura, out.Parcelas = e.CompetenciaPrimeiraFatura, len(ps)
		return s.auditar(ctx, tx, uid, "compras_cartao", out.ID, "criar", nil, e)
	})
	return out, err
}

func (s *Servico) inserirParcelas(ctx context.Context, tx *sql.Tx, cartaoID int64, k cartao.Ciclo, compraID int64, ps []cartao.Parcela) error {
	for _, p := range ps {
		fid, err := s.obterOuCriarFatura(ctx, tx, cartaoID, k, p.Competencia)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO parcelas_cartao (compra_id, fatura_id, numero, competencia, valor_centavos, criado_em, atualizado_em)
			VALUES (?,?,?,?,?,?,?)`, compraID, fid, p.Numero, p.Competencia.String(), p.Valor, s.agora(), s.agora()); err != nil {
			return err
		}
	}
	return nil
}

type CompraEdicao struct {
	Descricao             string `json:"descricao"`
	CategoriaID           int64  `json:"categoria_id"`
	PagoPorUsuarioID      int64  `json:"pago_por_usuario_id"`
	Natureza              string `json:"natureza"`
	BeneficiarioUsuarioID *int64 `json:"beneficiario_usuario_id"`
	Observacoes           string `json:"observacoes"`
}

// AtualizarCompra edita os campos sempre editáveis (RN-CAR-10). Valor, parcelas e
// datas exigem excluir e lançar de novo, ou estornar.
func (s *Servico) AtualizarCompra(ctx context.Context, uid, id int64, e CompraEdicao) error {
	v := validador{}
	e.Descricao = strings.TrimSpace(e.Descricao)
	v.checar(e.Descricao != "", "descricao", "Informe a descrição.")
	if e.Natureza == "individual" {
		v.checar(e.BeneficiarioUsuarioID != nil, "beneficiario_usuario_id", "Informe o beneficiário.")
	} else {
		v.checar(e.Natureza == "compartilhada", "natureza", "Natureza inválida.")
		e.BeneficiarioUsuarioID = nil
	}
	if err := v.erro(); err != nil {
		return err
	}
	var tipoCat string
	if err := s.DB.QueryRowContext(ctx, `SELECT tipo FROM categorias WHERE id=?`, e.CategoriaID).Scan(&tipoCat); err != nil || tipoCat != "despesa" {
		return errRegra("CATEGORIA_INVALIDA", "Escolha uma categoria de despesa.")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE compras_cartao SET descricao=?, categoria_id=?, pago_por_usuario_id=?, natureza=?,
			beneficiario_usuario_id=?, observacoes=?, estabelecimento=COALESCE(estabelecimento, ?), atualizado_por=?, atualizado_em=?
			WHERE id=? AND excluido_em IS NULL`,
			e.Descricao, e.CategoriaID, e.PagoPorUsuarioID, e.Natureza, e.BeneficiarioUsuarioID, strPtr(e.Observacoes), estabelecimentoDe(e.Descricao),
			uid, s.agora(), id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Compra")
		}
		return s.auditar(ctx, tx, uid, "compras_cartao", id, "atualizar", nil, e)
	})
}

// compraTravada: alguma parcela ativa em fatura fechada (hoje ≥ fechamento) ou com pagamento (RN-CAR-10).
func (s *Servico) compraTravada(ctx context.Context, q querier, id int64) (bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT fr.data_fechamento, fr.pago_centavos FROM parcelas_cartao p
		JOIN v_faturas_resumo fr ON fr.fatura_id=p.fatura_id WHERE p.compra_id=? AND p.status='ativa'`, id)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	hoje := s.hoje()
	for rows.Next() {
		var fe string
		var pago int64
		if err := rows.Scan(&fe, &pago); err != nil {
			return false, err
		}
		f, _ := datas.ParseData(fe)
		if !cartao.FaturaEditavel(f, pago, hoje) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ExcluirCompra: lançamento errado (RN-CAR-11). Para devolução real, use estorno.
func (s *Servico) ExcluirCompra(ctx context.Context, uid, id int64) (int, error) {
	if !existe(ctx, s.DB, `SELECT 1 FROM compras_cartao WHERE id=? AND excluido_em IS NULL`, id) {
		return 0, errNaoEncontrado("Compra")
	}
	trav, err := s.compraTravada(ctx, s.DB, id)
	if err != nil {
		return 0, err
	}
	if trav {
		return 0, errRegra("COMPRA_FATURA_FECHADA", "A compra tem parcela em fatura fechada ou paga. Use estorno e lance uma nova compra.")
	}
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM parcelas_cartao WHERE compra_id=? AND status='ativa'`, id).Scan(&n)
	return n, s.excluirLogico(ctx, uid, "compras_cartao", id)
}

type EstornoEntrada struct {
	Data string `json:"data"`
}

type EstornoResultado struct {
	ParcelasCanceladas int    `json:"parcelas_canceladas"`
	EstornoID          *int64 `json:"estorno_id"`
	ValorCentavos      int64  `json:"valor_estornado_centavos"`
	Competencia        string `json:"competencia_estorno"`
}

// EstornarCompra: devolução real na data e (RN-CAR-11).
func (s *Servico) EstornarCompra(ctx context.Context, uid, id int64, e EstornoEntrada) (EstornoResultado, error) {
	var res EstornoResultado
	data, err := datas.ParseData(e.Data)
	if err != nil {
		return res, errValidacao(map[string]string{"data": "Data inválida."})
	}
	var cartaoID, catID, pagoPor int64
	var tipo, desc, natureza, dataCompra string
	var benef *int64
	err = s.DB.QueryRowContext(ctx, `SELECT cartao_id, tipo, descricao, categoria_id, pago_por_usuario_id, natureza, beneficiario_usuario_id, data_compra
		FROM compras_cartao WHERE id=? AND excluido_em IS NULL`, id).Scan(&cartaoID, &tipo, &desc, &catID, &pagoPor, &natureza, &benef, &dataCompra)
	if errors.Is(err, sql.ErrNoRows) {
		return res, errNaoEncontrado("Compra")
	}
	if err != nil {
		return res, err
	}
	if tipo != "compra" {
		return res, errRegra("ESTORNO_INVALIDO", "Só compras podem ser estornadas.")
	}
	if e.Data < dataCompra {
		return res, errValidacao(map[string]string{"data": "O estorno não pode ser anterior à compra."})
	}
	if existe(ctx, s.DB, `SELECT 1 FROM compras_cartao WHERE compra_original_id=? AND excluido_em IS NULL`, id) {
		return res, errRegra("ESTORNO_JA_REALIZADO", "Esta compra já foi estornada.")
	}
	info, err := carregarCartao(ctx, s.DB, cartaoID)
	if err != nil {
		return res, err
	}
	comp := info.ciclo.PrimeiraFatura(data)
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		// parcelas em faturas ainda não fechadas na data e → canceladas
		r, err := tx.ExecContext(ctx, `UPDATE parcelas_cartao SET status='cancelada', atualizado_em=?
			WHERE compra_id=? AND status='ativa' AND fatura_id IN (SELECT id FROM faturas WHERE ? < data_fechamento)`,
			s.agora(), id, data.String())
		if err != nil {
			return err
		}
		n, _ := r.RowsAffected()
		res.ParcelasCanceladas = int(n)
		var restante int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM parcelas_cartao WHERE compra_id=? AND status='ativa'`, id).Scan(&restante); err != nil {
			return err
		}
		res.ValorCentavos, res.Competencia = restante, comp.String()
		if restante > 0 {
			r, err := tx.ExecContext(ctx, `INSERT INTO compras_cartao (cartao_id, tipo, descricao, valor_total_centavos, num_parcelas, data_compra,
				competencia_primeira_fatura, categoria_id, pago_por_usuario_id, natureza, beneficiario_usuario_id, compra_original_id,
				estabelecimento, criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?, 'estorno', ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				cartaoID, "Estorno: "+desc, restante, data.String(), comp.String(), catID, pagoPor, natureza, benef, id, estabelecimentoDe(desc),
				uid, uid, s.agora(), s.agora())
			if err != nil {
				return err
			}
			eid, _ := r.LastInsertId()
			res.EstornoID = &eid
			if err := s.inserirParcelas(ctx, tx, cartaoID, info.ciclo, eid, []cartao.Parcela{{Numero: 1, Competencia: comp, Valor: -restante}}); err != nil {
				return err
			}
		}
		return s.auditar(ctx, tx, uid, "compras_cartao", id, "estornar", nil, res)
	})
	return res, err
}

// ---------- Pagamentos de fatura (RN-CAR-08): nunca geram despesa ----------

type PagamentoEntrada struct {
	FaturaID         int64  `json:"fatura_id"`
	ContaID          int64  `json:"conta_id"`
	PagoPorUsuarioID int64  `json:"pago_por_usuario_id"`
	ValorCentavos    int64  `json:"valor_centavos"`
	DataPagamento    string `json:"data_pagamento"`
	Observacoes      string `json:"observacoes"`
}

type PagamentoCriado struct {
	ID     int64    `json:"id"`
	Avisos []string `json:"avisos"`
}

func (s *Servico) PagarFatura(ctx context.Context, uid int64, e PagamentoEntrada) (PagamentoCriado, error) {
	out := PagamentoCriado{Avisos: []string{}}
	if e.PagoPorUsuarioID == 0 {
		e.PagoPorUsuarioID = uid
	}
	v := validador{}
	v.checar(e.ValorCentavos > 0, "valor_centavos", "O valor deve ser maior que zero.")
	v.checar(dataValida(e.DataPagamento), "data_pagamento", "Data inválida.")
	v.checar(contaAtiva(ctx, s.DB, e.ContaID), "conta_id", "Conta inválida ou inativa.")
	if err := v.erro(); err != nil {
		return out, err
	}
	var total, pago int64
	var anterior int
	err := s.DB.QueryRowContext(ctx, `SELECT total_centavos, pago_centavos, anterior_ao_controle FROM v_faturas_resumo WHERE fatura_id=?`,
		e.FaturaID).Scan(&total, &pago, &anterior)
	if errors.Is(err, sql.ErrNoRows) {
		return out, errNaoEncontrado("Fatura")
	}
	if err != nil {
		return out, err
	}
	if anterior == 1 {
		return out, errRegra("FATURA_ANTERIOR_AO_CONTROLE", "Faturas anteriores ao início do controle já contam como quitadas.")
	}
	if e.ValorCentavos > cartao.SaldoDevedor(total, pago) {
		out.Avisos = append(out.Avisos, "PAGAMENTO_EXCEDENTE")
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO pagamentos_fatura (fatura_id, conta_id, pago_por_usuario_id, valor_centavos, data_pagamento, observacoes,
			criado_por, atualizado_por, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			e.FaturaID, e.ContaID, e.PagoPorUsuarioID, e.ValorCentavos, e.DataPagamento, strPtr(e.Observacoes), uid, uid, s.agora(), s.agora())
		if err != nil {
			return err
		}
		out.ID, _ = r.LastInsertId()
		return s.auditar(ctx, tx, uid, "pagamentos_fatura", out.ID, "pagar", nil, e)
	})
	return out, err
}

func (s *Servico) ExcluirPagamentoFatura(ctx context.Context, uid, id int64) error {
	return s.excluirLogico(ctx, uid, "pagamentos_fatura", id)
}
