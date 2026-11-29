package servico

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"financas/internal/datas"
	"financas/internal/dinheiro"
	"financas/internal/dominio/cartao"
	"financas/internal/dominio/projecao"
)

const horizonteMeses = 12

// ---------- resposta ----------

type ReceitasProj struct {
	FixasCentavos              int64 `json:"fixas_centavos"`               // previsto
	VariaveisPrevistasCentavos int64 `json:"variaveis_previstas_centavos"` // previsto
	VariaveisEstimadasCentavos int64 `json:"variaveis_estimadas_centavos"` // estimado
	TotalCentavos              int64 `json:"total_centavos"`
}

type ReceitaUsuarioProj struct {
	UsuarioID int64 `json:"usuario_id"`
	ReceitasProj
}

type DespesasProj struct {
	RecorrentesCentavos  int64 `json:"recorrentes_centavos"`  // previsto
	ComprometidoCentavos int64 `json:"comprometido_centavos"` // previsto
	EstimadoCentavos     int64 `json:"estimado_centavos"`     // estimado
	TotalCentavos        int64 `json:"total_centavos"`
}

type MesProj struct {
	Competencia       string               `json:"competencia"`
	Receitas          ReceitasProj         `json:"receitas"`
	ReceitasUsuario   []ReceitaUsuarioProj `json:"receitas_por_usuario"`
	Despesas          DespesasProj         `json:"despesas"`
	AportesCentavos   int64                `json:"aportes_centavos"`
	ResultadoCentavos int64                `json:"resultado_centavos"`
	SaldoCentavos     int64                `json:"saldo_centavos"` // S(m)
}

type MesAtualProj struct {
	Competencia               string `json:"competencia"`
	ReceitasPrevistasCentavos int64  `json:"receitas_previstas_centavos"`
	DespesasPendentesCentavos int64  `json:"despesas_pendentes_centavos"`
	FaturasAPagarCentavos     int64  `json:"faturas_a_pagar_centavos"`
	EstimadoRestanteCentavos  int64  `json:"estimado_restante_centavos"`
	DiasRestantes             int    `json:"dias_restantes"`
	SaldoCentavos             int64  `json:"saldo_centavos"` // S(m0)
}

type ItemFluxo struct {
	Tipo          string `json:"tipo"` // receita | despesa | fatura
	Descricao     string `json:"descricao"`
	ValorCentavos int64  `json:"valor_centavos"` // + entra, − sai
	Virtual       bool   `json:"virtual"`        // recorrência ainda não lançada
	Atrasado      bool   `json:"atrasado"`
	CartaoID      int64  `json:"cartao_id,omitempty"`
	Competencia   string `json:"competencia,omitempty"`
}

type DiaFluxo struct {
	Data          string      `json:"data"`
	Itens         []ItemFluxo `json:"itens"`
	SaldoCentavos int64       `json:"saldo_centavos"`
}

type Ponto struct {
	Quando        string `json:"quando"`
	ValorCentavos int64  `json:"valor_centavos"`
}

type CenarioProj struct {
	Cenario         projecao.Cenario `json:"cenario"`
	MesAtual        MesAtualProj     `json:"mes_atual"`
	Meses           []MesProj        `json:"meses"`
	Fluxo30         []DiaFluxo       `json:"fluxo_30_dias"`
	MenorSaldo30    Ponto            `json:"menor_saldo_30_dias"`
	MenorSaldoMeses Ponto            `json:"menor_saldo_meses"`
}

type HistUsuario struct {
	UsuarioID int64 `json:"usuario_id"`
	projecao.Hist
}

type HistoricoProj struct {
	De                 *string       `json:"de"`
	Ate                *string       `json:"ate"`
	Meses              int           `json:"meses"`
	GastoMedioCentavos int64         `json:"gasto_medio_centavos"` // G
	VariavelUsuario    []HistUsuario `json:"renda_variavel_por_usuario"`
}

type Projecao struct {
	Hoje                 string        `json:"hoje"`
	CompetenciaAtual     string        `json:"competencia_atual"`
	VersaoAlgoritmo      int           `json:"versao_algoritmo"`
	Avisos               []string      `json:"avisos"`
	SaldoInicialCentavos int64         `json:"saldo_inicial_centavos"` // S0
	Historico            HistoricoProj `json:"historico"`
	Cenarios             []CenarioProj `json:"cenarios"`
}

// ---------- coleta ----------

// janelaHistorico: últimas familia.meses_media_historica competências fechadas,
// sem começar antes do primeiro lançamento (RN-PRJ-01). meses = 0 sem histórico.
func (s *Servico) janelaHistorico(ctx context.Context, m0 datas.Competencia) (ini, fim datas.Competencia, meses int) {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT meses_media_historica FROM familia WHERE id=1`).Scan(&n)
	if n == 0 {
		n = 6
	}
	ini, fim = m0.AddMeses(-n), m0.AddMeses(-1)
	var primeiro *string
	s.DB.QueryRowContext(ctx, `SELECT MIN(c) FROM (SELECT MIN(competencia) AS c FROM receitas WHERE excluido_em IS NULL AND status<>'cancelada'
		UNION ALL SELECT MIN(competencia) FROM v_gastos)`).Scan(&primeiro)
	if primeiro == nil {
		return ini, fim, 0
	}
	if p, err := datas.ParseCompetencia(*primeiro); err == nil && p.Comparar(ini) > 0 {
		ini = p
	}
	if ini.Comparar(fim) <= 0 {
		meses = (fim.Ano-ini.Ano)*12 + fim.Mes - ini.Mes + 1
	}
	return ini, fim, meses
}

type porUsuario map[int64]int64

type dadosProj struct {
	hoje         datas.Data
	m0           datas.Competencia
	usuarios     []int64
	s0, g        int64
	hist         map[int64]projecao.Hist
	fixas, vreg  map[string]porUsuario // m1..m12: registradas + virtuais
	recorrentes  map[string]int64      // m1..m12
	comprometido map[string]int64      // m0..m12 (m0: todos; demais: só não pagos)
	aportes      map[string]int64
	m0Receitas   int64
	m0Despesas   int64
	m0Faturas    int64
	fluxo        []itemDatado // 30 dias, sem cenário aplicado
}

type itemDatado struct {
	data     string
	item     ItemFluxo
	variavel bool // receita variável: o conservador aplica 8/10
}

func comp(c datas.Competencia) string { return c.String() }

func (s *Servico) coletarProjecao(ctx context.Context) (*dadosProj, []string, HistoricoProj, error) {
	d := &dadosProj{hoje: s.hoje(), fixas: map[string]porUsuario{}, vreg: map[string]porUsuario{},
		recorrentes: map[string]int64{}, comprometido: map[string]int64{}, aportes: map[string]int64{}, hist: map[int64]projecao.Hist{}}
	d.m0 = d.hoje.Competencia()
	m1, mN := d.m0.AddMeses(1), d.m0.AddMeses(horizonteMeses)
	avisos := []string{}
	var hp HistoricoProj
	var err error
	if d.usuarios, err = s.idsUsuarios(ctx); err != nil {
		return nil, nil, hp, err
	}
	if d.s0, err = s.saldoDisponivel(ctx, s.DB, d.hoje.String()); err != nil {
		return nil, nil, hp, err
	}
	for c := m1; c.Comparar(mN) <= 0; c = c.AddMeses(1) {
		d.fixas[comp(c)], d.vreg[comp(c)] = porUsuario{}, porUsuario{}
	}

	ini, fim, meses := s.janelaHistorico(ctx, d.m0)
	hp.Meses = meses
	if meses == 0 {
		avisos = append(avisos, projecao.AvisoHistoricoInsuficiente)
		for _, u := range d.usuarios {
			hp.VariavelUsuario = append(hp.VariavelUsuario, HistUsuario{UsuarioID: u})
		}
	} else {
		if meses < 3 {
			avisos = append(avisos, projecao.AvisoHistoricoCurto)
		}
		a, b := comp(ini), comp(fim)
		hp.De, hp.Ate = &a, &b
		var soma int64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM v_gastos
			WHERE recorrencia_id IS NULL AND conta_como_consumo=1 AND competencia BETWEEN ? AND ?`, a, b).Scan(&soma); err != nil {
			return nil, nil, hp, err
		}
		d.g = dinheiro.MediaInteira(soma, int64(meses))
		serie := map[int64]map[string]int64{}
		rows, err := s.DB.QueryContext(ctx, `SELECT usuario_id, competencia, SUM(valor_liquido_centavos) FROM receitas
			WHERE tipo_renda='variavel' AND status='recebida' AND excluido_em IS NULL AND competencia BETWEEN ? AND ? GROUP BY 1, 2`, a, b)
		if err != nil {
			return nil, nil, hp, err
		}
		for rows.Next() {
			var u, v int64
			var c string
			rows.Scan(&u, &c, &v)
			if serie[u] == nil {
				serie[u] = map[string]int64{}
			}
			serie[u][c] = v
		}
		rows.Close()
		for _, u := range d.usuarios {
			var xs []int64
			for c := ini; c.Comparar(fim) <= 0; c = c.AddMeses(1) {
				xs = append(xs, serie[u][comp(c)]) // meses sem lançamento contam como 0
			}
			d.hist[u] = projecao.Resumir(xs)
			hp.VariavelUsuario = append(hp.VariavelUsuario, HistUsuario{u, d.hist[u]})
		}
	}
	hp.GastoMedioCentavos = d.g

	hoje, lim := d.hoje.String(), d.hoje.AddDias(30).String()

	// Receitas registradas nos meses futuros (RN-PRJ-02); atrasadas não entram
	rows, err := s.DB.QueryContext(ctx, `SELECT competencia, usuario_id, tipo_renda, SUM(valor_liquido_centavos) FROM receitas
		WHERE excluido_em IS NULL AND status<>'cancelada' AND NOT (status='prevista' AND data_prevista < ?)
		  AND competencia BETWEEN ? AND ? GROUP BY 1, 2, 3`, hoje, comp(m1), comp(mN))
	if err != nil {
		return nil, nil, hp, err
	}
	for rows.Next() {
		var c, tipo string
		var u, v int64
		rows.Scan(&c, &u, &tipo, &v)
		if tipo == "fixa" {
			d.fixas[c][u] += v
		} else {
			d.vreg[c][u] += v
		}
	}
	rows.Close()

	// Gastos registrados (v_gastos é a fonte única). Meses futuros: só o que ainda não foi pago.
	rows, err = s.DB.QueryContext(ctx, `SELECT competencia, recorrencia_id IS NOT NULL, SUM(valor_centavos) FROM v_gastos
		WHERE competencia BETWEEN ? AND ? AND (competencia = ? OR realizado = 0) GROUP BY 1, 2`, comp(d.m0), comp(mN), comp(d.m0))
	if err != nil {
		return nil, nil, hp, err
	}
	for rows.Next() {
		var c string
		var rec bool
		var v int64
		rows.Scan(&c, &rec, &v)
		switch {
		case !rec:
			d.comprometido[c] += v
		case c != comp(d.m0):
			d.recorrentes[c] += v
		}
	}
	rows.Close()

	// Aportes planejados de metas ativas
	rows, err = s.DB.QueryContext(ctx, `SELECT contribuicao_mensal_planejada_centavos, prazo FROM metas
		WHERE status='ativa' AND excluido_em IS NULL AND contribuicao_mensal_planejada_centavos > 0`)
	if err != nil {
		return nil, nil, hp, err
	}
	for rows.Next() {
		var v int64
		var prazo *string
		rows.Scan(&v, &prazo)
		for c := m1; c.Comparar(mN) <= 0; c = c.AddMeses(1) {
			if prazo == nil || (*prazo)[:7] >= comp(c) {
				d.aportes[comp(c)] += v
			}
		}
	}
	rows.Close()

	// Mês atual (RN-PRJ-04)
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_liquido_centavos),0) FROM receitas WHERE status='prevista' AND excluido_em IS NULL
		AND data_prevista BETWEEN ? AND ?`, hoje, d.m0.UltimoDia().String()).Scan(&d.m0Receitas)
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM despesas WHERE status='pendente' AND excluido_em IS NULL
		AND competencia <= ?`, comp(d.m0)).Scan(&d.m0Despesas)
	fats, err := s.faturas(ctx, s.DB, 0, "")
	if err != nil {
		return nil, nil, hp, err
	}
	nomes := map[int64]string{}
	cs, err := s.Cartoes(ctx)
	if err != nil {
		return nil, nil, hp, err
	}
	for _, c := range cs {
		nomes[c.ID] = c.Nome
	}
	for _, f := range fats {
		if f.Status == cartao.AnteriorAoControle || f.SaldoDevedorCentavos <= 0 {
			continue
		}
		if f.Competencia <= comp(d.m0) {
			d.m0Faturas += f.SaldoDevedorCentavos
		}
		if f.DataVencimento <= lim {
			dia, atrasada := f.DataVencimento, f.DataVencimento < hoje
			if atrasada {
				dia = hoje
			}
			d.fluxo = append(d.fluxo, itemDatado{data: dia, item: ItemFluxo{Tipo: "fatura", Descricao: "Fatura " + nomes[f.CartaoID],
				ValorCentavos: -f.SaldoDevedorCentavos, Atrasado: atrasada, CartaoID: f.CartaoID, Competencia: f.Competencia}})
		}
	}

	// Itens datados registrados (fluxo de 30 dias)
	rows, err = s.DB.QueryContext(ctx, `SELECT data_prevista, descricao, valor_liquido_centavos, tipo_renda FROM receitas
		WHERE status='prevista' AND excluido_em IS NULL AND data_prevista BETWEEN ? AND ?`, hoje, lim)
	if err != nil {
		return nil, nil, hp, err
	}
	for rows.Next() {
		var dt, desc, tipo string
		var v int64
		rows.Scan(&dt, &desc, &v, &tipo)
		d.fluxo = append(d.fluxo, itemDatado{dt, ItemFluxo{Tipo: "receita", Descricao: desc, ValorCentavos: v}, tipo == "variavel"})
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT data_vencimento, descricao, valor_centavos FROM despesas
		WHERE status='pendente' AND excluido_em IS NULL AND data_vencimento IS NOT NULL AND data_vencimento <= ?`, lim)
	if err != nil {
		return nil, nil, hp, err
	}
	for rows.Next() {
		var dt, desc string
		var v int64
		rows.Scan(&dt, &desc, &v)
		atrasada := dt < hoje
		if atrasada {
			dt = hoje
		}
		d.fluxo = append(d.fluxo, itemDatado{dt, ItemFluxo{Tipo: "despesa", Descricao: desc, ValorCentavos: -v, Atrasado: atrasada}, false})
	}
	rows.Close()

	if err := s.recorrenciasVirtuais(ctx, d); err != nil {
		return nil, nil, hp, err
	}
	return d, avisos, hp, nil
}

// recorrenciasVirtuais soma as ocorrências ainda não materializadas (RN-PRJ-02/03).
// Uma vaga já usada (mesmo por registro excluído) nunca vira ocorrência virtual.
func (s *Servico) recorrenciasVirtuais(ctx context.Context, d *dadosProj) error {
	usadas := map[string]bool{}
	rows, err := s.DB.QueryContext(ctx, `SELECT recorrencia_id, recorrencia_competencia FROM receitas WHERE recorrencia_id IS NOT NULL
		UNION ALL SELECT recorrencia_id, recorrencia_competencia FROM despesas WHERE recorrencia_id IS NOT NULL
		UNION ALL SELECT recorrencia_id, recorrencia_competencia FROM compras_cartao WHERE recorrencia_id IS NOT NULL`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var v string
		rows.Scan(&id, &v)
		usadas[fmt.Sprint(id, "|", v)] = true
	}
	rows.Close()

	rows, err = s.DB.QueryContext(ctx, `SELECT `+colunasRec+` FROM recorrencias WHERE ativa=1 AND excluido_em IS NULL`)
	if err != nil {
		return err
	}
	var recs []rec
	for rows.Next() {
		r, err := scanRec(rows)
		if err != nil {
			rows.Close()
			return err
		}
		recs = append(recs, r)
	}
	rows.Close()

	hoje, lim := d.hoje.String(), d.hoje.AddDias(30).String()
	m1, mN := d.m0.AddMeses(1), d.m0.AddMeses(horizonteMeses)
	ciclos := map[int64]cartao.Ciclo{}
	for _, r := range recs {
		m := r.modelo()
		for _, o := range m.Ocorrencias(d.m0.AddMeses(-1), mN) {
			if usadas[fmt.Sprint(r.id, "|", o.Vaga.String())] {
				continue
			}
			data, vaga := o.Data.String(), o.Vaga.String()
			futuro := o.Vaga.Comparar(m1) >= 0
			no30 := data >= hoje && data <= lim
			switch r.alvo {
			case "receita":
				variavel := deref(r.tipoRenda) == "variavel"
				if futuro {
					if variavel {
						d.vreg[vaga][r.usuarioID] += r.valor
					} else {
						d.fixas[vaga][r.usuarioID] += r.valor
					}
				} else if vaga == comp(d.m0) && data >= hoje {
					d.m0Receitas += r.valor
				}
				if no30 {
					d.fluxo = append(d.fluxo, itemDatado{data, ItemFluxo{Tipo: "receita", Descricao: r.descricao, ValorCentavos: r.valor, Virtual: true}, variavel})
				}
			case "despesa":
				if futuro {
					d.recorrentes[vaga] += r.valor
				} else if vaga == comp(d.m0) {
					d.m0Despesas += r.valor
				}
				if no30 {
					d.fluxo = append(d.fluxo, itemDatado{data, ItemFluxo{Tipo: "despesa", Descricao: r.descricao, ValorCentavos: -r.valor, Virtual: true}, false})
				}
			case "compra_cartao":
				// pesa no caixa no mês da fatura (ADR-008)
				k, ok := ciclos[deref(r.cartaoID)]
				if !ok {
					info, err := carregarCartao(ctx, s.DB, deref(r.cartaoID))
					if err != nil {
						continue
					}
					k, ciclos[deref(r.cartaoID)] = info.ciclo, info.ciclo
				}
				if f := k.PrimeiraFatura(o.Data); f.Comparar(m1) >= 0 && f.Comparar(mN) <= 0 {
					d.recorrentes[f.String()] += r.valor
				}
			}
		}
	}
	return nil
}

// ---------- cálculo ----------

func (s *Servico) calcularCenario(d *dadosProj, c projecao.Cenario) CenarioProj {
	out := CenarioProj{Cenario: c, Meses: []MesProj{}, Fluxo30: []DiaFluxo{}}
	gs := projecao.GCenario(c, d.g)

	// mês atual (parcial)
	m0 := comp(d.m0)
	diasMes := datas.UltimoDia(d.m0.Ano, d.m0.Mes)
	restantes := diasMes - d.hoje.Dia + 1
	ma := MesAtualProj{Competencia: m0, ReceitasPrevistasCentavos: d.m0Receitas, DespesasPendentesCentavos: d.m0Despesas,
		FaturasAPagarCentavos: d.m0Faturas, DiasRestantes: restantes,
		EstimadoRestanteCentavos: projecao.EstimadoRestante(projecao.Estimado(gs, d.comprometido[m0]), restantes, diasMes)}
	ma.SaldoCentavos = d.s0 + ma.ReceitasPrevistasCentavos - ma.DespesasPendentesCentavos - ma.FaturasAPagarCentavos - ma.EstimadoRestanteCentavos
	out.MesAtual = ma

	saldo := ma.SaldoCentavos
	out.MenorSaldoMeses = Ponto{m0, saldo}
	for i := 1; i <= horizonteMeses; i++ {
		cm := d.m0.AddMeses(i)
		k := comp(cm)
		mp := MesProj{Competencia: k}
		for _, u := range d.usuarios {
			p, e := projecao.ReceitaVariavel(c, d.vreg[k][u], d.hist[u])
			ru := ReceitaUsuarioProj{UsuarioID: u, ReceitasProj: ReceitasProj{FixasCentavos: d.fixas[k][u],
				VariaveisPrevistasCentavos: p, VariaveisEstimadasCentavos: e}}
			ru.TotalCentavos = ru.FixasCentavos + p + e
			mp.ReceitasUsuario = append(mp.ReceitasUsuario, ru)
			mp.Receitas.FixasCentavos += ru.FixasCentavos
			mp.Receitas.VariaveisPrevistasCentavos += p
			mp.Receitas.VariaveisEstimadasCentavos += e
		}
		mp.Receitas.TotalCentavos = mp.Receitas.FixasCentavos + mp.Receitas.VariaveisPrevistasCentavos + mp.Receitas.VariaveisEstimadasCentavos
		mp.Despesas = DespesasProj{RecorrentesCentavos: d.recorrentes[k], ComprometidoCentavos: d.comprometido[k],
			EstimadoCentavos: projecao.Estimado(gs, d.comprometido[k])}
		mp.Despesas.TotalCentavos = mp.Despesas.RecorrentesCentavos + mp.Despesas.ComprometidoCentavos + mp.Despesas.EstimadoCentavos
		mp.AportesCentavos = d.aportes[k]
		mp.ResultadoCentavos = mp.Receitas.TotalCentavos - mp.Despesas.TotalCentavos - mp.AportesCentavos
		saldo += mp.ResultadoCentavos
		mp.SaldoCentavos = saldo
		if saldo < out.MenorSaldoMeses.ValorCentavos {
			out.MenorSaldoMeses = Ponto{k, saldo}
		}
		out.Meses = append(out.Meses, mp)
	}

	// fluxo de 30 dias: só itens datados, sem estimativas (RN-PRJ-05)
	itens := append([]itemDatado(nil), d.fluxo...)
	sort.SliceStable(itens, func(i, j int) bool { return itens[i].data < itens[j].data })
	saldo = d.s0
	out.MenorSaldo30 = Ponto{d.hoje.String(), saldo}
	for _, it := range itens {
		x := it.item
		if it.variavel {
			x.ValorCentavos = projecao.VariavelPrevista30d(c, x.ValorCentavos)
		}
		if n := len(out.Fluxo30); n == 0 || out.Fluxo30[n-1].Data != it.data {
			out.Fluxo30 = append(out.Fluxo30, DiaFluxo{Data: it.data})
		}
		dia := &out.Fluxo30[len(out.Fluxo30)-1]
		dia.Itens = append(dia.Itens, x)
		saldo += x.ValorCentavos
		dia.SaldoCentavos = saldo
	}
	for _, dia := range out.Fluxo30 {
		if dia.SaldoCentavos < out.MenorSaldo30.ValorCentavos {
			out.MenorSaldo30 = Ponto{dia.Data, dia.SaldoCentavos}
		}
	}
	return out
}

// Projecoes calcula os três cenários sob demanda (ADR-020) e grava o snapshot
// automático do mês na primeira consulta (RN-PRJ-06).
func (s *Servico) Projecoes(ctx context.Context, uid int64) (Projecao, error) {
	d, avisos, hp, err := s.coletarProjecao(ctx)
	if err != nil {
		return Projecao{}, err
	}
	out := Projecao{Hoje: d.hoje.String(), CompetenciaAtual: comp(d.m0), VersaoAlgoritmo: projecao.VersaoAlgoritmo,
		Avisos: avisos, SaldoInicialCentavos: d.s0, Historico: hp}
	for _, c := range projecao.Cenarios {
		out.Cenarios = append(out.Cenarios, s.calcularCenario(d, c))
	}
	base, _ := json.Marshal(out.Cenarios[1])
	var gerador any = uid
	if uid == 0 {
		gerador = nil
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO projecoes_snapshot (competencia_base, cenario, horizonte_meses, origem, versao_algoritmo,
		dados_json, gerado_em, gerado_por) VALUES (?, 'base', ?, 'automatica', ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		comp(d.m0), horizonteMeses, projecao.VersaoAlgoritmo, string(base), s.agora(), gerador); err != nil {
		return out, err
	}
	return out, nil
}
