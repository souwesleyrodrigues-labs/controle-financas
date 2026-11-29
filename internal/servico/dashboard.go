package servico

import (
	"context"
	"sort"

	"financas/internal/datas"
	"financas/internal/dinheiro"
	"financas/internal/dominio/cartao"
)

type RendaPessoa struct {
	UsuarioID        int64 `json:"usuario_id"`
	RecebidoCentavos int64 `json:"recebido_centavos"`
	PrevistoCentavos int64 `json:"previsto_centavos"`
}

type CategoriaGasto struct {
	CategoriaID   int64  `json:"categoria_id"`
	Nome          string `json:"nome"`
	ValorCentavos int64  `json:"valor_centavos"`
}

type MesResumo struct {
	Competencia      string `json:"competencia"`
	ReceitasCentavos int64  `json:"receitas_centavos"`
	DespesasCentavos int64  `json:"despesas_centavos"`
}

type Compromisso struct {
	Tipo          string `json:"tipo"` // despesa | fatura | receita
	ID            int64  `json:"id"`
	Descricao     string `json:"descricao"`
	Data          string `json:"data"`
	ValorCentavos int64  `json:"valor_centavos"`
	Atrasado      bool   `json:"atrasado"`
	CartaoID      int64  `json:"cartao_id,omitempty"`
	Competencia   string `json:"competencia,omitempty"`
}

type Dashboard struct {
	Competencia                string             `json:"competencia"`
	Hoje                       string             `json:"hoje"`
	RendaRecebidaCentavos      int64              `json:"renda_recebida_centavos"`
	RendaPrevistaCentavos      int64              `json:"renda_prevista_centavos"`
	RendaTotalCentavos         int64              `json:"renda_total_centavos"`
	RendaPorPessoa             []RendaPessoa      `json:"renda_por_pessoa"`
	DespesasRealizadasCentavos int64              `json:"despesas_realizadas_centavos"`
	DespesasPrevistasCentavos  int64              `json:"despesas_previstas_centavos"`
	DespesasTotaisCentavos     int64              `json:"despesas_totais_centavos"`
	SaldoMesCentavos           int64              `json:"saldo_mes_centavos"`
	SaldoMesRealizadoCentavos  int64              `json:"saldo_mes_realizado_centavos"`
	DespesasPendentesCentavos  int64              `json:"despesas_pendentes_centavos"`
	FaturasEmAbertoCentavos    int64              `json:"faturas_em_aberto_centavos"`
	ParcelasFuturasCentavos    int64              `json:"parcelas_futuras_centavos"`
	RendaComprometidaBP        *int64             `json:"renda_comprometida_bp"`
	DestinadoEconomiaCentavos  int64              `json:"destinado_economia_centavos"`
	SaldoDisponivelCentavos    int64              `json:"saldo_disponivel_centavos"`
	ReceitasAtrasadas          []Compromisso      `json:"receitas_atrasadas"`
	ProximosCompromissos       []Compromisso      `json:"proximos_compromissos"`
	Serie6m                    []MesResumo        `json:"serie_6m"`
	GastosPorCategoria         []CategoriaGasto   `json:"gastos_por_categoria"`
	CartaoPorCompetencia       []PontoCompetencia `json:"cartao_por_competencia"`
}

func (s *Servico) Dashboard(ctx context.Context, competencia string) (Dashboard, error) {
	hoje := s.hoje()
	m := hoje.Competencia()
	if competencia != "" {
		c, err := datas.ParseCompetencia(competencia)
		if err != nil {
			return Dashboard{}, errValidacao(map[string]string{"competencia": "Competência inválida."})
		}
		m = c
	}
	M := m.String()
	d := Dashboard{Competencia: M, Hoje: hoje.String()}
	q := s.DB

	// Renda (RN-DSH, RN-GER-09: sempre pelo líquido)
	rows, err := q.QueryContext(ctx, `SELECT u.id,
		COALESCE(SUM(CASE WHEN r.status='recebida' THEN r.valor_liquido_centavos END),0),
		COALESCE(SUM(CASE WHEN r.status='prevista' THEN r.valor_liquido_centavos END),0)
		FROM usuarios u LEFT JOIN receitas r ON r.usuario_id=u.id AND r.competencia=? AND r.excluido_em IS NULL AND r.status<>'cancelada'
		WHERE u.ativo=1 GROUP BY u.id ORDER BY u.id`, M)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var p RendaPessoa
		if err := rows.Scan(&p.UsuarioID, &p.RecebidoCentavos, &p.PrevistoCentavos); err != nil {
			rows.Close()
			return d, err
		}
		d.RendaPorPessoa = append(d.RendaPorPessoa, p)
		d.RendaRecebidaCentavos += p.RecebidoCentavos
		d.RendaPrevistaCentavos += p.PrevistoCentavos
	}
	rows.Close()
	d.RendaTotalCentavos = d.RendaRecebidaCentavos + d.RendaPrevistaCentavos

	// Despesas de consumo (v_gastos é a fonte única)
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN realizado=1 THEN valor_centavos END),0),
		COALESCE(SUM(CASE WHEN realizado=0 THEN valor_centavos END),0)
		FROM v_gastos WHERE competencia=? AND conta_como_consumo=1`, M).Scan(&d.DespesasRealizadasCentavos, &d.DespesasPrevistasCentavos); err != nil {
		return d, err
	}
	d.DespesasTotaisCentavos = d.DespesasRealizadasCentavos + d.DespesasPrevistasCentavos
	d.SaldoMesCentavos = d.RendaTotalCentavos - d.DespesasTotaisCentavos
	d.SaldoMesRealizadoCentavos = d.RendaRecebidaCentavos - d.DespesasRealizadasCentavos
	if d.RendaTotalCentavos > 0 {
		bp := dinheiro.MulRatio(d.DespesasTotaisCentavos, 10000, d.RendaTotalCentavos)
		d.RendaComprometidaBP = &bp
	}

	if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM despesas
		WHERE status='pendente' AND excluido_em IS NULL AND competencia<=?`, M).Scan(&d.DespesasPendentesCentavos); err != nil {
		return d, err
	}
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(p.valor_centavos),0) FROM parcelas_cartao p
		JOIN compras_cartao c ON c.id=p.compra_id JOIN cartoes ct ON ct.id=c.cartao_id
		WHERE p.status='ativa' AND c.excluido_em IS NULL AND c.num_parcelas>1 AND p.competencia>? AND p.competencia>=ct.competencia_inicio_controle`,
		M).Scan(&d.ParcelasFuturasCentavos); err != nil {
		return d, err
	}
	var contrib int64
	q.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM contribuicoes_meta WHERE valor_centavos>0 AND excluido_em IS NULL AND substr(data,1,7)=?`, M).Scan(&contrib)
	var poupanca int64
	q.QueryRowContext(ctx, `SELECT COALESCE(SUM(valor_centavos),0) FROM v_gastos WHERE competencia=? AND conta_como_consumo=0`, M).Scan(&poupanca)
	d.DestinadoEconomiaCentavos = contrib + poupanca

	if d.SaldoDisponivelCentavos, err = s.saldoDisponivel(ctx, q, hoje.String()); err != nil {
		return d, err
	}

	// Faturas em aberto e compromissos de fatura
	fats, err := s.faturas(ctx, q, 0, "")
	if err != nil {
		return d, err
	}
	nomes := map[int64]string{}
	cs, err := s.Cartoes(ctx)
	if err != nil {
		return d, err
	}
	atual := map[int64]string{}
	for _, c := range cs {
		nomes[c.ID] = c.Nome
		atual[c.ID] = c.FaturaAtual.Competencia
	}
	limite := hoje.AddDias(30).String()
	for _, f := range fats {
		switch f.Status {
		case cartao.Fechada, cartao.Parcial, cartao.Vencida:
			d.FaturasEmAbertoCentavos += f.SaldoDevedorCentavos
		case cartao.Aberta:
			if atual[f.CartaoID] == f.Competencia {
				d.FaturasEmAbertoCentavos += f.SaldoDevedorCentavos
			}
		}
		if f.Status != cartao.AnteriorAoControle && f.Status != cartao.Paga && f.SaldoDevedorCentavos > 0 && f.DataVencimento <= limite {
			d.ProximosCompromissos = append(d.ProximosCompromissos, Compromisso{Tipo: "fatura", ID: deref(f.ID),
				Descricao: "Fatura " + nomes[f.CartaoID], Data: f.DataVencimento, ValorCentavos: f.SaldoDevedorCentavos,
				Atrasado: f.Status == cartao.Vencida, CartaoID: f.CartaoID, Competencia: f.Competencia})
		}
	}

	// Despesas pendentes e receitas previstas até 30 dias (atrasadas incluídas)
	rows, err = q.QueryContext(ctx, `SELECT id, descricao, data_vencimento, valor_centavos FROM despesas
		WHERE status='pendente' AND excluido_em IS NULL AND data_vencimento IS NOT NULL AND data_vencimento<=?`, limite)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var c Compromisso
		if err := rows.Scan(&c.ID, &c.Descricao, &c.Data, &c.ValorCentavos); err != nil {
			rows.Close()
			return d, err
		}
		c.Tipo, c.Atrasado = "despesa", c.Data < hoje.String()
		d.ProximosCompromissos = append(d.ProximosCompromissos, c)
	}
	rows.Close()
	rows, err = q.QueryContext(ctx, `SELECT id, descricao, data_prevista, valor_liquido_centavos FROM receitas
		WHERE status='prevista' AND excluido_em IS NULL AND data_prevista<=?`, limite)
	if err != nil {
		return d, err
	}
	d.ReceitasAtrasadas = []Compromisso{}
	for rows.Next() {
		var c Compromisso
		if err := rows.Scan(&c.ID, &c.Descricao, &c.Data, &c.ValorCentavos); err != nil {
			rows.Close()
			return d, err
		}
		c.Tipo, c.Atrasado = "receita", c.Data < hoje.String()
		if c.Atrasado {
			d.ReceitasAtrasadas = append(d.ReceitasAtrasadas, c) // RN-REC-04: alerta
		} else {
			d.ProximosCompromissos = append(d.ProximosCompromissos, c)
		}
	}
	rows.Close()
	sort.SliceStable(d.ProximosCompromissos, func(i, j int) bool { return d.ProximosCompromissos[i].Data < d.ProximosCompromissos[j].Data })
	if d.ProximosCompromissos == nil {
		d.ProximosCompromissos = []Compromisso{}
	}

	// Série de 6 meses até M
	ini := m.AddMeses(-5)
	rec := map[string]int64{}
	des := map[string]int64{}
	rows, err = q.QueryContext(ctx, `SELECT competencia, SUM(valor_liquido_centavos) FROM receitas
		WHERE excluido_em IS NULL AND status<>'cancelada' AND competencia BETWEEN ? AND ? GROUP BY competencia`, ini.String(), M)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var c string
		var v int64
		rows.Scan(&c, &v)
		rec[c] = v
	}
	rows.Close()
	rows, err = q.QueryContext(ctx, `SELECT competencia, SUM(valor_centavos) FROM v_gastos
		WHERE conta_como_consumo=1 AND competencia BETWEEN ? AND ? GROUP BY competencia`, ini.String(), M)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var c string
		var v int64
		rows.Scan(&c, &v)
		des[c] = v
	}
	rows.Close()
	for c := ini; c.Comparar(m) <= 0; c = c.AddMeses(1) {
		d.Serie6m = append(d.Serie6m, MesResumo{c.String(), rec[c.String()], des[c.String()]})
	}

	// Gastos por categoria raiz em M
	rows, err = q.QueryContext(ctx, `SELECT g.categoria_raiz_id, c.nome, SUM(g.valor_centavos) FROM v_gastos g
		JOIN categorias c ON c.id=g.categoria_raiz_id WHERE g.competencia=? GROUP BY g.categoria_raiz_id ORDER BY 3 DESC`, M)
	if err != nil {
		return d, err
	}
	d.GastosPorCategoria = []CategoriaGasto{}
	for rows.Next() {
		var g CategoriaGasto
		rows.Scan(&g.CategoriaID, &g.Nome, &g.ValorCentavos)
		d.GastosPorCategoria = append(d.GastosPorCategoria, g)
	}
	rows.Close()

	d.CartaoPorCompetencia, err = s.serieCartao(ctx, 0, m.AddMeses(-6), m.AddMeses(6))
	return d, err
}
