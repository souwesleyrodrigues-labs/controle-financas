package servico

import "testing"

func (a *ambiente) receber(t *testing.T, uid int64, valor int64, data string) {
	t.Helper()
	var cat int64
	a.s.DB.QueryRow(`SELECT id FROM categorias WHERE nome='Salário' AND usuario_id=?`, uid).Scan(&cat)
	conta := a.contaW
	if uid == a.marilia {
		conta = a.contaM
	}
	if _, err := a.s.CriarReceita(a.ctx, uid, ReceitaEntrada{Descricao: "Salário", ValorLiquidoCentavos: valor, UsuarioID: uid,
		CategoriaID: cat, TipoRenda: "fixa", DataPrevista: data, Status: "recebida", DataRecebimento: data, ContaID: &conta}); err != nil {
		t.Fatal(err)
	}
}

func (a *ambiente) gastar(t *testing.T, pagador int64, valor int64, data string, paga bool, beneficiario *int64) {
	t.Helper()
	conta := a.contaW
	if pagador == a.marilia {
		conta = a.contaM
	}
	e := DespesaEntrada{Descricao: "Gasto", ValorCentavos: valor, CategoriaID: a.categoria(t, "Supermercado"), TipoDespesa: "variavel",
		PagoPorUsuarioID: pagador, Natureza: "compartilhada", DataVencimento: data, FormaPagamento: "pix", ContaID: &conta}
	if beneficiario != nil {
		e.Natureza, e.BeneficiarioUsuarioID = "individual", beneficiario
	}
	if paga {
		e.Status, e.DataPagamento = "paga", data
	}
	if _, err := a.s.CriarDespesa(a.ctx, pagador, e); err != nil {
		t.Fatal(err)
	}
}

func saldoDe(ps []SaldoPessoa, uid int64) int64 {
	for _, p := range ps {
		if p.UsuarioID == uid {
			return p.SaldoCentavos
		}
	}
	return 0
}

// Caso de teste 7 com lançamentos reais, mais um individual e uma pendente.
func TestCaso7Divisao(t *testing.T) {
	a := novoAmbiente(t, "2026-11-20")
	if err := a.s.AtualizarConfigDivisao(a.ctx, a.wesley, ConfigDivisao{Modelo: "proporcional", BaseRenda: "mes"}); err != nil {
		t.Fatal(err)
	}
	a.receber(t, a.marilia, 600000, "2026-11-05")
	a.receber(t, a.wesley, 400000, "2026-11-05")
	a.gastar(t, a.marilia, 450000, "2026-11-10", true, nil)
	a.gastar(t, a.wesley, 50000, "2026-11-12", true, nil)
	a.gastar(t, a.wesley, 30000, "2026-11-25", false, nil)       // pendente: entra em D, não em D_pago
	a.gastar(t, a.wesley, 20000, "2026-11-15", true, &a.marilia) // Wesley pagou algo só da Marília

	d, err := a.s.Divisao(a.ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.CompartilhadoCentavos != 530000 || d.CompartilhadoPagoCentavos != 500000 || d.CompartilhadoPendenteCentavos != 30000 {
		t.Errorf("D=%d D_pago=%d", d.CompartilhadoCentavos, d.CompartilhadoPagoCentavos)
	}
	w, m := d.Pessoas[0], d.Pessoas[1]
	if w.PesoBP != 4000 || m.PesoBP != 6000 || w.CotaPagaCentavos != 200000 || m.CotaPagaCentavos != 300000 {
		t.Errorf("pesos/cotas: %+v %+v", w, m)
	}
	// W: 500 − 2000 + 200 = −1300 · M: 4500 − 3000 − 200 = +1300
	if w.SaldoCentavos != -130000 || m.SaldoCentavos != 130000 {
		t.Errorf("saldos W=%d M=%d", w.SaldoCentavos, m.SaldoCentavos)
	}
	if s := d.Sugestao; s == nil || s.DeUsuarioID != a.wesley || s.ValorCentavos != 130000 {
		t.Errorf("sugestão = %+v", s)
	}
	if len(d.Individuais) != 1 || d.Individuais[0].ValorCentavos != 20000 {
		t.Errorf("individuais = %+v", d.Individuais)
	}

	// acerto registrado zera o mês
	if _, err := a.s.CriarTransferencia(a.ctx, a.wesley, TransferenciaEntrada{ContaOrigemID: a.contaW, ContaDestinoID: a.contaM,
		ValorCentavos: 130000, Data: "2026-11-20", Tipo: "acerto_divisao"}); err != nil {
		t.Fatal(err)
	}
	d, _ = a.s.Divisao(a.ctx, "")
	if d.Pessoas[0].SaldoCentavos != 0 || d.Pessoas[1].SaldoCentavos != 0 || d.Sugestao != nil || len(d.Acertos) != 1 {
		t.Errorf("após acerto: %+v sugestão=%+v", d.Pessoas, d.Sugestao)
	}

	// dezembro sem renda: cai para igualitária com aviso; acumulado soma mês a mês
	a.rel.ir("2026-12-10")
	a.gastar(t, a.marilia, 100000, "2026-12-08", true, nil)
	d, err = a.s.Divisao(a.ctx, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Avisos) != 1 || d.Avisos[0] != "RENDA_ZERO_DIVISAO_IGUAL" {
		t.Errorf("avisos = %v", d.Avisos)
	}
	if d.AcumuladoDesde != "2026-11" || saldoDe(d.Acumulado, a.wesley) != -50000 || saldoDe(d.Acumulado, a.marilia) != 50000 {
		t.Errorf("acumulado desde %s = %+v", d.AcumuladoDesde, d.Acumulado)
	}
	if len(d.Historico) != 2 {
		t.Errorf("histórico = %+v", d.Historico)
	}

	// acerto de dezembro feito em janeiro: dezembro continua devendo, o acumulado zera
	a.rel.ir("2027-01-05")
	if _, err := a.s.CriarTransferencia(a.ctx, a.wesley, TransferenciaEntrada{ContaOrigemID: a.contaW, ContaDestinoID: a.contaM,
		ValorCentavos: 50000, Data: "2027-01-05", Tipo: "acerto_divisao"}); err != nil {
		t.Fatal(err)
	}
	d, _ = a.s.Divisao(a.ctx, "")
	if saldoDe(d.Acumulado, a.wesley) != 0 || d.SugestaoAcumulada != nil {
		t.Errorf("acumulado após acerto tardio = %+v", d.Acumulado)
	}
}

func TestConfigDivisao(t *testing.T) {
	a := novoAmbiente(t, "2026-11-20")
	c, _ := a.s.ConfigDivisao(a.ctx)
	if c.Modelo != "proporcional" || c.BaseRenda != "media_3m" || len(c.Personalizados) != 2 {
		t.Errorf("padrão = %+v", c)
	}
	err := a.s.AtualizarConfigDivisao(a.ctx, a.wesley, ConfigDivisao{Modelo: "personalizada", BaseRenda: "mes",
		Personalizados: []PesoPersonalizado{{a.wesley, 3000}, {a.marilia, 6000}}})
	if codigo(err) != "PERCENTUAIS_INVALIDOS" {
		t.Errorf("soma 90%%: %v", err)
	}
	if err := a.s.AtualizarConfigDivisao(a.ctx, a.wesley, ConfigDivisao{Modelo: "personalizada", BaseRenda: "mes",
		Personalizados: []PesoPersonalizado{{a.wesley, 3000}, {a.marilia, 7000}}}); err != nil {
		t.Fatal(err)
	}
	a.gastar(t, a.marilia, 100000, "2026-11-10", true, nil)
	d, _ := a.s.Divisao(a.ctx, "")
	if d.Pessoas[0].CotaPagaCentavos != 30000 || d.Pessoas[1].SaldoCentavos != 30000 {
		t.Errorf("personalizada: %+v", d.Pessoas)
	}
}
