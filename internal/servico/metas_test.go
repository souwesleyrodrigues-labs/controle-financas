package servico

import "testing"

func (a *ambiente) saldoConta(t *testing.T, id int64) int64 {
	t.Helper()
	cs, err := a.s.Contas(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.ID == id {
			return c.SaldoAtualCentavos
		}
	}
	t.Fatalf("conta %d não encontrada", id)
	return 0
}

func TestMetaReservaComMovimentacao(t *testing.T) {
	a := novoAmbiente(t, "2026-12-15")
	// histórico essencial: 6.000/mês de jun a nov (exemplo da RN-MET-04)
	for _, mes := range []string{"06", "07", "08", "09", "10", "11"} {
		a.gastar(t, a.wesley, 600000, "2026-"+mes+"-10", true, nil)
	}
	poup, err := a.s.CriarConta(a.ctx, a.wesley, ContaEntrada{Nome: "Poupança", Tipo: "reserva", DataSaldoInicial: "2026-11-01"})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := a.s.CriarMeta(a.ctx, a.wesley, MetaEntrada{Nome: "Reserva", Tipo: "reserva_emergencia", ValorAlvoCentavos: 3600000,
		ContribuicaoMensalCentavos: 150000, Prazo: "2027-12-31", ContaID: &poup})
	if err != nil {
		t.Fatal(err)
	}
	dispAntes, _ := a.s.saldoDisponivel(a.ctx, a.s.DB, "2026-12-15")
	wesAntes := a.saldoConta(t, a.contaW)

	// aporte de 30.000 saindo da conta do Wesley para a poupança da meta
	ap, err := a.s.Contribuir(a.ctx, a.wesley, meta, ContribuicaoEntrada{Tipo: "aporte", ValorCentavos: 3000000, Data: "2026-12-15",
		Movimentar: true, ContaID: &a.contaW})
	if err != nil {
		t.Fatal(err)
	}
	if a.saldoConta(t, poup) != 3000000 {
		t.Errorf("poupança = %d", a.saldoConta(t, poup))
	}
	dispDepois, _ := a.s.saldoDisponivel(a.ctx, a.s.DB, "2026-12-15")
	if dispAntes-dispDepois != 3000000 {
		t.Errorf("saldo disponível deveria cair 30.000 (reserva não é líquida): %d → %d", dispAntes, dispDepois)
	}
	l, _ := a.s.Metas(a.ctx)
	m := l.Itens[0]
	// 30.000 / 36.000 = 83,33%; faltam 6.000 a 1.500/mês = 4 meses → abr/2027, no prazo
	if m.AcumuladoCentavos != 3000000 || m.ProgressoBP != 8333 || *m.Previsao.Competencia != "2027-04" || m.Previsao.Situacao != "no_prazo" {
		t.Errorf("meta = %+v previsão %+v", m, m.Previsao)
	}
	if r := l.Reserva; r.EssencialMedioCentavos != 600000 || r.MesesCobertosDecimos == nil || *r.MesesCobertosDecimos != 50 {
		t.Errorf("reserva = %+v", r)
	}
	// RN-DSH: destinado à economia inclui o aporte; RN-PRJ-03: aporte planejado entra na projeção
	if d, _ := a.s.Dashboard(a.ctx, "2026-12"); d.DestinadoEconomiaCentavos != 3000000 {
		t.Errorf("destinado à economia = %d", d.DestinadoEconomiaCentavos)
	}
	if p, _ := a.s.Projecoes(a.ctx, a.wesley); p.Cenarios[1].Meses[0].AportesCentavos != 150000 {
		t.Errorf("aportes projetados = %d", p.Cenarios[1].Meses[0].AportesCentavos)
	}

	// retiradas: nunca deixam o saldo da meta negativo
	if _, err := a.s.Contribuir(a.ctx, a.wesley, meta, ContribuicaoEntrada{Tipo: "retirada", ValorCentavos: 3000001, Data: "2026-12-15"}); codigo(err) != "RETIRADA_MAIOR_QUE_SALDO" {
		t.Errorf("retirada maior: %v", err)
	}
	ret, err := a.s.Contribuir(a.ctx, a.marilia, meta, ContribuicaoEntrada{Tipo: "retirada", ValorCentavos: 2500000, Data: "2026-12-15",
		Movimentar: true, ContaID: &a.contaM})
	if err != nil {
		t.Fatal(err)
	}
	if a.saldoConta(t, poup) != 500000 || a.saldoConta(t, a.contaM) != 2500000 {
		t.Errorf("após resgate: poupança=%d Marília=%d", a.saldoConta(t, poup), a.saldoConta(t, a.contaM))
	}
	if err := a.s.ExcluirContribuicao(a.ctx, a.wesley, ap); codigo(err) != "RETIRADA_MAIOR_QUE_SALDO" {
		t.Errorf("excluir aporte deixaria negativo: %v", err)
	}
	if err := a.s.ExcluirContribuicao(a.ctx, a.wesley, ret); err != nil {
		t.Fatal(err)
	}
	if err := a.s.ExcluirContribuicao(a.ctx, a.wesley, ap); err != nil {
		t.Fatal(err)
	}
	if a.saldoConta(t, poup) != 0 || a.saldoConta(t, a.contaW) != wesAntes {
		t.Errorf("transferências não foram desfeitas: poupança=%d Wesley=%d", a.saldoConta(t, poup), a.saldoConta(t, a.contaW))
	}
	// movimentar exige conta na meta
	semConta, _ := a.s.CriarMeta(a.ctx, a.wesley, MetaEntrada{Nome: "Viagem", Tipo: "viagem", ValorAlvoCentavos: 100})
	if _, err := a.s.Contribuir(a.ctx, a.wesley, semConta, ContribuicaoEntrada{Tipo: "aporte", ValorCentavos: 1, Data: "2026-12-15",
		Movimentar: true, ContaID: &a.contaW}); codigo(err) != "VALIDACAO" {
		t.Errorf("movimentar sem conta: %v", err)
	}
	if err := a.s.MudarStatusMeta(a.ctx, a.wesley, semConta, "concluida"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.s.Contribuir(a.ctx, a.wesley, semConta, ContribuicaoEntrada{Tipo: "aporte", ValorCentavos: 1, Data: "2026-12-15"}); codigo(err) != "META_CONCLUIDA" {
		t.Errorf("aporte em meta concluída: %v", err)
	}
}

func TestOrcamento(t *testing.T) {
	a := novoAmbiente(t, "2026-12-15")
	sup, lazer := a.categoria(t, "Supermercado"), a.categoria(t, "Lazer")
	if _, err := a.s.CopiarOrcamento(a.ctx, a.wesley, "2026-12"); codigo(err) != "SEM_ORCAMENTO_ANTERIOR" {
		t.Errorf("copiar sem anterior: %v", err)
	}
	mil, cem := int64(100000), int64(10000)
	if err := a.s.SalvarOrcamento(a.ctx, a.wesley, OrcamentoEntrada{Competencia: "2026-12",
		Itens: []ItemOrcamento{{sup, &mil}, {lazer, &cem}}}); err != nil {
		t.Fatal(err)
	}
	a.gastar(t, a.wesley, 85000, "2026-12-05", true, nil) // supermercado: 85% → atenção
	if _, err := a.s.CriarDespesa(a.ctx, a.wesley, DespesaEntrada{Descricao: "Cinema", ValorCentavos: 15000, CategoriaID: lazer,
		TipoDespesa: "eventual", PagoPorUsuarioID: a.wesley, Natureza: "compartilhada", DataVencimento: "2026-12-20", FormaPagamento: "pix"}); err != nil {
		t.Fatal(err)
	}
	o, err := a.s.Orcamento(a.ctx, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	linhas := map[int64]LinhaOrcamento{}
	for _, l := range o.Linhas {
		linhas[l.CategoriaID] = l
	}
	if l := linhas[sup]; *l.UsoBP != 8500 || l.Alerta != "atencao" {
		t.Errorf("supermercado = %+v", l)
	}
	if l := linhas[lazer]; l.ExecutadoCentavos != 15000 || l.Alerta != "estourado" {
		t.Errorf("lazer (pendente também conta) = %+v", l)
	}
	if o.PlanejadoCentavos != 110000 || o.ExecutadoOrcadoCentavos != 100000 || o.Linhas[0].PlanejadoCentavos == nil {
		t.Errorf("totais = %+v", o)
	}
	n, err := a.s.CopiarOrcamento(a.ctx, a.wesley, "2027-01")
	if err != nil || n != 2 {
		t.Fatalf("copiar: %d %v", n, err)
	}
	// subcategoria não recebe orçamento; nil remove
	filha, err := a.s.CriarCategoria(a.ctx, a.wesley, CategoriaEntrada{Nome: "Feira", Tipo: "despesa", CategoriaPaiID: &sup})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.s.SalvarOrcamento(a.ctx, a.wesley, OrcamentoEntrada{Competencia: "2027-01", Itens: []ItemOrcamento{{filha, &mil}}}); codigo(err) != "VALIDACAO" {
		t.Errorf("subcategoria: %v", err)
	}
	if err := a.s.SalvarOrcamento(a.ctx, a.wesley, OrcamentoEntrada{Competencia: "2027-01", Itens: []ItemOrcamento{{lazer, nil}}}); err != nil {
		t.Fatal(err)
	}
	if o, _ := a.s.Orcamento(a.ctx, "2027-01"); o.PlanejadoCentavos != 100000 || !o.TemOrcamentoAnterior {
		t.Errorf("jan: %+v", o)
	}
}
