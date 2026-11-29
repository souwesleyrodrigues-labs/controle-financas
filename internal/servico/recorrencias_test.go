package servico

import "testing"

func (a *ambiente) despesasRec(t *testing.T, recID int64) map[string]Despesa {
	t.Helper()
	ds, err := a.s.Despesas(a.ctx, FiltroDespesas{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Despesa{}
	for _, d := range ds {
		if d.RecorrenciaID != nil && *d.RecorrenciaID == recID {
			out[d.Competencia] = d
		}
	}
	return out
}

func (a *ambiente) aluguel(t *testing.T) (RecorrenciaEntrada, RecorrenciaCriada) {
	t.Helper()
	e := RecorrenciaEntrada{Alvo: "despesa", Descricao: "Aluguel", ValorCentavos: 250000, Dia: 10, DataInicio: "2026-11-10",
		CategoriaID: a.categoria(t, "Moradia"), UsuarioID: a.wesley, Natureza: "compartilhada", TipoDespesa: "fixa", FormaPagamento: "boleto"}
	out, err := a.s.CriarRecorrencia(a.ctx, a.wesley, e)
	if err != nil {
		t.Fatal(err)
	}
	return e, out
}

// Caso de teste 10 (RN-RCR-02).
func TestCaso10Recorrencia(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	_, rec := a.aluguel(t)
	if rec.Geradas != 2 {
		t.Fatalf("geradas = %d; quer 2 (nov e dez)", rec.Geradas)
	}
	ds := a.despesasRec(t, rec.ID)
	if ds["2026-11"].Status != "pendente" || *ds["2026-11"].DataVencimento != "2026-11-10" || ds["2026-11"].StatusExibido != "atrasada" {
		t.Errorf("nov = %+v", ds["2026-11"])
	}
	if *ds["2026-12"].DataVencimento != "2026-12-10" || ds["2026-12"].ValorCentavos != 250000 {
		t.Errorf("dez = %+v", ds["2026-12"])
	}
	if n, _ := a.s.GerarRecorrencias(a.ctx, 0); n != 0 {
		t.Errorf("segunda geração criou %d", n)
	}
	a.rel.ir("2026-12-01")
	if n, _ := a.s.GerarRecorrencias(a.ctx, 0); n != 1 {
		t.Errorf("em 01/12 deveria surgir jan/2027; geradas = %d", n)
	}
	if _, ok := a.despesasRec(t, rec.ID)["2027-01"]; !ok {
		t.Error("jan/2027 ausente")
	}
	// ocorrência excluída não volta
	if err := a.s.ExcluirDespesa(a.ctx, a.wesley, ds["2026-12"].ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := a.s.GerarRecorrencias(a.ctx, 0); n != 0 {
		t.Errorf("ocorrência excluída foi regenerada (%d)", n)
	}
}

// RN-RCR-03: edição afeta só o futuro; "aplicar às futuras" atualiza pendentes com data ≥ hoje.
func TestEdicaoRecorrencia(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	e, rec := a.aluguel(t)
	e.ValorCentavos = 270000
	if _, err := a.s.AtualizarRecorrencia(a.ctx, a.wesley, rec.ID, e); err != nil {
		t.Fatal(err)
	}
	if ds := a.despesasRec(t, rec.ID); ds["2026-12"].ValorCentavos != 250000 {
		t.Errorf("sem aplicar_futuras não deveria mudar dez: %d", ds["2026-12"].ValorCentavos)
	}
	e.AplicarFuturas, e.Dia = true, 15
	if _, err := a.s.AtualizarRecorrencia(a.ctx, a.wesley, rec.ID, e); err != nil {
		t.Fatal(err)
	}
	ds := a.despesasRec(t, rec.ID)
	if ds["2026-11"].ValorCentavos != 250000 {
		t.Errorf("nov (data < hoje) mudou: %d", ds["2026-11"].ValorCentavos)
	}
	if ds["2026-12"].ValorCentavos != 270000 || *ds["2026-12"].DataVencimento != "2026-12-15" {
		t.Errorf("dez = %d %s", ds["2026-12"].ValorCentavos, *ds["2026-12"].DataVencimento)
	}
	// fim antecipado cancela a pendente futura
	e.DataFim = "2026-11-30"
	if _, err := a.s.AtualizarRecorrencia(a.ctx, a.wesley, rec.ID, e); err != nil {
		t.Fatal(err)
	}
	if ds := a.despesasRec(t, rec.ID); ds["2026-12"].Status != "cancelada" || ds["2026-11"].Status != "pendente" {
		t.Errorf("fim antecipado: nov=%s dez=%s", ds["2026-11"].Status, ds["2026-12"].Status)
	}
}

func TestDesativarEExcluirRecorrencia(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	_, rec := a.aluguel(t)
	if err := a.s.AtivarRecorrencia(a.ctx, a.wesley, rec.ID, false); err != nil {
		t.Fatal(err)
	}
	a.rel.ir("2026-12-01")
	if n, _ := a.s.GerarRecorrencias(a.ctx, 0); n != 0 {
		t.Errorf("desativada gerou %d", n)
	}
	if err := a.s.AtivarRecorrencia(a.ctx, a.wesley, rec.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.despesasRec(t, rec.ID)["2027-01"]; !ok {
		t.Error("reativar deveria gerar jan/2027")
	}
	if err := a.s.ExcluirRecorrencia(a.ctx, a.wesley, rec.ID, true); err != nil {
		t.Fatal(err)
	}
	ds := a.despesasRec(t, rec.ID)
	if ds["2026-12"].Status != "cancelada" || ds["2027-01"].Status != "cancelada" || ds["2026-11"].Status != "pendente" {
		t.Errorf("excluir com cancelar_futuras: nov=%s dez=%s jan=%s", ds["2026-11"].Status, ds["2026-12"].Status, ds["2027-01"].Status)
	}
	l, _ := a.s.Recorrencias(a.ctx)
	if len(l.Itens) != 0 {
		t.Errorf("recorrência excluída ainda listada")
	}
}

func TestRecorrenciaReceitaAnualECartao(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	var catSal int64
	a.s.DB.QueryRow(`SELECT id FROM categorias WHERE nome='Salário' AND usuario_id=?`, a.marilia).Scan(&catSal)
	_, err := a.s.CriarRecorrencia(a.ctx, a.marilia, RecorrenciaEntrada{Alvo: "receita", Descricao: "13º", ValorCentavos: 900000,
		Frequencia: "anual", Dia: 20, Mes: 12, DataInicio: "2026-01-01", CategoriaID: catSal, UsuarioID: a.marilia, TipoRenda: "fixa"})
	if err != nil {
		t.Fatal(err)
	}
	rs, _ := a.s.Receitas(a.ctx, FiltroReceitas{})
	if len(rs) != 1 || rs[0].DataPrevista != "2026-12-20" || rs[0].Status != "prevista" {
		t.Errorf("anual: %+v", rs)
	}
	// categoria de receita de outra pessoa é recusada
	_, err = a.s.CriarRecorrencia(a.ctx, a.wesley, RecorrenciaEntrada{Alvo: "receita", Descricao: "x", ValorCentavos: 1, Dia: 1,
		DataInicio: "2026-11-01", CategoriaID: catSal, UsuarioID: a.wesley, TipoRenda: "fixa"})
	if codigo(err) != "CATEGORIA_INVALIDA" {
		t.Errorf("categoria de outra pessoa: %v", err)
	}

	cid := a.cartaoA(t) // fecha 5, vence 12
	e := RecorrenciaEntrada{Alvo: "compra_cartao", Descricao: "Streaming", ValorCentavos: 5590, Dia: 3, DataInicio: "2026-11-03",
		CategoriaID: a.categoria(t, "Assinaturas"), UsuarioID: a.wesley, CartaoID: &cid}
	rec, err := a.s.CriarRecorrencia(a.ctx, a.wesley, e)
	if err != nil || rec.Geradas != 2 {
		t.Fatalf("cartão: %+v %v", rec, err)
	}
	// 03/11 → fatura 2026-11 (anterior ao controle 2026-11? não: início = 2026-11); 03/12 → fatura 2026-12
	for _, c := range []string{"2026-11", "2026-12"} {
		if v := a.somaGastos(t, "cartao_id=? AND competencia=?", cid, c); v != 5590 {
			t.Errorf("fatura %s = %d", c, v)
		}
	}
	e.ValorCentavos, e.AplicarFuturas = 6290, true
	if _, err := a.s.AtualizarRecorrencia(a.ctx, a.wesley, rec.ID, e); err != nil {
		t.Fatal(err)
	}
	if v := a.somaGastos(t, "cartao_id=? AND competencia='2026-12'", cid); v != 6290 {
		t.Errorf("dez após aplicar_futuras = %d; quer 6290", v)
	}
	if v := a.somaGastos(t, "cartao_id=? AND competencia='2026-11'", cid); v != 5590 {
		t.Errorf("nov (passado) mudou: %d", v)
	}
	l, _ := a.s.Recorrencias(a.ctx)
	if l.DespesaMensalCentavos != 6290 || l.RendaMensalCentavos != 75000 {
		t.Errorf("resumo: despesa %d renda %d", l.DespesaMensalCentavos, l.RendaMensalCentavos)
	}
}
