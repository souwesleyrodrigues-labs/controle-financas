package servico

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"financas/internal/datas"
	"financas/internal/dinheiro"
	"financas/internal/dominio/cartao"
	"financas/internal/dominio/metas"
	"financas/internal/relatorio"
)

type R = relatorio.Linha

// ---------- filtros ----------

type FiltrosRelatorio struct {
	De          string `json:"de"`
	Ate         string `json:"ate"`
	UsuarioID   int64  `json:"usuario_id"`
	Natureza    string `json:"natureza"`
	CategoriaID int64  `json:"categoria_id"` // categoria raiz
	CartaoID    int64  `json:"cartao_id"`
}

type filtros struct {
	de, ate   datas.Competencia
	meses     int
	usuario   int64
	natureza  string
	categoria int64
	cartao    int64
}

func (s *Servico) filtros(f FiltrosRelatorio) (filtros, error) {
	out := filtros{usuario: f.UsuarioID, natureza: f.Natureza, categoria: f.CategoriaID, cartao: f.CartaoID}
	out.ate = s.hoje().Competencia()
	if f.Ate != "" {
		c, err := datas.ParseCompetencia(f.Ate)
		if err != nil {
			return out, errValidacao(map[string]string{"ate": "Competência inválida."})
		}
		out.ate = c
	}
	out.de = out.ate.AddMeses(-5)
	if f.De != "" {
		c, err := datas.ParseCompetencia(f.De)
		if err != nil {
			return out, errValidacao(map[string]string{"de": "Competência inválida."})
		}
		out.de = c
	}
	if out.de.Comparar(out.ate) > 0 {
		out.de, out.ate = out.ate, out.de
	}
	out.meses = (out.ate.Ano-out.de.Ano)*12 + out.ate.Mes - out.de.Mes + 1
	if out.meses > 24 {
		return out, &Erro{http.StatusBadRequest, "PERIODO_LONGO", "Escolha um período de até 24 meses.", nil}
	}
	if out.natureza != "" && out.natureza != "individual" && out.natureza != "compartilhada" {
		return out, errValidacao(map[string]string{"natureza": "Natureza inválida."})
	}
	return out, nil
}

func (f filtros) periodo() string {
	if f.de == f.ate {
		return fmtComp(f.ate)
	}
	return fmtComp(f.de) + " a " + fmtComp(f.ate)
}

var mesesCurtos = []string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

func fmtComp(c datas.Competencia) string { return fmt.Sprintf("%s/%d", mesesCurtos[c.Mes-1], c.Ano) }

// filtroGastos monta o WHERE de v_gastos (alias g) com período e filtros.
// "Pessoa" nos gastos é quem pagou.
func (f filtros) filtroGastos(comPeriodo bool) (string, []any) {
	var cond []string
	var args []any
	if comPeriodo {
		cond = append(cond, "g.competencia BETWEEN ? AND ?")
		args = append(args, f.de.String(), f.ate.String())
	}
	if f.usuario != 0 {
		cond, args = append(cond, "g.pago_por_usuario_id = ?"), append(args, f.usuario)
	}
	if f.natureza != "" {
		cond, args = append(cond, "g.natureza = ?"), append(args, f.natureza)
	}
	if f.categoria != 0 {
		cond, args = append(cond, "g.categoria_raiz_id = ?"), append(args, f.categoria)
	}
	if f.cartao != 0 {
		cond, args = append(cond, "g.cartao_id = ?"), append(args, f.cartao)
	}
	if len(cond) == 0 {
		return "1=1", nil
	}
	return strings.Join(cond, " AND "), args
}

func (f filtros) competencias() []datas.Competencia {
	var out []datas.Competencia
	for c := f.de; c.Comparar(f.ate) <= 0; c = c.AddMeses(1) {
		out = append(out, c)
	}
	return out
}

func bpDe(parte, total int64) *int64 {
	if total == 0 {
		return nil
	}
	v := dinheiro.MulRatio(parte, 10000, total)
	return &v
}

func (s *Servico) nomesUsuarios(ctx context.Context) map[int64]string {
	out := map[int64]string{}
	us, _ := s.Usuarios(ctx)
	for _, u := range us {
		out[u.ID] = u.Nome
	}
	return out
}

func col(chave, titulo, tipo string) relatorio.Coluna {
	return relatorio.Coluna{Chave: chave, Titulo: titulo, Tipo: tipo}
}

// ---------- catálogo ----------

type DefRelatorio struct {
	Tipo      string   `json:"tipo"`
	Titulo    string   `json:"titulo"`
	Descricao string   `json:"descricao"`
	Filtros   []string `json:"filtros"` // periodo | competencia | duas_competencias | usuario | natureza | categoria | cartao
	gerar     func(*Servico, context.Context, filtros) (relatorio.Relatorio, error)
}

var catalogo = []DefRelatorio{
	{"receitas-despesas", "Receitas × despesas", "Renda, gastos de consumo e resultado mês a mês.",
		[]string{"periodo", "usuario", "natureza", "categoria", "cartao"}, (*Servico).relReceitasDespesas},
	{"por-categoria", "Gastos por categoria", "Onde o dinheiro foi, por categoria e subcategoria.",
		[]string{"periodo", "usuario", "natureza", "categoria", "cartao"}, (*Servico).relPorCategoria},
	{"individual-compartilhado", "Individual × compartilhado", "Quem pagou o quê, e para quem.",
		[]string{"periodo", "usuario", "categoria", "cartao"}, (*Servico).relIndividual},
	{"por-cartao", "Gastos por cartão", "Total das faturas de cada cartão por mês.",
		[]string{"periodo", "usuario", "natureza", "categoria", "cartao"}, (*Servico).relPorCartao},
	{"parcelamentos", "Parcelamentos ativos", "Compras parceladas com parcelas ainda por vir.",
		[]string{"usuario", "natureza", "categoria", "cartao"}, (*Servico).relParcelamentos},
	{"evolucao-patrimonial", "Evolução patrimonial", "Saldo de todas as contas menos o que falta pagar nos cartões, no fim de cada mês.",
		[]string{"periodo"}, (*Servico).relPatrimonio},
	{"recorrentes", "Despesas recorrentes", "Tudo que se repete, com o custo mensal e anual.",
		[]string{"usuario"}, (*Servico).relRecorrentes},
	{"atrasadas", "Contas atrasadas", "Despesas, receitas e faturas vencidas e não resolvidas.",
		[]string{"usuario"}, (*Servico).relAtrasadas},
	{"planejado-realizado", "Planejado × realizado", "Orçamento e projeção do mês comparados com o que aconteceu.",
		[]string{"competencia"}, (*Servico).relPlanejado},
	{"comparacao", "Comparação mensal", "Dois meses lado a lado por categoria.",
		[]string{"duas_competencias", "usuario", "natureza", "cartao"}, (*Servico).relComparacao},
	{"analise-extratos", "Análise de extratos", "Cartões: estabelecimentos, assinaturas e oportunidades de economia.",
		[]string{"periodo", "usuario", "categoria", "cartao"}, (*Servico).relAnaliseExtratos},
}

func CatalogoRelatorios() []DefRelatorio { return catalogo }

func (s *Servico) Relatorio(ctx context.Context, tipo string, fr FiltrosRelatorio) (relatorio.Relatorio, error) {
	for _, d := range catalogo {
		if d.Tipo == tipo {
			f, err := s.filtros(fr)
			if err != nil {
				return relatorio.Relatorio{}, err
			}
			r, err := d.gerar(s, ctx, f)
			r.Tipo, r.Titulo, r.Descricao = d.Tipo, d.Titulo, d.Descricao
			if r.Secoes == nil {
				r.Secoes = []relatorio.Secao{}
			}
			for i := range r.Secoes {
				if r.Secoes[i].Linhas == nil {
					r.Secoes[i].Linhas = []relatorio.Linha{}
				}
			}
			return r, err
		}
	}
	return relatorio.Relatorio{}, errNaoEncontrado("Relatório")
}

// ---------- 1. receitas × despesas ----------

func (s *Servico) relReceitasDespesas(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	r := relatorio.Relatorio{Periodo: f.periodo()}
	renda, gastos := map[string]int64{}, map[string]int64{}
	q := `SELECT competencia, SUM(valor_liquido_centavos) FROM receitas WHERE excluido_em IS NULL AND status<>'cancelada'
		AND competencia BETWEEN ? AND ? AND (?=0 OR usuario_id=?) GROUP BY 1`
	if err := somarPor(ctx, s.DB, renda, q, f.de.String(), f.ate.String(), f.usuario, f.usuario); err != nil {
		return r, err
	}
	w, args := f.filtroGastos(true)
	if err := somarPor(ctx, s.DB, gastos, `SELECT g.competencia, SUM(g.valor_centavos) FROM v_gastos g WHERE g.conta_como_consumo=1 AND `+w+` GROUP BY 1`, args...); err != nil {
		return r, err
	}
	sec := relatorio.Secao{Titulo: "Mês a mês", Colunas: []relatorio.Coluna{col("competencia", "Mês", relatorio.Competencia),
		col("receitas", "Receitas", relatorio.Dinheiro), col("despesas", "Despesas", relatorio.Dinheiro),
		col("resultado", "Resultado", relatorio.Dinheiro), col("comprometido", "Renda comprometida", relatorio.BP)},
		Nota: "Receitas pelo valor líquido (recebidas e previstas). Despesas de consumo: pagas ou lançadas, incluindo faturas."}
	var tr, td int64
	for _, c := range f.competencias() {
		k := c.String()
		sec.Linhas = append(sec.Linhas, R{"competencia": k, "receitas": renda[k], "despesas": gastos[k], "resultado": renda[k] - gastos[k],
			"comprometido": bpDe(gastos[k], renda[k])})
		tr, td = tr+renda[k], td+gastos[k]
	}
	sec.Totais = R{"competencia": "Total", "receitas": tr, "despesas": td, "resultado": tr - td, "comprometido": bpDe(td, tr)}
	r.Secoes = []relatorio.Secao{sec}
	r.Grafico = &relatorio.Grafico{Tipo: "barras", X: "competencia", Series: []relatorio.Serie{
		{Chave: "receitas", Titulo: "Receitas", Cor: "#059669"}, {Chave: "despesas", Titulo: "Despesas", Cor: "#e11d48"}}}
	return r, nil
}

func somarPor(ctx context.Context, q querier, m map[string]int64, sqlq string, args ...any) error {
	rows, err := q.QueryContext(ctx, sqlq, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		m[k] += v
	}
	return rows.Err()
}

// ---------- 2. por categoria ----------

func (s *Servico) relPorCategoria(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	r := relatorio.Relatorio{Periodo: f.periodo()}
	w, args := f.filtroGastos(true)
	rows, err := s.DB.QueryContext(ctx, `SELECT raiz.id, raiz.nome, CASE WHEN g.categoria_id<>g.categoria_raiz_id THEN cat.nome END, SUM(g.valor_centavos)
		FROM v_gastos g JOIN categorias raiz ON raiz.id=g.categoria_raiz_id JOIN categorias cat ON cat.id=g.categoria_id
		WHERE `+w+` GROUP BY g.categoria_raiz_id, g.categoria_id`, args...)
	if err != nil {
		return r, err
	}
	type sub struct {
		nome string
		v    int64
	}
	type raiz struct {
		nome  string
		total int64
		subs  []sub
	}
	raizes := map[int64]*raiz{}
	var total int64
	for rows.Next() {
		var id, v int64
		var nome string
		var sn *string
		if err := rows.Scan(&id, &nome, &sn, &v); err != nil {
			rows.Close()
			return r, err
		}
		if raizes[id] == nil {
			raizes[id] = &raiz{nome: nome}
		}
		rz := raizes[id]
		rz.total += v
		total += v
		n := "(geral)"
		if sn != nil {
			n = *sn
		}
		rz.subs = append(rz.subs, sub{n, v})
	}
	rows.Close()
	lista := make([]*raiz, 0, len(raizes))
	for _, rz := range raizes {
		lista = append(lista, rz)
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].total > lista[j].total })
	principal := relatorio.Secao{Titulo: "Por categoria", Colunas: []relatorio.Coluna{col("categoria", "Categoria", relatorio.Texto),
		col("valor", "Total", relatorio.Dinheiro), col("pct", "Do total", relatorio.BP), col("media", "Média mensal", relatorio.Dinheiro)},
		Vazio: "Nenhum gasto no período."}
	detalhe := relatorio.Secao{Titulo: "Detalhe por subcategoria", Colunas: []relatorio.Coluna{col("categoria", "Categoria", relatorio.Texto),
		col("subcategoria", "Subcategoria", relatorio.Texto), col("valor", "Total", relatorio.Dinheiro), col("pct", "Do total", relatorio.BP)}}
	for _, rz := range lista {
		principal.Linhas = append(principal.Linhas, R{"categoria": rz.nome, "valor": rz.total, "pct": bpDe(rz.total, total),
			"media": dinheiro.MediaInteira(rz.total, int64(f.meses))})
		sort.Slice(rz.subs, func(i, j int) bool { return rz.subs[i].v > rz.subs[j].v })
		for _, sb := range rz.subs {
			detalhe.Linhas = append(detalhe.Linhas, R{"categoria": rz.nome, "subcategoria": sb.nome, "valor": sb.v, "pct": bpDe(sb.v, total)})
		}
	}
	principal.Totais = R{"categoria": "Total", "valor": total, "media": dinheiro.MediaInteira(total, int64(f.meses))}
	r.Secoes = []relatorio.Secao{principal, detalhe}
	r.Grafico = &relatorio.Grafico{Tipo: "barras", X: "categoria", Series: []relatorio.Serie{{Chave: "valor", Titulo: "Total", Cor: "#e11d48"}}}
	return r, nil
}

// ---------- 3. individual × compartilhado ----------

func (s *Servico) relIndividual(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	r := relatorio.Relatorio{Periodo: f.periodo()}
	nomes := s.nomesUsuarios(ctx)
	w, args := f.filtroGastos(true)
	rows, err := s.DB.QueryContext(ctx, `SELECT g.natureza, g.pago_por_usuario_id, g.beneficiario_usuario_id, SUM(g.valor_centavos),
		SUM(CASE WHEN g.realizado=1 THEN g.valor_centavos ELSE 0 END)
		FROM v_gastos g WHERE `+w+` GROUP BY 1, 2, 3 ORDER BY 1, 4 DESC`, args...)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	sec := relatorio.Secao{Titulo: "Por natureza, pagador e beneficiário", Colunas: []relatorio.Coluna{col("natureza", "Natureza", relatorio.Texto),
		col("pagador", "Quem pagou", relatorio.Texto), col("beneficiario", "Para quem", relatorio.Texto), col("valor", "Total", relatorio.Dinheiro),
		col("pago", "Já pago", relatorio.Dinheiro), col("pct", "Do total", relatorio.BP)}, Vazio: "Nenhum gasto no período."}
	var linhas []R
	var total, pago int64
	for rows.Next() {
		var nat string
		var pag int64
		var ben *int64
		var v, vp int64
		if err := rows.Scan(&nat, &pag, &ben, &v, &vp); err != nil {
			return r, err
		}
		para := "Família"
		natureza := "Compartilhada"
		if nat == "individual" {
			natureza, para = "Individual", nomes[deref(ben)]
		}
		linhas = append(linhas, R{"natureza": natureza, "pagador": nomes[pag], "beneficiario": para, "valor": v, "pago": vp})
		total, pago = total+v, pago+vp
	}
	for _, l := range linhas {
		l["pct"] = bpDe(l["valor"].(int64), total)
		sec.Linhas = append(sec.Linhas, l)
	}
	sec.Totais = R{"natureza": "Total", "valor": total, "pago": pago}
	r.Secoes = []relatorio.Secao{sec}
	return r, nil
}

// ---------- 4. por cartão ----------

func (s *Servico) relPorCartao(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	r := relatorio.Relatorio{Periodo: f.periodo()}
	type ct struct {
		id        int64
		nome, cor string
	}
	var cartoes []ct
	rows, err := s.DB.QueryContext(ctx, `SELECT id, nome, cor FROM cartoes WHERE excluido_em IS NULL AND (?=0 OR id=?) ORDER BY id`, f.cartao, f.cartao)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var c ct
		rows.Scan(&c.id, &c.nome, &c.cor)
		cartoes = append(cartoes, c)
	}
	rows.Close()
	w, args := f.filtroGastos(true)
	rows, err = s.DB.QueryContext(ctx, `SELECT g.competencia, g.cartao_id, SUM(g.valor_centavos) FROM v_gastos g
		WHERE g.cartao_id IS NOT NULL AND `+w+` GROUP BY 1, 2`, args...)
	if err != nil {
		return r, err
	}
	val := map[string]int64{}
	for rows.Next() {
		var c string
		var id, v int64
		rows.Scan(&c, &id, &v)
		val[fmt.Sprint(c, "|", id)] = v
	}
	rows.Close()
	sec := relatorio.Secao{Titulo: "Por mês", Colunas: []relatorio.Coluna{col("competencia", "Fatura", relatorio.Competencia)}}
	g := &relatorio.Grafico{Tipo: "barras_empilhadas", X: "competencia"}
	for _, c := range cartoes {
		k := fmt.Sprint("c", c.id)
		sec.Colunas = append(sec.Colunas, col(k, c.nome, relatorio.Dinheiro))
		g.Series = append(g.Series, relatorio.Serie{Chave: k, Titulo: c.nome, Cor: c.cor})
	}
	sec.Colunas = append(sec.Colunas, col("total", "Total", relatorio.Dinheiro))
	tot := R{"competencia": "Total"}
	var geral int64
	for _, comp := range f.competencias() {
		l := R{"competencia": comp.String()}
		var t int64
		for _, c := range cartoes {
			k := fmt.Sprint("c", c.id)
			v := val[fmt.Sprint(comp.String(), "|", c.id)]
			l[k] = v
			t += v
			tv, _ := tot[k].(int64)
			tot[k] = tv + v
		}
		l["total"] = t
		geral += t
		sec.Linhas = append(sec.Linhas, l)
	}
	tot["total"] = geral
	sec.Totais = tot
	sec.Nota = "Cada mês é a fatura que vence nele (competência), já com estornos e encargos."
	r.Secoes, r.Grafico = []relatorio.Secao{sec}, g
	return r, nil
}

// ---------- 5. parcelamentos ativos ----------

func (s *Servico) relParcelamentos(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	mes := s.hoje().Competencia()
	r := relatorio.Relatorio{Periodo: "a partir de " + fmtComp(mes)}
	w, args := f.filtroGastos(false)
	w = strings.NewReplacer("g.pago_por_usuario_id", "c.pago_por_usuario_id", "g.natureza", "c.natureza",
		"g.categoria_raiz_id", "COALESCE(cat.categoria_pai_id, cat.id)", "g.cartao_id", "c.cartao_id").Replace(w)
	rows, err := s.DB.QueryContext(ctx, `SELECT ct.nome, c.descricao, c.data_compra, c.num_parcelas, COUNT(p.id), SUM(p.valor_centavos),
		MAX(p.competencia), MIN(p.valor_centavos), c.valor_total_centavos
		FROM compras_cartao c JOIN cartoes ct ON ct.id=c.cartao_id JOIN categorias cat ON cat.id=c.categoria_id
		JOIN parcelas_cartao p ON p.compra_id=c.id AND p.status='ativa' AND p.competencia >= ?
		WHERE c.excluido_em IS NULL AND c.num_parcelas > 1 AND `+w+`
		GROUP BY c.id ORDER BY MAX(p.competencia), c.data_compra`, append([]any{mes.String()}, args...)...)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	sec := relatorio.Secao{Titulo: "Parcelamentos", Colunas: []relatorio.Coluna{col("cartao", "Cartão", relatorio.Texto),
		col("descricao", "Compra", relatorio.Texto), col("data", "Data da compra", relatorio.Data), col("total", "Valor da compra", relatorio.Dinheiro),
		col("parcelas", "Parcelas", relatorio.Inteiro), col("restantes", "Restantes", relatorio.Inteiro), col("parcela", "Valor da parcela", relatorio.Dinheiro),
		col("restante", "Falta pagar", relatorio.Dinheiro), col("fim", "Última fatura", relatorio.Competencia)}, Vazio: "Nenhum parcelamento em andamento."}
	var soma int64
	for rows.Next() {
		var cart, desc, data, fim string
		var n, rest int
		var restante, parcela, total int64
		if err := rows.Scan(&cart, &desc, &data, &n, &rest, &restante, &fim, &parcela, &total); err != nil {
			return r, err
		}
		sec.Linhas = append(sec.Linhas, R{"cartao": cart, "descricao": desc, "data": data, "total": total, "parcelas": n, "restantes": rest,
			"parcela": parcela, "restante": restante, "fim": fim})
		soma += restante
	}
	sec.Totais = R{"cartao": "Total", "restante": soma}
	r.Secoes = []relatorio.Secao{sec}
	return r, nil
}

// ---------- 6. evolução patrimonial ----------

func (s *Servico) relPatrimonio(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	hoje := s.hoje()
	if f.ate.Comparar(hoje.Competencia()) > 0 {
		f.ate = hoje.Competencia()
		if f.de.Comparar(f.ate) > 0 {
			f.de = f.ate
		}
	}
	r := relatorio.Relatorio{Periodo: f.periodo()}
	sec := relatorio.Secao{Titulo: "Fim de cada mês", Colunas: []relatorio.Coluna{col("competencia", "Mês", relatorio.Competencia),
		col("data", "Posição em", relatorio.Data), col("contas", "Saldo das contas", relatorio.Dinheiro),
		col("cartoes", "A pagar nos cartões", relatorio.Dinheiro), col("patrimonio", "Patrimônio", relatorio.Dinheiro),
		col("variacao", "Variação no mês", relatorio.Dinheiro)},
		Nota: "Todas as contas ativas (inclusive reserva e investimentos) menos o que falta pagar nos cartões naquela data. Meses futuros não entram."}
	var anterior *int64
	for _, c := range f.competencias() {
		d := c.UltimoDia()
		if hoje.Antes(d) {
			d = hoje
		}
		ds := d.String()
		var contas, parcelas, pagos int64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(`+sqlSaldoConta+`),0) FROM contas c
			WHERE c.excluido_em IS NULL AND c.ativa=1 AND c.data_saldo_inicial <= ?`, ds, ds, ds, ds, ds, ds).Scan(&contas); err != nil {
			return r, err
		}
		// RN-CAR-09 recalculado na data: compras feitas até d menos pagamentos feitos até d
		s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(p.valor_centavos),0) FROM parcelas_cartao p
			JOIN compras_cartao c ON c.id=p.compra_id JOIN cartoes ct ON ct.id=c.cartao_id
			WHERE p.status='ativa' AND c.excluido_em IS NULL AND ct.excluido_em IS NULL AND c.data_compra <= ?
			  AND p.competencia >= ct.competencia_inicio_controle`, ds).Scan(&parcelas)
		s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(pg.valor_centavos),0) FROM pagamentos_fatura pg
			JOIN faturas f ON f.id=pg.fatura_id JOIN cartoes ct ON ct.id=f.cartao_id
			WHERE pg.excluido_em IS NULL AND ct.excluido_em IS NULL AND pg.data_pagamento <= ? AND f.competencia >= ct.competencia_inicio_controle`, ds).Scan(&pagos)
		cartoes := parcelas - pagos
		pat := contas - cartoes
		l := R{"competencia": c.String(), "data": ds, "contas": contas, "cartoes": cartoes, "patrimonio": pat}
		if anterior != nil {
			l["variacao"] = pat - *anterior
		}
		p := pat
		anterior = &p
		sec.Linhas = append(sec.Linhas, l)
	}
	r.Secoes = []relatorio.Secao{sec}
	r.Grafico = &relatorio.Grafico{Tipo: "linha", X: "competencia", Series: []relatorio.Serie{{Chave: "patrimonio", Titulo: "Patrimônio", Cor: "#0D9488"}}}
	return r, nil
}

// ---------- 7. recorrentes ----------

func (s *Servico) relRecorrentes(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	r := relatorio.Relatorio{Periodo: "situação atual"}
	l, err := s.Recorrencias(ctx)
	if err != nil {
		return r, err
	}
	nomes := s.nomesUsuarios(ctx)
	cols := []relatorio.Coluna{col("descricao", "Descrição", relatorio.Texto), col("tipo", "Tipo", relatorio.Texto),
		col("frequencia", "Frequência", relatorio.Texto), col("categoria", "Categoria", relatorio.Texto), col("pessoa", "Pessoa", relatorio.Texto),
		col("valor", "Valor", relatorio.Dinheiro), col("mensal", "Custo mensal", relatorio.Dinheiro), col("anual", "Custo anual", relatorio.Dinheiro),
		col("proxima", "Próxima", relatorio.Data)}
	gastos := relatorio.Secao{Titulo: "Gastos recorrentes", Colunas: cols, Vazio: "Nenhuma recorrência de gasto ativa."}
	receitas := relatorio.Secao{Titulo: "Receitas recorrentes", Colunas: cols, Vazio: "Nenhuma receita recorrente ativa."}
	var gm, ga, rm, ra int64
	for _, x := range l.Itens {
		if !x.Ativa || x.Encerrada || (f.usuario != 0 && x.UsuarioID != f.usuario) {
			continue
		}
		freq := fmt.Sprintf("Mensal, dia %d", x.Dia)
		anual := x.ValorCentavos * 12
		if x.Frequencia == "anual" {
			freq, anual = fmt.Sprintf("Anual, %02d/%02d", x.Dia, deref(x.Mes)), x.ValorCentavos
		}
		tipo := map[string]string{"receita": "Receita", "despesa": "Despesa", "compra_cartao": "Cartão"}[x.Alvo]
		if x.CartaoNome != nil {
			tipo += " · " + *x.CartaoNome
		}
		linha := R{"descricao": x.Descricao, "tipo": tipo, "frequencia": freq, "categoria": x.CategoriaNome, "pessoa": nomes[x.UsuarioID],
			"valor": x.ValorCentavos, "mensal": x.CustoMensalCentavos, "anual": anual, "proxima": x.ProximaOcorrencia}
		if x.Alvo == "receita" {
			receitas.Linhas, rm, ra = append(receitas.Linhas, linha), rm+x.CustoMensalCentavos, ra+anual
		} else {
			gastos.Linhas, gm, ga = append(gastos.Linhas, linha), gm+x.CustoMensalCentavos, ga+anual
		}
	}
	gastos.Totais = R{"descricao": "Total", "mensal": gm, "anual": ga}
	receitas.Totais = R{"descricao": "Total", "mensal": rm, "anual": ra}
	r.Secoes = []relatorio.Secao{gastos, receitas}
	return r, nil
}

// ---------- 8. atrasadas ----------

func (s *Servico) relAtrasadas(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	hoje := s.hoje()
	r := relatorio.Relatorio{Periodo: "em " + formatarDataBR(hoje.String())}
	nomes := s.nomesUsuarios(ctx)
	type it struct {
		tipo, desc, venc string
		valor, pessoa    int64
		receber          bool
	}
	var itens []it
	rows, err := s.DB.QueryContext(ctx, `SELECT descricao, data_vencimento, valor_centavos, pago_por_usuario_id FROM despesas
		WHERE status='pendente' AND excluido_em IS NULL AND data_vencimento < ? AND (?=0 OR pago_por_usuario_id=?)`, hoje.String(), f.usuario, f.usuario)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var x it
		rows.Scan(&x.desc, &x.venc, &x.valor, &x.pessoa)
		x.tipo = "Despesa"
		itens = append(itens, x)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT descricao, data_prevista, valor_liquido_centavos, usuario_id FROM receitas
		WHERE status='prevista' AND excluido_em IS NULL AND data_prevista < ? AND (?=0 OR usuario_id=?)`, hoje.String(), f.usuario, f.usuario)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var x it
		rows.Scan(&x.desc, &x.venc, &x.valor, &x.pessoa)
		x.tipo, x.receber = "Receita não recebida", true
		itens = append(itens, x)
	}
	rows.Close()
	fats, err := s.faturas(ctx, s.DB, 0, "")
	if err != nil {
		return r, err
	}
	cs, _ := s.Cartoes(ctx)
	info := map[int64]Cartao{}
	for _, c := range cs {
		info[c.ID] = c
	}
	for _, fa := range fats {
		c := info[fa.CartaoID]
		if fa.Status != cartao.Vencida || (f.usuario != 0 && c.TitularUsuarioID != f.usuario) {
			continue
		}
		itens = append(itens, it{tipo: "Fatura vencida", desc: c.Nome + " · " + fa.Competencia, venc: fa.DataVencimento,
			valor: fa.SaldoDevedorCentavos, pessoa: c.TitularUsuarioID})
	}
	sort.Slice(itens, func(i, j int) bool { return itens[i].venc < itens[j].venc })
	sec := relatorio.Secao{Titulo: "Atrasadas", Colunas: []relatorio.Coluna{col("tipo", "Tipo", relatorio.Texto),
		col("descricao", "Descrição", relatorio.Texto), col("vencimento", "Venceu em", relatorio.Data), col("dias", "Dias de atraso", relatorio.Inteiro),
		col("pessoa", "Pessoa", relatorio.Texto), col("valor", "Valor", relatorio.Dinheiro)}, Vazio: "Nada atrasado. 🎉"}
	var pagar, receber int64
	for _, x := range itens {
		d, _ := datas.ParseData(x.venc)
		sec.Linhas = append(sec.Linhas, R{"tipo": x.tipo, "descricao": x.desc, "vencimento": x.venc, "dias": d.DiasAte(hoje),
			"pessoa": nomes[x.pessoa], "valor": x.valor})
		if x.receber {
			receber += x.valor
		} else {
			pagar += x.valor
		}
	}
	sec.Totais = R{"tipo": "A pagar", "valor": pagar}
	r.Secoes = []relatorio.Secao{sec}
	if receber > 0 {
		r.Secoes[0].Nota = "A receber em atraso: " + dinheiro.FormatBRL(receber) + "."
	}
	return r, nil
}

func formatarDataBR(s string) string { return s[8:10] + "/" + s[5:7] + "/" + s[0:4] }

// ---------- 9. planejado × realizado ----------

func (s *Servico) relPlanejado(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	M := f.ate
	r := relatorio.Relatorio{Periodo: fmtComp(M)}
	o, err := s.Orcamento(ctx, M.String())
	if err != nil {
		return r, err
	}
	orc := relatorio.Secao{Titulo: "Orçamento", Colunas: []relatorio.Coluna{col("categoria", "Categoria", relatorio.Texto),
		col("planejado", "Planejado", relatorio.Dinheiro), col("executado", "Executado", relatorio.Dinheiro),
		col("diferenca", "Sobra (falta)", relatorio.Dinheiro), col("uso", "Uso", relatorio.BP), col("situacao", "Situação", relatorio.Texto)},
		Vazio: "Sem orçamento definido para " + fmtComp(M) + "."}
	sit := map[string]string{metas.OrcamentoOK: "dentro", metas.OrcamentoAtencao: "atenção", metas.OrcamentoEstourado: "estourou"}
	for _, l := range o.Linhas {
		if l.PlanejadoCentavos == nil {
			continue
		}
		orc.Linhas = append(orc.Linhas, R{"categoria": l.Nome, "planejado": *l.PlanejadoCentavos, "executado": l.ExecutadoCentavos,
			"diferenca": *l.PlanejadoCentavos - l.ExecutadoCentavos, "uso": l.UsoBP, "situacao": sit[l.Alerta]})
	}
	if len(orc.Linhas) > 0 {
		orc.Totais = R{"categoria": "Total", "planejado": o.PlanejadoCentavos, "executado": o.ExecutadoOrcadoCentavos,
			"diferenca": o.DisponivelCentavos, "uso": o.UsoBP}
	}

	// Projeção feita no mês anterior (snapshot automático, cenário base) × realizado (RN-PRJ-06)
	prj := relatorio.Secao{Titulo: "Projeção × realizado", Colunas: []relatorio.Coluna{col("item", "Item", relatorio.Texto),
		col("projetado", "Projetado", relatorio.Dinheiro), col("realizado", "Realizado", relatorio.Dinheiro), col("diferenca", "Diferença", relatorio.Dinheiro)},
		Vazio: "Não há projeção gravada em " + fmtComp(M.AddMeses(-1)) + " para comparar (a cópia é gravada na primeira consulta de Projeções de cada mês)."}
	var dados string
	var geradoEm string
	err = s.DB.QueryRowContext(ctx, `SELECT dados_json, gerado_em FROM projecoes_snapshot WHERE competencia_base=? AND cenario='base' AND origem='automatica'`,
		M.AddMeses(-1).String()).Scan(&dados, &geradoEm)
	if err == nil {
		var c CenarioProj
		if json.Unmarshal([]byte(dados), &c) == nil {
			for _, m := range c.Meses {
				if m.Competencia != M.String() {
					continue
				}
				var rec, des int64
				s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_liquido_centavos),0) FROM receitas WHERE status='recebida'
					AND excluido_em IS NULL AND competencia=?`, M.String()).Scan(&rec)
				s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM v_gastos WHERE competencia=?`, M.String()).Scan(&des)
				pd := m.Despesas.TotalCentavos + m.AportesCentavos
				prj.Linhas = []R{
					{"item": "Receitas", "projetado": m.Receitas.TotalCentavos, "realizado": rec, "diferenca": rec - m.Receitas.TotalCentavos},
					{"item": "Despesas e aportes", "projetado": pd, "realizado": des, "diferenca": pd - des},
					{"item": "Resultado", "projetado": m.Receitas.TotalCentavos - pd, "realizado": rec - des, "diferenca": (rec - des) - (m.Receitas.TotalCentavos - pd)},
				}
				prj.Nota = "Projeção do cenário base gravada em " + formatarDataBR(geradoEm[:10]) + ". Realizado: receitas recebidas e gastos lançados no mês."
				if M.Comparar(s.hoje().Competencia()) >= 0 {
					prj.Nota += " O mês ainda não terminou."
				}
			}
		}
	} else if err != sql.ErrNoRows {
		return r, err
	}
	r.Secoes = []relatorio.Secao{orc, prj}
	return r, nil
}

// ---------- 10. comparação mensal ----------

func (s *Servico) relComparacao(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	A, B := f.de, f.ate
	r := relatorio.Relatorio{Periodo: fmtComp(A) + " × " + fmtComp(B)}
	w, args := f.filtroGastos(false)
	rows, err := s.DB.QueryContext(ctx, `SELECT raiz.nome, SUM(CASE WHEN g.competencia=? THEN g.valor_centavos ELSE 0 END),
		SUM(CASE WHEN g.competencia=? THEN g.valor_centavos ELSE 0 END)
		FROM v_gastos g JOIN categorias raiz ON raiz.id=g.categoria_raiz_id
		WHERE g.competencia IN (?, ?) AND `+w+` GROUP BY g.categoria_raiz_id`, append([]any{A.String(), B.String(), A.String(), B.String()}, args...)...)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	sec := relatorio.Secao{Titulo: "Por categoria", Colunas: []relatorio.Coluna{col("categoria", "Categoria", relatorio.Texto),
		col("a", fmtComp(A), relatorio.Dinheiro), col("b", fmtComp(B), relatorio.Dinheiro), col("variacao", "Variação", relatorio.Dinheiro),
		col("variacao_bp", "Variação %", relatorio.BP)}, Vazio: "Nenhum gasto nos dois meses."}
	var ta, tb int64
	for rows.Next() {
		var nome string
		var a, b int64
		if err := rows.Scan(&nome, &a, &b); err != nil {
			return r, err
		}
		sec.Linhas = append(sec.Linhas, R{"categoria": nome, "a": a, "b": b, "variacao": b - a, "variacao_bp": bpDe(b-a, a)})
		ta, tb = ta+a, tb+b
	}
	sort.Slice(sec.Linhas, func(i, j int) bool {
		vi, vj := sec.Linhas[i]["variacao"].(int64), sec.Linhas[j]["variacao"].(int64)
		return abs(vi) > abs(vj)
	})
	sec.Totais = R{"categoria": "Total", "a": ta, "b": tb, "variacao": tb - ta, "variacao_bp": bpDe(tb-ta, ta)}
	r.Secoes = []relatorio.Secao{sec}
	r.Grafico = &relatorio.Grafico{Tipo: "barras", X: "categoria", Series: []relatorio.Serie{
		{Chave: "a", Titulo: fmtComp(A), Cor: "#94a3b8"}, {Chave: "b", Titulo: fmtComp(B), Cor: "#e11d48"}}}
	return r, nil
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// ---------- 11. análise de extratos (RN-IMP-15) ----------

func (s *Servico) relAnaliseExtratos(ctx context.Context, f filtros) (relatorio.Relatorio, error) {
	r := relatorio.Relatorio{Periodo: f.periodo()}
	w, args := f.filtroGastos(true)
	base := ` FROM v_gastos g JOIN compras_cartao c ON c.id=g.compra_id WHERE g.cartao_id IS NOT NULL AND ` + w

	// total por mês
	porMes := relatorio.Secao{Titulo: "Total por mês", Colunas: []relatorio.Coluna{col("competencia", "Fatura", relatorio.Competencia),
		col("valor", "Total", relatorio.Dinheiro), col("transacoes", "Lançamentos", relatorio.Inteiro)}}
	valores, qtds := map[string]int64{}, map[string]int64{}
	rows, err := s.DB.QueryContext(ctx, `SELECT g.competencia, SUM(g.valor_centavos), COUNT(*)`+base+` GROUP BY 1`, args...)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var c string
		var v, n int64
		rows.Scan(&c, &v, &n)
		valores[c], qtds[c] = v, n
	}
	rows.Close()
	var total int64
	for _, c := range f.competencias() {
		porMes.Linhas = append(porMes.Linhas, R{"competencia": c.String(), "valor": valores[c.String()], "transacoes": qtds[c.String()]})
		total += valores[c.String()]
	}
	porMes.Totais = R{"competencia": "Total", "valor": total}

	// por categoria e variação mensal (últimos 3 meses do período)
	porCat := relatorio.Secao{Titulo: "Por categoria", Colunas: []relatorio.Coluna{col("categoria", "Categoria", relatorio.Texto),
		col("valor", "Total", relatorio.Dinheiro), col("pct", "Do total", relatorio.BP)}}
	L := f.ate
	ms := []datas.Competencia{L.AddMeses(-2), L.AddMeses(-1), L}
	variacao := relatorio.Secao{Titulo: "Variação mensal por categoria", Colunas: []relatorio.Coluna{col("categoria", "Categoria", relatorio.Texto),
		col("m2", fmtComp(ms[0]), relatorio.Dinheiro), col("m1", fmtComp(ms[1]), relatorio.Dinheiro), col("m0", fmtComp(ms[2]), relatorio.Dinheiro),
		col("var", "Variação no último mês", relatorio.BP)}}
	var oportunidades []R
	wSem, argsSem := f.filtroGastos(false)
	rows, err = s.DB.QueryContext(ctx, `SELECT raiz.nome,
		SUM(CASE WHEN g.competencia BETWEEN ? AND ? THEN g.valor_centavos ELSE 0 END),
		SUM(CASE WHEN g.competencia=? THEN g.valor_centavos ELSE 0 END), SUM(CASE WHEN g.competencia=? THEN g.valor_centavos ELSE 0 END),
		SUM(CASE WHEN g.competencia=? THEN g.valor_centavos ELSE 0 END)
		FROM v_gastos g JOIN categorias raiz ON raiz.id=g.categoria_raiz_id
		WHERE g.cartao_id IS NOT NULL AND g.competencia BETWEEN ? AND ? AND `+wSem+`
		GROUP BY g.categoria_raiz_id ORDER BY 2 DESC`,
		append([]any{f.de.String(), f.ate.String(), ms[0].String(), ms[1].String(), ms[2].String(), minComp(f.de, ms[0]).String(), f.ate.String()}, argsSem...)...)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var nome string
		var tot, m2, m1, m0 int64
		rows.Scan(&nome, &tot, &m2, &m1, &m0)
		if tot != 0 {
			porCat.Linhas = append(porCat.Linhas, R{"categoria": nome, "valor": tot, "pct": bpDe(tot, total)})
		}
		if m2 != 0 || m1 != 0 || m0 != 0 {
			variacao.Linhas = append(variacao.Linhas, R{"categoria": nome, "m2": m2, "m1": m1, "m0": m0, "var": bpDe(m0-m1, m1)})
		}
		// oportunidade 1: alta > 20% sobre a média das 2 competências anteriores
		media := dinheiro.MediaInteira(m1+m2, 2)
		if media > 0 && m0*10 > media*12 {
			oportunidades = append(oportunidades, R{"tipo": "Categoria em alta", "detalhe": fmt.Sprintf("%s em %s subiu %s%% sobre a média dos 2 meses anteriores",
				nome, fmtComp(L), strings.Replace(dinheiro.FormatBRL(dinheiro.MulRatio(m0-media, 10000, media)), "R$ ", "", 1)), "valor": m0 - media})
		}
	}
	rows.Close()

	// estabelecimentos mais frequentes
	estab := relatorio.Secao{Titulo: "Estabelecimentos mais frequentes", Colunas: []relatorio.Coluna{col("estabelecimento", "Estabelecimento", relatorio.Texto),
		col("transacoes", "Lançamentos", relatorio.Inteiro), col("valor", "Total", relatorio.Dinheiro)}}
	rows, err = s.DB.QueryContext(ctx, `SELECT COALESCE(c.estabelecimento, upper(c.descricao)), COUNT(*), SUM(g.valor_centavos)`+base+`
		AND g.valor_centavos > 0 GROUP BY 1 ORDER BY 2 DESC, 3 DESC LIMIT 10`, args...)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var e string
		var n, v int64
		rows.Scan(&e, &n, &v)
		estab.Linhas = append(estab.Linhas, R{"estabelecimento": e, "transacoes": n, "valor": v})
	}
	rows.Close()
	// oportunidade 2: ≥ 8 lançamentos no mesmo estabelecimento numa competência
	rows, err = s.DB.QueryContext(ctx, `SELECT g.competencia, COALESCE(c.estabelecimento, upper(c.descricao)), COUNT(*), SUM(g.valor_centavos)`+base+`
		AND g.valor_centavos > 0 GROUP BY 1, 2 HAVING COUNT(*) >= 8 ORDER BY 3 DESC`, args...)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var c, e string
		var n, v int64
		rows.Scan(&c, &e, &n, &v)
		comp, _ := datas.ParseCompetencia(c)
		oportunidades = append(oportunidades, R{"tipo": "Compras frequentes", "detalhe": fmt.Sprintf("%d compras em %s na fatura de %s", n, e, fmtComp(comp)), "valor": v})
	}
	rows.Close()
	// oportunidade 3: encargos e tarifas
	var encargos int64
	var nEnc int
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(g.valor_centavos),0), COUNT(*)`+base+` AND c.tipo IN ('encargo','tarifa')`, args...).Scan(&encargos, &nEnc)
	if encargos > 0 {
		oportunidades = append(oportunidades, R{"tipo": "Juros e tarifas", "detalhe": plural(nEnc, "cobrança", "cobranças") + " de juros, IOF, multa ou anuidade no período", "valor": encargos})
	}

	// assinaturas: recorrências no cartão + compras com recorrência sugerida na importação
	assin := relatorio.Secao{Titulo: "Assinaturas", Colunas: []relatorio.Coluna{col("nome", "Assinatura", relatorio.Texto),
		col("cartao", "Cartão", relatorio.Texto), col("origem", "Identificada por", relatorio.Texto), col("mensal", "Valor mensal", relatorio.Dinheiro),
		col("anual", "Custo anual", relatorio.Dinheiro)}, Vazio: "Nenhuma assinatura identificada.",
		Nota: "Recorrências no cartão e compras que se repetem com valor parecido nas importações. Custo anual = mensal × 12."}
	vistos := map[string]bool{}
	var anualTotal int64
	rows, err = s.DB.QueryContext(ctx, `SELECT r.descricao, ct.nome, r.valor_centavos, r.frequencia FROM recorrencias r JOIN cartoes ct ON ct.id=r.cartao_id
		WHERE r.alvo='compra_cartao' AND r.ativa=1 AND r.excluido_em IS NULL AND (r.data_fim IS NULL OR r.data_fim >= ?) AND (?=0 OR r.cartao_id=?)
		  AND (?=0 OR r.usuario_id=?)`, s.hoje().String(), f.cartao, f.cartao, f.usuario, f.usuario)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var d, cn, freq string
		var v int64
		rows.Scan(&d, &cn, &v, &freq)
		mensal, anual := v, v*12
		if freq == "anual" {
			mensal, anual = dinheiro.MulRatio(v, 1, 12), v
		}
		assin.Linhas = append(assin.Linhas, R{"nome": d, "cartao": cn, "origem": "recorrência cadastrada", "mensal": mensal, "anual": anual})
		vistos[estabelecimentoChave(d)] = true
		anualTotal += anual
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT t.estabelecimento, ct.nome, c.valor_total_centavos FROM transacoes_importadas t
		JOIN compras_cartao c ON c.id = COALESCE(t.compra_gerada_id, t.compra_conciliada_id) JOIN cartoes ct ON ct.id=c.cartao_id
		WHERE t.recorrente_sugerido=1 AND t.efetivada=1 AND c.excluido_em IS NULL AND c.recorrencia_id IS NULL AND (?=0 OR c.cartao_id=?)
		  AND (?=0 OR c.pago_por_usuario_id=?)
		ORDER BY c.data_compra DESC`, f.cartao, f.cartao, f.usuario, f.usuario)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var e, cn string
		var v int64
		rows.Scan(&e, &cn, &v)
		if vistos[estabelecimentoChave(e)] {
			continue // mais recente primeiro: fica o valor atual
		}
		vistos[estabelecimentoChave(e)] = true
		assin.Linhas = append(assin.Linhas, R{"nome": e, "cartao": cn, "origem": "repetição nas faturas", "mensal": v, "anual": v * 12})
		anualTotal += v * 12
	}
	rows.Close()
	if len(assin.Linhas) > 0 {
		assin.Totais = R{"nome": "Total", "anual": anualTotal}
		// oportunidade 4: lista de assinaturas com custo anual
		oportunidades = append(oportunidades, R{"tipo": "Assinaturas", "detalhe": plural(len(assin.Linhas), "assinatura ativa", "assinaturas ativas") + ": vale revisar quais ainda são usadas", "valor": anualTotal})
	}

	op := relatorio.Secao{Titulo: "Oportunidades de economia", Colunas: []relatorio.Coluna{col("tipo", "Tipo", relatorio.Texto),
		col("detalhe", "Detalhe", relatorio.Texto), col("valor", "Valor", relatorio.Dinheiro)}, Linhas: oportunidades,
		Vazio: "Nenhuma oportunidade óbvia encontrada no período.", Nota: "Regras fixas: categoria com alta acima de 20%, 8 ou mais compras no mesmo lugar no mês, juros e tarifas, e o custo anual das assinaturas."}
	r.Secoes = []relatorio.Secao{porMes, op, porCat, estab, assin, variacao}
	r.Grafico = &relatorio.Grafico{Tipo: "barras", X: "competencia", Series: []relatorio.Serie{{Chave: "valor", Titulo: "Total", Cor: "#e11d48"}}}
	return r, nil
}

func estabelecimentoChave(s string) string {
	e := estabelecimentoDe(s)
	if e == nil {
		return ""
	}
	return *e
}

func minComp(a, b datas.Competencia) datas.Competencia {
	if a.Comparar(b) < 0 {
		return a
	}
	return b
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return fmt.Sprintf("%d %s", n, varios)
}
