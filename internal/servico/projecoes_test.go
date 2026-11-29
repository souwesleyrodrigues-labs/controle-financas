package servico

import (
	"testing"

	"financas/internal/dominio/projecao"
)

func (a *ambiente) catReceita(t *testing.T, nome string, uid int64) int64 {
	var id int64
	if err := a.s.DB.QueryRow(`SELECT id FROM categorias WHERE nome=? AND usuario_id=?`, nome, uid).Scan(&id); err != nil {
		t.Fatal(nome, err)
	}
	return id
}

func (a *ambiente) receita(t *testing.T, uid int64, cat int64, tipo string, valor int64, data string, recebida bool) {
	t.Helper()
	e := ReceitaEntrada{Descricao: "R", ValorLiquidoCentavos: valor, UsuarioID: uid, CategoriaID: cat, TipoRenda: tipo, DataPrevista: data}
	if recebida {
		conta := a.contaW
		if uid == a.marilia {
			conta = a.contaM
		}
		e.Status, e.DataRecebimento, e.ContaID = "recebida", data, &conta
	}
	if _, err := a.s.CriarReceita(a.ctx, uid, e); err != nil {
		t.Fatal(err)
	}
}

// Caso de teste 11 montado com lançamentos reais; hoje = 15/12/2026, m1 = 2027-01.
func TestCaso11Projecao(t *testing.T) {
	a := novoAmbiente(t, "2026-12-15")
	plantao, frela := a.catReceita(t, "Plantões médicos", a.marilia), a.catReceita(t, "Freelancer de desenvolvimento", a.wesley)
	salW, salM := a.catReceita(t, "Salário", a.wesley), a.catReceita(t, "Salário", a.marilia)

	// Histórico H = jun..nov/2026: Marília 2.500/mês de plantão; Wesley [0;1500;0;2000;500;0]; gastos avulsos 4.000/mês
	wes := []int64{0, 150000, 0, 200000, 50000, 0}
	for i, mes := range []string{"06", "07", "08", "09", "10", "11"} {
		a.receita(t, a.marilia, plantao, "variavel", 250000, "2026-"+mes+"-15", true)
		if wes[i] > 0 {
			a.receita(t, a.wesley, frela, "variavel", wes[i], "2026-"+mes+"-20", true)
		}
		a.gastar(t, a.wesley, 400000, "2026-"+mes+"-10", true, nil)
	}

	// Jan/2027: fixas 7.000 (recorrência) + 9.000 (avulsa); Vreg Marília 3.000
	if _, err := a.s.CriarRecorrencia(a.ctx, a.wesley, RecorrenciaEntrada{Alvo: "receita", Descricao: "Salário W", ValorCentavos: 700000,
		Dia: 5, DataInicio: "2026-12-05", CategoriaID: salW, UsuarioID: a.wesley, TipoRenda: "fixa"}); err != nil {
		t.Fatal(err)
	}
	a.receita(t, a.marilia, salM, "fixa", 900000, "2027-01-05", false)
	a.receita(t, a.marilia, plantao, "variavel", 300000, "2027-01-25", false)

	// Recorrentes 8.000 (aluguel) e comprometido 1.500 (parcela 1.200 + boleto 300)
	if _, err := a.s.CriarRecorrencia(a.ctx, a.wesley, RecorrenciaEntrada{Alvo: "despesa", Descricao: "Aluguel", ValorCentavos: 800000, Dia: 10,
		DataInicio: "2027-01-10", CategoriaID: a.categoria(t, "Moradia"), UsuarioID: a.wesley, TipoDespesa: "fixa", FormaPagamento: "boleto"}); err != nil {
		t.Fatal(err)
	}
	cid := a.cartaoA(t) // fecha 5, vence 12
	if _, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "Mercado", ValorTotalCentavos: 120000,
		DataCompra: "2026-12-20", CategoriaID: a.categoria(t, "Supermercado")}); err != nil {
		t.Fatal(err)
	}
	a.gastar(t, a.wesley, 30000, "2027-01-20", false, nil)
	// Assinatura no cartão todo dia 28 a partir de fev: cai na fatura do mês seguinte (virtual)
	if _, err := a.s.CriarRecorrencia(a.ctx, a.wesley, RecorrenciaEntrada{Alvo: "compra_cartao", Descricao: "Streaming", ValorCentavos: 5000,
		Dia: 28, DataInicio: "2027-02-28", CategoriaID: a.categoria(t, "Assinaturas"), UsuarioID: a.wesley, CartaoID: &cid}); err != nil {
		t.Fatal(err)
	}

	p, err := a.s.Projecoes(a.ctx, a.wesley)
	if err != nil {
		t.Fatal(err)
	}
	if p.Historico.Meses != 6 || p.Historico.GastoMedioCentavos != 400000 || len(p.Avisos) != 0 {
		t.Fatalf("histórico = %+v avisos=%v", p.Historico, p.Avisos)
	}
	quer := map[projecao.Cenario][3]int64{
		projecao.Conservador: {1840000, 1240000, 600000},
		projecao.Base:        {1966667, 1200000, 766667},
		projecao.Otimista:    {2100000, 1160000, 940000},
	}
	for _, c := range p.Cenarios {
		jan := c.Meses[0]
		q := quer[c.Cenario]
		if jan.Competencia != "2027-01" || jan.Receitas.TotalCentavos != q[0] || jan.Despesas.TotalCentavos != q[1] || jan.ResultadoCentavos != q[2] {
			t.Errorf("%s jan: receitas=%d despesas=%d resultado=%d (%+v %+v); quer %v",
				c.Cenario, jan.Receitas.TotalCentavos, jan.Despesas.TotalCentavos, jan.ResultadoCentavos, jan.Receitas, jan.Despesas, q)
		}
		if c.Meses[1].SaldoCentavos != c.Meses[0].SaldoCentavos+c.Meses[1].ResultadoCentavos {
			t.Errorf("%s: saldo acumulado inconsistente", c.Cenario)
		}
	}
	base := p.Cenarios[1]
	// recorrências virtuais: salário em mar; aluguel + streaming (28/02 → fatura 2027-03)
	fev, mar := base.Meses[1], base.Meses[2]
	if mar.Receitas.FixasCentavos != 700000 || fev.Despesas.RecorrentesCentavos != 800000 || mar.Despesas.RecorrentesCentavos != 805000 {
		t.Errorf("virtuais: mar fixas=%d fev rec=%d mar rec=%d", mar.Receitas.FixasCentavos, fev.Despesas.RecorrentesCentavos, mar.Despesas.RecorrentesCentavos)
	}
	// fluxo de 30 dias (15/12 a 14/01): +7.000 +9.000 −8.000 −1.200 (fatura de jan vence 12/01)
	f := base.Fluxo30
	if len(f) == 0 || f[len(f)-1].SaldoCentavos-p.SaldoInicialCentavos != 680000 {
		t.Errorf("fluxo 30 dias = %+v (S0 %d)", f, p.SaldoInicialCentavos)
	}
	// snapshot automático: um por mês, mesmo com várias consultas
	a.s.Projecoes(a.ctx, a.wesley)
	var n int
	a.s.DB.QueryRow(`SELECT COUNT(*) FROM projecoes_snapshot WHERE competencia_base='2026-12' AND origem='automatica'`).Scan(&n)
	if n != 1 {
		t.Errorf("snapshots = %d", n)
	}
}

func TestProjecaoSemHistorico(t *testing.T) {
	a := novoAmbiente(t, "2026-11-20")
	p, err := a.s.Projecoes(a.ctx, a.wesley)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Avisos) != 1 || p.Avisos[0] != projecao.AvisoHistoricoInsuficiente {
		t.Errorf("avisos = %v", p.Avisos)
	}
	for _, c := range p.Cenarios {
		if len(c.Meses) != 12 || c.Meses[11].SaldoCentavos != c.MesAtual.SaldoCentavos {
			t.Errorf("%s: sem dados o saldo deveria ficar parado", c.Cenario)
		}
	}
}

// Item de mês futuro já pago saiu do saldo de hoje e não pode ser descontado de novo.
func TestProjecaoNaoDescontaFuturoJaPago(t *testing.T) {
	a := novoAmbiente(t, "2026-11-20")
	cat := a.categoria(t, "Educação")
	conta := a.contaW
	if _, err := a.s.CriarDespesa(a.ctx, a.wesley, DespesaEntrada{Descricao: "Escola dez", ValorCentavos: 100000, CategoriaID: cat,
		TipoDespesa: "fixa", PagoPorUsuarioID: a.wesley, Natureza: "compartilhada", DataVencimento: "2026-12-10", FormaPagamento: "pix",
		Status: "paga", DataPagamento: "2026-11-20", ContaID: &conta}); err != nil {
		t.Fatal(err)
	}
	p, _ := a.s.Projecoes(a.ctx, a.wesley)
	if dez := p.Cenarios[1].Meses[0]; dez.Despesas.ComprometidoCentavos != 0 {
		t.Errorf("dezembro já pago entrou como comprometido: %d", dez.Despesas.ComprometidoCentavos)
	}
}
