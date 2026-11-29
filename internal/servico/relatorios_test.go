package servico

import (
	"strings"
	"testing"

	"financas/internal/relatorio"
)

func linhaPor(sec relatorio.Secao, chave, valor string) relatorio.Linha {
	for _, l := range sec.Linhas {
		if l[chave] == valor {
			return l
		}
	}
	return nil
}

func TestRelatorios(t *testing.T) {
	a := novoAmbiente(t, "2026-11-20")
	salW := a.catReceita(t, "Salário", a.wesley)
	a.receita(t, a.wesley, salW, "fixa", 100000, "2026-11-05", true) // entra na Conta Wesley
	a.gastar(t, a.wesley, 30000, "2026-11-08", true, nil)            // supermercado pago
	conta := a.contaW
	if _, err := a.s.CriarDespesa(a.ctx, a.wesley, DespesaEntrada{Descricao: "Tesouro", ValorCentavos: 10000, CategoriaID: a.categoria(t, "Investimentos"),
		TipoDespesa: "eventual", PagoPorUsuarioID: a.wesley, Natureza: "compartilhada", DataVencimento: "2026-11-09", FormaPagamento: "pix",
		Status: "paga", DataPagamento: "2026-11-09", ContaID: &conta}); err != nil {
		t.Fatal(err)
	}
	a.gastar(t, a.wesley, 5000, "2026-11-12", true, &a.marilia) // individual da Marília pago pelo Wesley
	cid := a.cartaoA(t)                                         // fecha 5, vence 12, controle desde 2026-11
	if _, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "Geladeira", ValorTotalCentavos: 120000,
		NumParcelas: 6, DataCompra: "2026-11-10", CategoriaID: a.categoria(t, "Moradia")}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ { // 8 corridas no mesmo lugar na fatura de dez
		a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "Uber Trip", ValorTotalCentavos: 2000,
			DataCompra: "2026-11-1" + string(rune('0'+i)), CategoriaID: a.categoria(t, "Transporte")})
	}
	a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Tipo: "encargo", Descricao: "IOF", ValorTotalCentavos: 320, DataCompra: "2026-11-15"})
	a.s.Projecoes(a.ctx, a.wesley) // grava o snapshot de nov (base para comparar dez)

	a.rel.ir("2026-12-15")
	a.gastar(t, a.wesley, 20000, "2026-12-01", false, nil) // pendente, venceu dia 1
	f, _ := a.s.FaturaDetalhe(a.ctx, cid, "2026-12")
	a.s.PagarFatura(a.ctx, a.wesley, PagamentoEntrada{FaturaID: *f.ID, ContaID: a.contaW, ValorCentavos: 20000, DataPagamento: "2026-12-12"})

	rel := func(tipo string, fr FiltrosRelatorio) relatorio.Relatorio {
		t.Helper()
		r, err := a.s.Relatorio(a.ctx, tipo, fr)
		if err != nil {
			t.Fatalf("%s: %v", tipo, err)
		}
		return r
	}
	periodo := FiltrosRelatorio{De: "2026-11", Ate: "2026-12"}

	// receitas × despesas: investimento não é consumo
	rd := rel("receitas-despesas", periodo)
	nov := linhaPor(rd.Secoes[0], "competencia", "2026-11")
	if nov["receitas"] != int64(100000) || nov["despesas"] != int64(35000) || nov["resultado"] != int64(65000) || *nov["comprometido"].(*int64) != 3500 {
		t.Errorf("receitas × despesas nov = %v", nov)
	}
	// dez: geladeira 200 + 8 Ubers 160 + IOF 3,20 + mercado pendente 200
	if dez := linhaPor(rd.Secoes[0], "competencia", "2026-12"); dez["despesas"] != int64(56320) {
		t.Errorf("dez = %v", dez)
	}

	// patrimônio: nov = 1.000 − 300 − 100 − 50 = 550 nas contas; cartão 1.200 + 160 + 3,20 a pagar
	pt := rel("evolucao-patrimonial", periodo)
	pn := linhaPor(pt.Secoes[0], "competencia", "2026-11")
	if pn["contas"] != int64(55000) || pn["cartoes"] != int64(136320) || pn["patrimonio"] != int64(55000-136320) {
		t.Errorf("patrimônio nov = %v", pn)
	}
	// dez: pagar 200 da fatura tira das contas e do cartão (patrimônio igual)
	if pd := linhaPor(pt.Secoes[0], "competencia", "2026-12"); pd["contas"] != int64(35000) || pd["variacao"] != int64(0) || pd["data"] != "2026-12-15" {
		t.Errorf("patrimônio dez = %v", pd)
	}

	// individual × compartilhado
	ic := rel("individual-compartilhado", periodo)
	if l := linhaPor(ic.Secoes[0], "beneficiario", "Marília"); l == nil || l["valor"] != int64(5000) || l["pagador"] != "Wesley" {
		t.Errorf("individual = %v", ic.Secoes[0].Linhas)
	}

	// parcelamentos: 6x de 200, 6 restantes a partir de dez
	pc := rel("parcelamentos", FiltrosRelatorio{})
	if l := linhaPor(pc.Secoes[0], "descricao", "Geladeira"); l == nil || l["restantes"] != 6 || l["restante"] != int64(120000) {
		t.Errorf("parcelamentos = %v", pc.Secoes[0].Linhas)
	}

	// por cartão (pivô)
	if l := linhaPor(rel("por-cartao", periodo).Secoes[0], "competencia", "2026-12"); l["total"] != int64(36320) {
		t.Errorf("por cartão dez = %v", l)
	}

	// atrasadas: mercado venceu dia 1 (14 dias); fatura de dez (363,20) paga só 200 → 163,20 vencida desde 12/12
	at := rel("atrasadas", FiltrosRelatorio{})
	if ls := at.Secoes[0].Linhas; len(ls) != 2 || ls[0]["dias"] != 14 || ls[1]["tipo"] != "Fatura vencida" || ls[1]["valor"] != int64(16320) || ls[1]["dias"] != 3 {
		t.Errorf("atrasadas = %v", ls)
	}
	if at.Secoes[0].Totais["valor"] != int64(36320) {
		t.Errorf("total a pagar = %v", at.Secoes[0].Totais)
	}

	// análise de extratos: 8 Ubers na mesma fatura e IOF viram oportunidades
	ae := rel("analise-extratos", periodo)
	ops := ae.Secoes[1]
	var tipos []string
	for _, l := range ops.Linhas {
		tipos = append(tipos, l["tipo"].(string))
	}
	if !strings.Contains(strings.Join(tipos, "|"), "Compras frequentes") || !strings.Contains(strings.Join(tipos, "|"), "Juros e tarifas") {
		t.Errorf("oportunidades = %v", tipos)
	}
	if top := ae.Secoes[3].Linhas[0]; top["estabelecimento"] != "UBER TRIP" || top["transacoes"] != int64(8) {
		t.Errorf("estabelecimento mais frequente = %v", top)
	}

	// planejado × realizado: usa a projeção gravada em nov para dez
	pr := rel("planejado-realizado", FiltrosRelatorio{Ate: "2026-12"})
	if len(pr.Secoes[1].Linhas) != 3 {
		t.Errorf("projeção × realizado sem linhas: %+v", pr.Secoes[1])
	}

	// comparação: dez × nov
	cp := rel("comparacao", FiltrosRelatorio{De: "2026-11", Ate: "2026-12"})
	if tot := cp.Secoes[0].Totais; tot["a"] != int64(45000) || tot["b"] != int64(56320) {
		t.Errorf("comparação = %v", tot)
	}

	if _, err := a.s.Relatorio(a.ctx, "por-categoria", FiltrosRelatorio{De: "2024-01", Ate: "2026-12"}); codigo(err) != "PERIODO_LONGO" {
		t.Errorf("período longo: %v", err)
	}

	// CSV no formato da RN-REL
	csv := string(relatorio.CSV(rd))
	if !strings.HasPrefix(csv, "\xef\xbb\xbfMês;Receitas (R$);Despesas (R$);Resultado (R$);Renda comprometida (%)\r\n11/2026;1000,00;350,00;650,00;35,00") {
		t.Errorf("csv = %q", csv[:120])
	}
}
