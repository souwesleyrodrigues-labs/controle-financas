package servico

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"financas/internal/datas"
	"financas/internal/dominio/cartao"
	"financas/internal/importacao"
)

const TamanhoMaxArquivo = 5 << 20 // 5 MB (RN-IMP-01)

func estabelecimentoDe(desc string) *string {
	e := importacao.Estabelecimento(importacao.Normalizar(desc))
	if e == "" {
		return nil
	}
	return &e
}

// ---------- layout por cartão ----------

func (s *Servico) LayoutCartao(ctx context.Context, cartaoID int64) (*importacao.Layout, error) {
	var l importacao.Layout
	err := s.DB.QueryRowContext(ctx, `SELECT delimitador, codificacao, linhas_ignorar_inicio, tem_cabecalho, coluna_data, coluna_descricao,
		coluna_valor, formato_data, separador_decimal, sinal_compra FROM layouts_importacao WHERE cartao_id=?`, cartaoID).
		Scan(&l.Delimitador, &l.Codificacao, &l.LinhasIgnorarInicio, &l.TemCabecalho, &l.ColunaData, &l.ColunaDescricao, &l.ColunaValor,
			&l.FormatoData, &l.SeparadorDecimal, &l.SinalCompra)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

func (s *Servico) SalvarLayout(ctx context.Context, uid, cartaoID int64, l importacao.Layout) error {
	v := validador{}
	v.checar(l.Delimitador == "," || l.Delimitador == ";" || l.Delimitador == "tab", "delimitador", "Delimitador inválido.")
	v.checar(l.Codificacao == "utf-8" || l.Codificacao == "iso-8859-1", "codificacao", "Codificação inválida.")
	v.checar(l.LinhasIgnorarInicio >= 0, "linhas_ignorar_inicio", "Valor inválido.")
	v.checar(l.ColunaData >= 0 && l.ColunaDescricao >= 0 && l.ColunaValor >= 0, "coluna_data", "Colunas inválidas.")
	v.checar(l.ColunaData != l.ColunaDescricao && l.ColunaData != l.ColunaValor && l.ColunaDescricao != l.ColunaValor, "coluna_valor", "Escolha colunas diferentes.")
	v.checar(l.FormatoData == "DD/MM/AAAA" || l.FormatoData == "AAAA-MM-DD" || l.FormatoData == "DD/MM/AA", "formato_data", "Formato inválido.")
	v.checar(l.SeparadorDecimal == "," || l.SeparadorDecimal == ".", "separador_decimal", "Separador inválido.")
	v.checar(l.SinalCompra == "positivo" || l.SinalCompra == "negativo", "sinal_compra", "Sinal inválido.")
	if err := v.erro(); err != nil {
		return err
	}
	if _, err := carregarCartao(ctx, s.DB, cartaoID); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO layouts_importacao (cartao_id, delimitador, codificacao, linhas_ignorar_inicio, tem_cabecalho,
			coluna_data, coluna_descricao, coluna_valor, formato_data, separador_decimal, sinal_compra, criado_em, atualizado_em)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(cartao_id) DO UPDATE SET delimitador=excluded.delimitador,
			codificacao=excluded.codificacao, linhas_ignorar_inicio=excluded.linhas_ignorar_inicio, tem_cabecalho=excluded.tem_cabecalho,
			coluna_data=excluded.coluna_data, coluna_descricao=excluded.coluna_descricao, coluna_valor=excluded.coluna_valor,
			formato_data=excluded.formato_data, separador_decimal=excluded.separador_decimal, sinal_compra=excluded.sinal_compra,
			atualizado_em=excluded.atualizado_em`,
			cartaoID, l.Delimitador, l.Codificacao, l.LinhasIgnorarInicio, l.TemCabecalho, l.ColunaData, l.ColunaDescricao, l.ColunaValor,
			l.FormatoData, l.SeparadorDecimal, l.SinalCompra, s.agora(), s.agora())
		if err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "layouts_importacao", cartaoID, "atualizar", nil, l)
	})
}

type PreviaArquivo struct {
	Formato string `json:"formato"`
	importacao.Previa
	TestadoLinhas int                    `json:"linhas_lidas"` // com o layout sugerido
	TestadoErros  []importacao.ErroLinha `json:"erros"`
}

// Previa mostra as 10 primeiras linhas e um layout sugerido (RN-IMP-01).
func (s *Servico) Previa(b []byte) PreviaArquivo {
	if importacao.EhOFX(b) {
		ls, erros := importacao.LerOFX(b)
		return PreviaArquivo{Formato: "ofx", TestadoLinhas: len(ls), TestadoErros: erros}
	}
	p := importacao.SugerirLayout(b)
	ls, erros := importacao.LerCSV(b, p.Layout)
	if erros == nil {
		erros = []importacao.ErroLinha{}
	}
	return PreviaArquivo{Formato: "csv", Previa: p, TestadoLinhas: len(ls), TestadoErros: erros}
}

// ---------- DTOs ----------

type Importacao struct {
	ID                int64   `json:"id"`
	CartaoID          int64   `json:"cartao_id"`
	CartaoNome        string  `json:"cartao_nome"`
	CompetenciaFatura string  `json:"competencia_fatura"`
	Formato           string  `json:"formato"`
	NomeArquivo       string  `json:"nome_arquivo"`
	Status            string  `json:"status"`
	TotalLinhas       int     `json:"total_linhas"`
	TotalNovas        int     `json:"total_novas"`
	TotalDuplicadas   int     `json:"total_duplicadas"`
	TotalConciliadas  int     `json:"total_conciliadas"`
	TotalIgnoradas    int     `json:"total_ignoradas"`
	CriadoPor         int64   `json:"criado_por"`
	CriadoEm          string  `json:"criado_em"`
	ConfirmadoEm      *string `json:"confirmado_em"`
}

type TransacaoImportada struct {
	ID                  int64   `json:"id"`
	Linha               int     `json:"linha"`
	Data                string  `json:"data"`
	DescricaoOriginal   string  `json:"descricao_original"`
	Estabelecimento     string  `json:"estabelecimento"`
	ValorCentavos       int64   `json:"valor_centavos"` // + compra / − crédito
	TipoDetectado       string  `json:"tipo_detectado"`
	ParcelaNumero       *int    `json:"parcela_numero"`
	ParcelaTotal        *int    `json:"parcela_total"`
	RecorrenteSugerido  bool    `json:"recorrente_sugerido"`
	CategoriaSugeridaID *int64  `json:"categoria_sugerida_id"`
	Situacao            string  `json:"situacao"`
	Decisao             string  `json:"decisao"`
	CompraConciliadaID  *int64  `json:"compra_conciliada_id"`
	CompraConciliada    *string `json:"compra_conciliada_descricao"`
	CategoriaFinalID    *int64  `json:"categoria_final_id"`
	NaturezaFinal       *string `json:"natureza_final"`
	BeneficiarioFinalID *int64  `json:"beneficiario_final_id"`
	PagoPorFinalID      *int64  `json:"pago_por_final_id"`
	CompraGeradaID      *int64  `json:"compra_gerada_id"`
	Efetivada           bool    `json:"efetivada"`
}

type ResumoImportacao struct {
	ImportarQtd          int   `json:"importar_qtd"`
	ImportarCentavos     int64 `json:"importar_centavos"`
	ConciliarQtd         int   `json:"conciliar_qtd"`
	IgnorarQtd           int   `json:"ignorar_qtd"`
	TotalArquivoCentavos int64 `json:"total_arquivo_centavos"` // soma de compras, encargos e estornos do arquivo
}

type ImportacaoDetalhe struct {
	Importacao
	Transacoes    []TransacaoImportada   `json:"transacoes"`
	Resumo        ResumoImportacao       `json:"resumo"`
	LinhasComErro []importacao.ErroLinha `json:"linhas_com_erro"` // só na resposta do envio
}

const colunasImp = `i.id, i.cartao_id, c.nome, i.competencia_fatura, i.formato, i.nome_arquivo, i.status, i.total_linhas, i.total_novas,
	i.total_duplicadas, i.total_conciliadas, i.total_ignoradas, i.criado_por, i.criado_em, i.confirmado_em`

func scanImp(sc interface{ Scan(...any) error }) (Importacao, error) {
	var i Importacao
	err := sc.Scan(&i.ID, &i.CartaoID, &i.CartaoNome, &i.CompetenciaFatura, &i.Formato, &i.NomeArquivo, &i.Status, &i.TotalLinhas,
		&i.TotalNovas, &i.TotalDuplicadas, &i.TotalConciliadas, &i.TotalIgnoradas, &i.CriadoPor, &i.CriadoEm, &i.ConfirmadoEm)
	return i, err
}

func (s *Servico) Importacoes(ctx context.Context) ([]Importacao, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+colunasImp+` FROM importacoes i JOIN cartoes c ON c.id=i.cartao_id ORDER BY i.id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Importacao{}
	for rows.Next() {
		i, err := scanImp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Servico) ImportacaoDetalhe(ctx context.Context, id int64) (ImportacaoDetalhe, error) {
	var d ImportacaoDetalhe
	i, err := scanImp(s.DB.QueryRowContext(ctx, `SELECT `+colunasImp+` FROM importacoes i JOIN cartoes c ON c.id=i.cartao_id WHERE i.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, errNaoEncontrado("Importação")
	}
	if err != nil {
		return d, err
	}
	d.Importacao, d.Transacoes, d.LinhasComErro = i, []TransacaoImportada{}, []importacao.ErroLinha{}
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.linha, t.data, t.descricao_original, t.estabelecimento, t.valor_centavos, t.tipo_detectado,
		t.parcela_numero, t.parcela_total, t.recorrente_sugerido, t.categoria_sugerida_id, t.situacao, t.decisao, t.compra_conciliada_id,
		cc.descricao || ' (' || strftime('%d/%m', cc.data_compra) || ')', t.categoria_final_id, t.natureza_final, t.beneficiario_final_id,
		t.pago_por_final_id, t.compra_gerada_id, t.efetivada
		FROM transacoes_importadas t LEFT JOIN compras_cartao cc ON cc.id=t.compra_conciliada_id
		WHERE t.importacao_id=? ORDER BY t.data, t.linha`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var t TransacaoImportada
		if err := rows.Scan(&t.ID, &t.Linha, &t.Data, &t.DescricaoOriginal, &t.Estabelecimento, &t.ValorCentavos, &t.TipoDetectado,
			&t.ParcelaNumero, &t.ParcelaTotal, &t.RecorrenteSugerido, &t.CategoriaSugeridaID, &t.Situacao, &t.Decisao, &t.CompraConciliadaID,
			&t.CompraConciliada, &t.CategoriaFinalID, &t.NaturezaFinal, &t.BeneficiarioFinalID, &t.PagoPorFinalID, &t.CompraGeradaID,
			&t.Efetivada); err != nil {
			return d, err
		}
		switch t.Decisao {
		case "importar":
			d.Resumo.ImportarQtd++
			d.Resumo.ImportarCentavos += t.ValorCentavos
		case "conciliar":
			d.Resumo.ConciliarQtd++
		default:
			d.Resumo.IgnorarQtd++
		}
		if t.TipoDetectado != importacao.TipoPagamento && t.TipoDetectado != importacao.TipoSaldoAnterior {
			d.Resumo.TotalArquivoCentavos += t.ValorCentavos
		}
		d.Transacoes = append(d.Transacoes, t)
	}
	return d, rows.Err()
}

// ---------- envio ----------

// Importar lê o arquivo, grava a importação em revisão e analisa as linhas.
func (s *Servico) Importar(ctx context.Context, uid, cartaoID int64, competencia, nome string, b []byte) (ImportacaoDetalhe, error) {
	if len(b) > TamanhoMaxArquivo {
		return ImportacaoDetalhe{}, &Erro{http.StatusRequestEntityTooLarge, "ARQUIVO_GRANDE", "O arquivo passa de 5 MB.", nil}
	}
	info, err := carregarCartao(ctx, s.DB, cartaoID)
	if err != nil {
		return ImportacaoDetalhe{}, err
	}
	// RN-IMP-02 (caso de teste 9): o mesmo arquivo não entra duas vezes
	hash := importacao.HashArquivo(b)
	var existente int64
	var status string
	if err := s.DB.QueryRowContext(ctx, `SELECT id, status FROM importacoes WHERE cartao_id=? AND hash_arquivo=? AND status<>'descartada'`,
		cartaoID, hash).Scan(&existente, &status); err == nil {
		if status == "confirmada" {
			return ImportacaoDetalhe{}, &Erro{http.StatusConflict, "IMPORTACAO_DUPLICADA", "Este arquivo já foi importado.",
				map[string]string{"importacao_id": fmt.Sprint(existente)}}
		}
		return s.ImportacaoDetalhe(ctx, existente)
	}

	formato := "csv"
	var linhas []importacao.Linha
	var erros []importacao.ErroLinha
	if importacao.EhOFX(b) {
		formato = "ofx"
		linhas, erros = importacao.LerOFX(b)
	} else {
		l, err := s.LayoutCartao(ctx, cartaoID)
		if err != nil {
			return ImportacaoDetalhe{}, err
		}
		if l == nil {
			return ImportacaoDetalhe{}, errRegra("LAYOUT_AUSENTE", "Configure as colunas do CSV deste cartão antes de importar.")
		}
		linhas, erros = importacao.LerCSV(b, *l)
	}
	if len(linhas) == 0 {
		return ImportacaoDetalhe{}, &Erro{http.StatusBadRequest, "ARQUIVO_SEM_TRANSACOES", "Nenhuma transação foi reconhecida no arquivo.", nil}
	}
	// competência da fatura: informada ou a da maior data do arquivo (RN-IMP-01)
	if competencia == "" {
		maior := linhas[0].Data
		for _, l := range linhas {
			maior = max(maior, l.Data)
		}
		d, _ := datas.ParseData(maior)
		competencia = info.ciclo.PrimeiraFatura(d).String()
	} else if !compValida(competencia) {
		return ImportacaoDetalhe{}, errValidacao(map[string]string{"competencia": "Competência inválida."})
	}

	impressoes := importacao.Impressoes(cartaoID, linhas)
	var id int64
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO importacoes (cartao_id, competencia_fatura, formato, nome_arquivo, hash_arquivo, status,
			total_linhas, criado_por, criado_em) VALUES (?,?,?,?,?, 'em_revisao', ?,?,?)`,
			cartaoID, competencia, formato, nome, hash, len(linhas), uid, s.agora())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		for i, l := range linhas {
			norm := importacao.Normalizar(l.Descricao)
			var k, n *int
			if kk, nn, _, ok := importacao.Parcela(norm); ok {
				k, n = &kk, &nn
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO transacoes_importadas (importacao_id, linha, data, descricao_original,
				descricao_normalizada, estabelecimento, valor_centavos, fitid, impressao_digital, tipo_detectado, parcela_numero, parcela_total,
				situacao, decisao) VALUES (?,?,?,?,?,?,?,?,?,?,?,?, 'nova', 'importar')`,
				id, l.Numero, l.Data, l.Descricao, norm, importacao.Estabelecimento(norm), l.Valor, strPtr(l.FITID), impressoes[i],
				importacao.Tipo(norm, l.Valor), k, n); err != nil {
				return err
			}
		}
		return s.analisar(ctx, tx, id, nil)
	})
	if err != nil {
		return ImportacaoDetalhe{}, err
	}
	d, err := s.ImportacaoDetalhe(ctx, id)
	if erros != nil {
		d.LinhasComErro = erros
	}
	return d, err
}

// ---------- análise (RN-IMP-06 a 12) ----------

type regra struct {
	id      int64
	padrao  string
	cat     int64
	usuario bool
	vezes   int
}

func (s *Servico) regras(ctx context.Context, q querier) ([]regra, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, padrao, categoria_id, origem='usuario', vezes_aplicada FROM regras_categorizacao`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []regra
	for rows.Next() {
		var r regra
		if err := rows.Scan(&r.id, &r.padrao, &r.cat, &r.usuario, &r.vezes); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// sugerir: padrão contido no estabelecimento; maior padrão, depois usuário, depois mais usada (RN-IMP-10).
func sugerir(rs []regra, estab string) *regra {
	var melhor *regra
	for i := range rs {
		r := &rs[i]
		if r.padrao == "" || !strings.Contains(estab, r.padrao) {
			continue
		}
		if melhor == nil || len(r.padrao) > len(melhor.padrao) ||
			(len(r.padrao) == len(melhor.padrao) && (r.usuario && !melhor.usuario ||
				r.usuario == melhor.usuario && r.vezes > melhor.vezes)) {
			melhor = r
		}
	}
	return melhor
}

type linhaAnalise struct {
	id, valor int64
	data      string
	estab     string
	tipo      string
	k, n      *int
	impressao string
}

// analisar recalcula situação, decisão, conciliação e sugestões. Com soLinha,
// reanalisa só aquela linha e preserva categoria e natureza já editadas.
func (s *Servico) analisar(ctx context.Context, tx *sql.Tx, impID int64, soLinha *int64) error {
	var cartaoID int64
	var compS string
	if err := tx.QueryRowContext(ctx, `SELECT cartao_id, competencia_fatura FROM importacoes WHERE id=?`, impID).Scan(&cartaoID, &compS); err != nil {
		return err
	}
	F, _ := datas.ParseCompetencia(compS)
	info, err := carregarCartao(ctx, tx, cartaoID)
	if err != nil {
		return err
	}
	rs, err := s.regras(ctx, tx)
	if err != nil {
		return err
	}
	outros, _ := categoriaPorNome(ctx, tx, "despesa", "Outros")
	tarifas, _ := categoriaPorNome(ctx, tx, "despesa", "Tarifas e encargos")

	q := `SELECT id, data, estabelecimento, valor_centavos, tipo_detectado, parcela_numero, parcela_total, impressao_digital
		FROM transacoes_importadas WHERE importacao_id=?`
	args := []any{impID}
	if soLinha != nil {
		q += ` AND id=?`
		args = append(args, *soLinha)
	}
	rows, err := tx.QueryContext(ctx, q+` ORDER BY data, linha`, args...)
	if err != nil {
		return err
	}
	var ls []linhaAnalise
	for rows.Next() {
		var l linhaAnalise
		if err := rows.Scan(&l.id, &l.data, &l.estab, &l.valor, &l.tipo, &l.k, &l.n, &l.impressao); err != nil {
			rows.Close()
			return err
		}
		ls = append(ls, l)
	}
	rows.Close()

	// compras já escolhidas por outras linhas desta importação não podem ser reusadas
	usadas := map[int64]bool{}
	if soLinha != nil {
		r2, err := tx.QueryContext(ctx, `SELECT compra_conciliada_id FROM transacoes_importadas WHERE importacao_id=? AND id<>?
			AND compra_conciliada_id IS NOT NULL AND tipo_detectado<>'parcela'`, impID, *soLinha)
		if err != nil {
			return err
		}
		for r2.Next() {
			var c int64
			r2.Scan(&c)
			usadas[c] = true
		}
		r2.Close()
	}

	for _, l := range ls {
		situacao, decisao := "nova", "importar"
		var conciliada, sugerida *int64
		recorrente := false
		var regraUsada *regra
		switch {
		case l.tipo == importacao.TipoPagamento || l.tipo == importacao.TipoSaldoAnterior:
			situacao, decisao = "ignoravel", "ignorar"
		case existe(ctx, tx, `SELECT 1 FROM transacoes_importadas WHERE impressao_digital=? AND efetivada=1`, l.impressao):
			situacao, decisao = "duplicada", "ignorar"
		default:
			if c := s.candidata(ctx, tx, cartaoID, F, l, usadas); c != nil {
				situacao, decisao, conciliada = "conciliavel", "conciliar", c
				if l.tipo != importacao.TipoParcela {
					usadas[*c] = true
				}
			}
			if regraUsada = sugerir(rs, l.estab); regraUsada != nil {
				sugerida = &regraUsada.cat
			} else if l.tipo == importacao.TipoEncargo && tarifas != 0 {
				sugerida = &tarifas // RN-IMP-09: encargo vai para "Tarifas e encargos"
			}
			if l.tipo == importacao.TipoCompra || l.tipo == importacao.TipoParcela {
				recorrente = s.recorrenteSugerido(ctx, tx, cartaoID, F, l)
			}
		}
		final := sugerida
		if final == nil {
			final = &outros // sem sugestão
		}
		if soLinha != nil {
			_, err = tx.ExecContext(ctx, `UPDATE transacoes_importadas SET situacao=?, decisao=?, compra_conciliada_id=?, recorrente_sugerido=?
				WHERE id=?`, situacao, decisao, conciliada, recorrente, l.id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE transacoes_importadas SET situacao=?, decisao=?, compra_conciliada_id=?, recorrente_sugerido=?,
				categoria_sugerida_id=?, categoria_final_id=?, natureza_final='compartilhada', beneficiario_final_id=NULL, pago_por_final_id=?
				WHERE id=?`, situacao, decisao, conciliada, recorrente, sugerida, *final, info.titular, l.id)
		}
		if err != nil {
			return err
		}
	}
	return s.atualizarTotais(ctx, tx, impID)
}

func (s *Servico) atualizarTotais(ctx context.Context, tx *sql.Tx, impID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE importacoes SET
		total_novas=(SELECT COUNT(*) FROM transacoes_importadas WHERE importacao_id=? AND decisao='importar'),
		total_conciliadas=(SELECT COUNT(*) FROM transacoes_importadas WHERE importacao_id=? AND decisao='conciliar'),
		total_duplicadas=(SELECT COUNT(*) FROM transacoes_importadas WHERE importacao_id=? AND situacao='duplicada'),
		total_ignoradas=(SELECT COUNT(*) FROM transacoes_importadas WHERE importacao_id=? AND decisao='ignorar')
		WHERE id=?`, impID, impID, impID, impID, impID)
	return err
}

// candidata para conciliação (RN-IMP-08).
func (s *Servico) candidata(ctx context.Context, tx *sql.Tx, cartaoID int64, F datas.Competencia, l linhaAnalise, usadas map[int64]bool) *int64 {
	d, _ := datas.ParseData(l.data)
	de, ate := d.AddDias(-3).String(), d.AddDias(3).String()
	var rows *sql.Rows
	var err error
	switch l.tipo {
	case importacao.TipoCompra, importacao.TipoEncargo:
		tipos := "'compra'"
		if l.tipo == importacao.TipoEncargo {
			tipos = "'encargo','tarifa'"
		}
		rows, err = tx.QueryContext(ctx, `SELECT c.id FROM compras_cartao c
			WHERE c.cartao_id=? AND c.tipo IN (`+tipos+`) AND c.num_parcelas=1 AND c.valor_total_centavos=? AND c.excluido_em IS NULL
			  AND c.data_compra BETWEEN ? AND ?
			  AND NOT EXISTS (SELECT 1 FROM transacoes_importadas t WHERE t.efetivada=1 AND (t.compra_conciliada_id=c.id OR t.compra_gerada_id=c.id))
			ORDER BY abs(julianday(c.data_compra) - julianday(?)), c.id`, cartaoID, l.valor, de, ate, l.data)
	case importacao.TipoParcela:
		if l.k == nil || l.n == nil {
			return nil
		}
		rows, err = tx.QueryContext(ctx, `SELECT c.id FROM compras_cartao c
			JOIN parcelas_cartao p ON p.compra_id=c.id AND p.numero=? AND p.valor_centavos=? AND p.status='ativa'
			WHERE c.cartao_id=? AND c.num_parcelas=? AND c.competencia_primeira_fatura=? AND c.excluido_em IS NULL
			  AND (c.estabelecimento=? OR abs(julianday(c.data_compra) - julianday(?)) <= 3)
			ORDER BY c.id`, *l.k, l.valor, cartaoID, *l.n, F.AddMeses(-(*l.k - 1)).String(), l.estab, l.data)
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		if !usadas[id] {
			return &id
		}
	}
	return nil
}

// recorrenteSugerido: estabelecimento em ≥ 2 competências entre F e F−2, valores a ±10% da média (RN-IMP-11).
func (s *Servico) recorrenteSugerido(ctx context.Context, tx *sql.Tx, cartaoID int64, F datas.Competencia, l linhaAnalise) bool {
	if l.estab == "" {
		return false
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.competencia, p.valor_centavos FROM parcelas_cartao p JOIN compras_cartao c ON c.id=p.compra_id
		WHERE c.cartao_id=? AND c.estabelecimento=? AND c.tipo='compra' AND c.excluido_em IS NULL AND p.status='ativa'
		  AND p.competencia BETWEEN ? AND ?`, cartaoID, l.estab, F.AddMeses(-2).String(), F.AddMeses(-1).String())
	if err != nil {
		return false
	}
	defer rows.Close()
	comps := map[string]bool{F.String(): true}
	valores := []int64{l.valor}
	for rows.Next() {
		var c string
		var v int64
		rows.Scan(&c, &v)
		comps[c] = true
		valores = append(valores, v)
	}
	if len(comps) < 2 {
		return false
	}
	var soma int64
	for _, v := range valores {
		soma += v
	}
	media := soma / int64(len(valores))
	for _, v := range valores {
		if d := v - media; d*10 > media || -d*10 > media {
			return false
		}
	}
	return true
}

// ---------- edição na revisão ----------

type EdicaoTransacao struct {
	Decisao             *string `json:"decisao"`
	CategoriaFinalID    *int64  `json:"categoria_final_id"`
	NaturezaFinal       *string `json:"natureza_final"`
	BeneficiarioFinalID *int64  `json:"beneficiario_final_id"`
	PagoPorFinalID      *int64  `json:"pago_por_final_id"`
	ParcelaNumero       *int    `json:"parcela_numero"` // 0 com 0 = não é parcela
	ParcelaTotal        *int    `json:"parcela_total"`
}

func (s *Servico) emRevisao(ctx context.Context, q querier, impID int64) error {
	var st string
	err := q.QueryRowContext(ctx, `SELECT status FROM importacoes WHERE id=?`, impID).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return errNaoEncontrado("Importação")
	}
	if err == nil && st != "em_revisao" {
		return errRegra("IMPORTACAO_ENCERRADA", "Esta importação já foi confirmada ou descartada.")
	}
	return err
}

func (s *Servico) AtualizarTransacoes(ctx context.Context, uid, impID int64, ids []int64, e EdicaoTransacao) error {
	if err := s.emRevisao(ctx, s.DB, impID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return errValidacao(map[string]string{"ids": "Selecione ao menos uma linha."})
	}
	v := validador{}
	if e.Decisao != nil {
		v.checar(*e.Decisao == "importar" || *e.Decisao == "conciliar" || *e.Decisao == "ignorar", "decisao", "Decisão inválida.")
	}
	if e.NaturezaFinal != nil {
		v.checar(*e.NaturezaFinal == "compartilhada" || (*e.NaturezaFinal == "individual" && e.BeneficiarioFinalID != nil), "natureza_final",
			"Natureza individual exige o beneficiário.")
	}
	if e.CategoriaFinalID != nil {
		v.checar(existe(ctx, s.DB, `SELECT 1 FROM categorias WHERE id=? AND tipo='despesa' AND ativa=1`, *e.CategoriaFinalID),
			"categoria_final_id", "Escolha uma categoria de despesa.")
	}
	if e.ParcelaNumero != nil || e.ParcelaTotal != nil {
		k, n := deref(e.ParcelaNumero), deref(e.ParcelaTotal)
		v.checar(len(ids) == 1, "parcela_numero", "A parcela é editada linha a linha.")
		v.checar((k == 0 && n == 0) || (k >= 1 && k <= n && n >= 2 && n <= 48), "parcela_numero", "Parcela inválida (k/n, até 48).")
	}
	if err := v.erro(); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for _, tid := range ids {
			var tipo string
			var conciliada *int64
			if err := tx.QueryRowContext(ctx, `SELECT tipo_detectado, compra_conciliada_id FROM transacoes_importadas WHERE id=? AND importacao_id=?`,
				tid, impID).Scan(&tipo, &conciliada); err != nil {
				return errNaoEncontrado("Linha")
			}
			if e.ParcelaNumero != nil || e.ParcelaTotal != nil {
				k, n := deref(e.ParcelaNumero), deref(e.ParcelaTotal)
				novoTipo := tipo
				var pk, pn *int
				if k > 0 {
					novoTipo, pk, pn = importacao.TipoParcela, &k, &n
				} else if tipo == importacao.TipoParcela {
					novoTipo = importacao.TipoCompra
				}
				if tipo == importacao.TipoEstorno || tipo == importacao.TipoPagamento || tipo == importacao.TipoSaldoAnterior {
					return errRegra("PARCELA_INVALIDA", "Créditos e pagamentos não têm parcela.")
				}
				if _, err := tx.ExecContext(ctx, `UPDATE transacoes_importadas SET parcela_numero=?, parcela_total=?, tipo_detectado=? WHERE id=?`,
					pk, pn, novoTipo, tid); err != nil {
					return err
				}
				if err := s.analisar(ctx, tx, impID, &tid); err != nil {
					return err
				}
				tipo = novoTipo
				tx.QueryRowContext(ctx, `SELECT compra_conciliada_id FROM transacoes_importadas WHERE id=?`, tid).Scan(&conciliada)
			}
			if e.Decisao != nil {
				switch {
				case *e.Decisao == "importar" && (tipo == importacao.TipoPagamento || tipo == importacao.TipoSaldoAnterior):
					return errRegra("DECISAO_INVALIDA", "Pagamentos e saldo anterior não viram lançamentos; pague a fatura em Cartões.")
				case *e.Decisao == "conciliar" && conciliada == nil:
					return errRegra("DECISAO_INVALIDA", "Não há lançamento correspondente para conciliar.")
				}
				if _, err := tx.ExecContext(ctx, `UPDATE transacoes_importadas SET decisao=? WHERE id=?`, *e.Decisao, tid); err != nil {
					return err
				}
			}
			if e.CategoriaFinalID != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE transacoes_importadas SET categoria_final_id=? WHERE id=?`, *e.CategoriaFinalID, tid); err != nil {
					return err
				}
			}
			if e.NaturezaFinal != nil {
				var b *int64
				if *e.NaturezaFinal == "individual" {
					b = e.BeneficiarioFinalID
				}
				if _, err := tx.ExecContext(ctx, `UPDATE transacoes_importadas SET natureza_final=?, beneficiario_final_id=? WHERE id=?`,
					*e.NaturezaFinal, b, tid); err != nil {
					return err
				}
			}
			if e.PagoPorFinalID != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE transacoes_importadas SET pago_por_final_id=? WHERE id=?`, *e.PagoPorFinalID, tid); err != nil {
					return err
				}
			}
		}
		return s.atualizarTotais(ctx, tx, impID)
	})
}

// TrocarFatura muda a competência da fatura e refaz a análise (desfaz edições).
func (s *Servico) TrocarFatura(ctx context.Context, uid, impID int64, competencia string) error {
	if err := s.emRevisao(ctx, s.DB, impID); err != nil {
		return err
	}
	if !compValida(competencia) {
		return errValidacao(map[string]string{"competencia": "Competência inválida."})
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE importacoes SET competencia_fatura=? WHERE id=?`, competencia, impID); err != nil {
			return err
		}
		return s.analisar(ctx, tx, impID, nil)
	})
}

func (s *Servico) DescartarImportacao(ctx context.Context, uid, impID int64) error {
	if err := s.emRevisao(ctx, s.DB, impID); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE importacoes SET status='descartada' WHERE id=?`, impID); err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "importacoes", impID, "atualizar", nil, map[string]string{"status": "descartada"})
	})
}

// ---------- confirmação (RN-IMP-13): tudo ou nada ----------

type linhaConfirmar struct {
	id, valor                        int64
	data, desc, estab, tipo, decisao string
	k, n                             *int
	sugerida, final, benef, pagoPor  *int64
	natureza                         *string
	conciliada                       *int64
	impressao                        string
}

func (s *Servico) ConfirmarImportacao(ctx context.Context, uid, impID int64) (ImportacaoDetalhe, error) {
	if err := s.emRevisao(ctx, s.DB, impID); err != nil {
		return ImportacaoDetalhe{}, err
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var cartaoID int64
		var compS, nome string
		tx.QueryRowContext(ctx, `SELECT cartao_id, competencia_fatura, nome_arquivo FROM importacoes WHERE id=?`, impID).Scan(&cartaoID, &compS, &nome)
		F, _ := datas.ParseCompetencia(compS)
		info, err := carregarCartao(ctx, tx, cartaoID)
		if err != nil {
			return err
		}
		rs, err := s.regras(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, valor_centavos, data, descricao_original, estabelecimento, tipo_detectado, decisao,
			parcela_numero, parcela_total, categoria_sugerida_id, categoria_final_id, beneficiario_final_id, pago_por_final_id, natureza_final,
			compra_conciliada_id, impressao_digital FROM transacoes_importadas WHERE importacao_id=? AND decisao<>'ignorar' ORDER BY data, linha`, impID)
		if err != nil {
			return err
		}
		var ls []linhaConfirmar
		for rows.Next() {
			var l linhaConfirmar
			if err := rows.Scan(&l.id, &l.valor, &l.data, &l.desc, &l.estab, &l.tipo, &l.decisao, &l.k, &l.n, &l.sugerida, &l.final,
				&l.benef, &l.pagoPor, &l.natureza, &l.conciliada, &l.impressao); err != nil {
				rows.Close()
				return err
			}
			ls = append(ls, l)
		}
		rows.Close()

		for _, l := range ls {
			if existe(ctx, tx, `SELECT 1 FROM transacoes_importadas WHERE impressao_digital=? AND efetivada=1`, l.impressao) {
				return errRegra("IMPORTACAO_DESATUALIZADA", "Uma das linhas já entrou por outra importação. Troque a fatura para reanalisar.")
			}
			var gerada *int64
			switch l.decisao {
			case "conciliar":
				if l.conciliada == nil || !existe(ctx, tx, `SELECT 1 FROM compras_cartao WHERE id=? AND excluido_em IS NULL`, *l.conciliada) {
					return errRegra("CONCILIACAO_INVALIDA", "O lançamento conciliado não existe mais. Troque a fatura para reanalisar.")
				}
			case "importar":
				id, err := s.criarCompraImportada(ctx, tx, uid, cartaoID, info, F, l, nome)
				if err != nil {
					return err
				}
				gerada = &id
				// aprendizado: categoria diferente da sugerida vira regra (RN-IMP-13)
				if l.estab != "" && l.final != nil {
					if l.sugerida == nil || *l.sugerida != *l.final {
						if _, err := tx.ExecContext(ctx, `INSERT INTO regras_categorizacao (padrao, categoria_id, origem, vezes_aplicada, criado_em, atualizado_em)
							VALUES (?,?, 'aprendida', 1, ?,?) ON CONFLICT(padrao) DO UPDATE SET categoria_id=excluded.categoria_id,
							vezes_aplicada=vezes_aplicada+1, atualizado_em=excluded.atualizado_em`, l.estab, *l.final, s.agora(), s.agora()); err != nil {
							return err
						}
					} else if r := sugerir(rs, l.estab); r != nil && r.cat == *l.final {
						tx.ExecContext(ctx, `UPDATE regras_categorizacao SET vezes_aplicada=vezes_aplicada+1, atualizado_em=? WHERE id=?`, s.agora(), r.id)
					}
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE transacoes_importadas SET efetivada=1, compra_gerada_id=? WHERE id=?`, gerada, l.id); err != nil {
				return err
			}
		}
		if err := s.atualizarTotais(ctx, tx, impID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE importacoes SET status='confirmada', confirmado_por=?, confirmado_em=? WHERE id=?`,
			uid, s.agora(), impID); err != nil {
			return err
		}
		return s.auditar(ctx, tx, uid, "importacoes", impID, "confirmar_importacao", nil, map[string]int{"linhas": len(ls)})
	})
	if err != nil {
		return ImportacaoDetalhe{}, err
	}
	return s.ImportacaoDetalhe(ctx, impID)
}

// criarCompraImportada aplica a RN-IMP-09.
func (s *Servico) criarCompraImportada(ctx context.Context, tx *sql.Tx, uid, cartaoID int64, info infoCartao, F datas.Competencia,
	l linhaConfirmar, arquivo string) (int64, error) {
	tipo, n, total := "compra", 1, l.valor
	primeira := F
	var informado *int64
	var ps []cartao.Parcela
	switch l.tipo {
	case importacao.TipoParcela:
		k, nn := deref(l.k), deref(l.n)
		n, total, informado = nn, l.valor*int64(nn), &l.valor
		primeira = F.AddMeses(-(k - 1))
		ps = cartao.GerarParcelas(total, n, primeira, l.valor)
	case importacao.TipoEstorno:
		tipo, total = "estorno", -l.valor
		ps = []cartao.Parcela{{Numero: 1, Competencia: F, Valor: l.valor}}
	case importacao.TipoEncargo:
		tipo = "encargo"
		ps = cartao.GerarParcelas(total, 1, F, 0)
	case importacao.TipoCompra:
		ps = cartao.GerarParcelas(total, 1, F, 0)
	default:
		return 0, errRegra("DECISAO_INVALIDA", "Este tipo de linha não pode ser importado.")
	}
	if total <= 0 {
		return 0, errRegra("DECISAO_INVALIDA", "Linha com valor inválido para importar: "+l.desc)
	}
	natureza := "compartilhada"
	if l.natureza != nil {
		natureza = *l.natureza
	}
	var benef *int64
	if natureza == "individual" {
		benef = l.benef
		if benef == nil {
			return 0, errRegra("NATUREZA_INVALIDA", "Linha individual sem beneficiário: "+l.desc)
		}
	}
	pagoPor := info.titular
	if l.pagoPor != nil {
		pagoPor = *l.pagoPor
	}
	modo := "calculado"
	if informado != nil {
		modo = "informado"
	}
	desc := strings.TrimSpace(l.desc)
	r, err := tx.ExecContext(ctx, `INSERT INTO compras_cartao (cartao_id, tipo, descricao, estabelecimento, valor_total_centavos, num_parcelas,
		modo_valor_parcela, valor_parcela_informado_centavos, data_compra, competencia_primeira_fatura, categoria_id, pago_por_usuario_id,
		natureza, beneficiario_usuario_id, observacoes, criado_por, atualizado_por, criado_em, atualizado_em)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		cartaoID, tipo, desc, strPtr(l.estab), total, n, modo, informado, l.data, primeira.String(), deref(l.final), pagoPor,
		natureza, benef, "Importado de "+arquivo, uid, uid, s.agora(), s.agora())
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	if err := s.inserirParcelas(ctx, tx, cartaoID, info.ciclo, id, ps); err != nil {
		return 0, err
	}
	return id, s.auditar(ctx, tx, uid, "compras_cartao", id, "criar", nil, map[string]any{"importacao_transacao_id": l.id})
}

// ---------- regras de categorização ----------

type RegraCategorizacao struct {
	ID            int64  `json:"id"`
	Padrao        string `json:"padrao"`
	CategoriaID   int64  `json:"categoria_id"`
	CategoriaNome string `json:"categoria_nome"`
	Origem        string `json:"origem"`
	VezesAplicada int    `json:"vezes_aplicada"`
}

func (s *Servico) RegrasCategorizacao(ctx context.Context) ([]RegraCategorizacao, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.padrao, r.categoria_id, c.nome, r.origem, r.vezes_aplicada
		FROM regras_categorizacao r JOIN categorias c ON c.id=r.categoria_id ORDER BY r.origem DESC, r.padrao`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RegraCategorizacao{}
	for rows.Next() {
		var r RegraCategorizacao
		if err := rows.Scan(&r.ID, &r.Padrao, &r.CategoriaID, &r.CategoriaNome, &r.Origem, &r.VezesAplicada); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type RegraEntrada struct {
	Padrao      string `json:"padrao"`
	CategoriaID int64  `json:"categoria_id"`
}

func (s *Servico) CriarRegra(ctx context.Context, uid int64, e RegraEntrada) (int64, error) {
	p := importacao.Estabelecimento(importacao.Normalizar(e.Padrao))
	v := validador{}
	v.checar(len(p) >= 3, "padrao", "Use pelo menos 3 letras.")
	v.checar(existe(ctx, s.DB, `SELECT 1 FROM categorias WHERE id=? AND tipo='despesa'`, e.CategoriaID), "categoria_id", "Escolha uma categoria de despesa.")
	if err := v.erro(); err != nil {
		return 0, err
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO regras_categorizacao (padrao, categoria_id, origem, criado_em, atualizado_em)
			VALUES (?,?, 'usuario', ?,?) ON CONFLICT(padrao) DO UPDATE SET categoria_id=excluded.categoria_id, origem='usuario',
			atualizado_em=excluded.atualizado_em`, p, e.CategoriaID, s.agora(), s.agora()); err != nil {
			return err
		}
		tx.QueryRowContext(ctx, `SELECT id FROM regras_categorizacao WHERE padrao=?`, p).Scan(&id)
		return s.auditar(ctx, tx, uid, "regras_categorizacao", id, "criar", nil, e)
	})
	return id, err
}

func (s *Servico) ExcluirRegra(ctx context.Context, uid, id int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `DELETE FROM regras_categorizacao WHERE id=?`, id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Regra")
		}
		return s.auditar(ctx, tx, uid, "regras_categorizacao", id, "excluir", nil, nil)
	})
}
