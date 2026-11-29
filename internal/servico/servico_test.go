package servico

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"financas/internal/datas"
	"financas/internal/db"
)

// relogioMutavel permite avançar o "hoje" dentro de um teste.
type relogioMutavel struct{ d datas.Data }

func (r *relogioMutavel) Hoje() datas.Data { return r.d }
func (r *relogioMutavel) Agora() time.Time {
	return time.Date(r.d.Ano, time.Month(r.d.Mes), r.d.Dia, 15, 0, 0, 0, time.UTC)
}
func (r *relogioMutavel) ir(s string) { r.d = dt(s) }

func dt(s string) datas.Data {
	d, err := datas.ParseData(s)
	if err != nil {
		panic(err)
	}
	return d
}

type ambiente struct {
	s       *Servico
	rel     *relogioMutavel
	ctx     context.Context
	wesley  int64
	marilia int64
	contaW  int64
	contaM  int64
}

func novoAmbiente(t *testing.T, hoje string) *ambiente {
	t.Helper()
	d, err := db.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()
	if err := db.Migrar(ctx, d, ""); err != nil {
		t.Fatal(err)
	}
	rel := &relogioMutavel{dt("2026-11-01")}
	s := Novo(d, rel)
	if err := s.Inicializar(ctx, DadosInit{NomeFamilia: "Teste", LoginWesley: "wesley", SenhaWesley: "senha-wesley-123",
		LoginMarilia: "marilia", SenhaMarilia: "senha-marilia-123"}); err != nil {
		t.Fatal(err)
	}
	a := &ambiente{s: s, rel: rel, ctx: ctx}
	d.QueryRow(`SELECT id, conta_padrao_id FROM usuarios WHERE login='wesley'`).Scan(&a.wesley, &a.contaW)
	d.QueryRow(`SELECT id, conta_padrao_id FROM usuarios WHERE login='marilia'`).Scan(&a.marilia, &a.contaM)
	rel.ir(hoje)
	return a
}

func (a *ambiente) categoria(t *testing.T, nome string) int64 {
	id, err := categoriaPorNome(a.ctx, a.s.DB, "despesa", nome)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (a *ambiente) cartaoA(t *testing.T) int64 {
	id, err := a.s.CriarCartao(a.ctx, a.wesley, CartaoEntrada{Nome: "Cartão A", Instituicao: "Banco", TitularUsuarioID: a.wesley,
		LimiteCentavos: 1000000, DiaFechamento: 5, DiaVencimento: 12, CompetenciaInicioControle: "2026-11"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (a *ambiente) somaGastos(t *testing.T, where string, args ...any) int64 {
	var v int64
	if err := a.s.DB.QueryRow(`SELECT COALESCE(SUM(valor_centavos),0) FROM v_gastos WHERE `+where, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func codigo(err error) string {
	var e *Erro
	if errors.As(err, &e) {
		return e.Codigo
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// Caso de teste 1 (RN-CAR-05).
func TestCaso1CompraParcelada(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	cid := a.cartaoA(t)
	out, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "TV", ValorTotalCentavos: 120000,
		NumParcelas: 6, DataCompra: "2026-11-10", CategoriaID: a.categoria(t, "Lazer")})
	if err != nil {
		t.Fatal(err)
	}
	if out.CompetenciaPrimeiraFatura != "2026-12" || out.Parcelas != 6 {
		t.Fatalf("compra = %+v", out)
	}
	for _, c := range []string{"2026-12", "2027-01", "2027-02", "2027-03", "2027-04", "2027-05"} {
		if v := a.somaGastos(t, "competencia=?", c); v != 20000 {
			t.Errorf("competência %s = %d; quer 20000", c, v)
		}
	}
	det, _ := a.s.CartaoDetalhe(a.ctx, cid)
	if det.ComprometidoCentavos != 120000 || det.LimiteDisponivelCentavos != 880000 {
		t.Errorf("comprometido=%d disponível=%d", det.ComprometidoCentavos, det.LimiteDisponivelCentavos)
	}
	if len(det.Parcelamentos) != 1 || det.Parcelamentos[0].ParcelasRestantes != 6 {
		t.Errorf("parcelamentos = %+v", det.Parcelamentos)
	}
}

// Casos 4 e 5 (RN-CAR-06/08): pagamento integral e parcial sem dupla contagem.
func TestCasos4e5PagamentoFatura(t *testing.T) {
	a := novoAmbiente(t, "2026-11-10")
	cid := a.cartaoA(t)
	if _, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "Mercado", ValorTotalCentavos: 200000,
		DataCompra: "2026-11-10", CategoriaID: a.categoria(t, "Supermercado")}); err != nil {
		t.Fatal(err)
	}
	a.rel.ir("2026-12-08")
	f, err := a.s.FaturaDetalhe(a.ctx, cid, "2026-12")
	if err != nil || f.ID == nil {
		t.Fatal(err)
	}
	if f.Status != "fechada" || f.TotalCentavos != 200000 {
		t.Fatalf("fatura = %+v", f.Fatura)
	}
	if _, err := a.s.PagarFatura(a.ctx, a.wesley, PagamentoEntrada{FaturaID: *f.ID, ContaID: a.contaW, ValorCentavos: 150000, DataPagamento: "2026-12-08"}); err != nil {
		t.Fatal(err)
	}
	f, _ = a.s.FaturaDetalhe(a.ctx, cid, "2026-12")
	if f.Status != "parcial" || f.SaldoDevedorCentavos != 50000 {
		t.Errorf("após parcial: %s %d", f.Status, f.SaldoDevedorCentavos)
	}
	a.rel.ir("2026-12-13")
	f, _ = a.s.FaturaDetalhe(a.ctx, cid, "2026-12")
	if f.Status != "vencida" {
		t.Errorf("após vencimento: %s", f.Status)
	}
	// encargo de 45,00 na fatura 2027-01
	if _, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Tipo: "encargo", Descricao: "Juros", ValorTotalCentavos: 4500,
		DataCompra: "2026-12-13", CompetenciaPrimeiraFatura: "2027-01"}); err != nil {
		t.Fatal(err)
	}
	p, err := a.s.PagarFatura(a.ctx, a.wesley, PagamentoEntrada{FaturaID: *f.ID, ContaID: a.contaW, ValorCentavos: 50000, DataPagamento: "2026-12-13"})
	if err != nil || len(p.Avisos) != 0 {
		t.Fatal(err, p.Avisos)
	}
	f, _ = a.s.FaturaDetalhe(a.ctx, cid, "2026-12")
	if f.Status != "paga" {
		t.Errorf("após quitar: %s", f.Status)
	}
	dsh, err := a.s.Dashboard(a.ctx, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if dsh.DespesasTotaisCentavos != 200000 || dsh.DespesasRealizadasCentavos != 200000 {
		t.Errorf("despesas dez = %d (realizadas %d); quer 200000", dsh.DespesasTotaisCentavos, dsh.DespesasRealizadasCentavos)
	}
	if total := a.somaGastos(t, "competencia IN ('2026-12','2027-01')"); total != 204500 {
		t.Errorf("gastos totais = %d; quer 204500", total)
	}
	// Pagamento de fatura sai do caixa, mas não é gasto.
	cs, _ := a.s.Contas(a.ctx)
	for _, c := range cs {
		if c.ID == a.contaW && c.SaldoAtualCentavos != -200000 {
			t.Errorf("saldo conta Wesley = %d; quer -200000", c.SaldoAtualCentavos)
		}
	}
	// Pagamento excedente gera aviso, não bloqueia.
	p, err = a.s.PagarFatura(a.ctx, a.wesley, PagamentoEntrada{FaturaID: *f.ID, ContaID: a.contaW, ValorCentavos: 100, DataPagamento: "2026-12-13"})
	if err != nil || len(p.Avisos) != 1 || p.Avisos[0] != "PAGAMENTO_EXCEDENTE" {
		t.Errorf("excedente: %v %v", err, p.Avisos)
	}
}

// Caso de teste 6 (RN-TRF-01): transferência não altera renda, despesa nem saldo disponível.
func TestCaso6Transferencia(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	antes, _ := a.s.Dashboard(a.ctx, "")
	if _, err := a.s.CriarTransferencia(a.ctx, a.wesley, TransferenciaEntrada{ContaOrigemID: a.contaW, ContaDestinoID: a.contaM,
		ValorCentavos: 100000, Data: "2026-11-17"}); err != nil {
		t.Fatal(err)
	}
	depois, _ := a.s.Dashboard(a.ctx, "")
	if antes.RendaTotalCentavos != depois.RendaTotalCentavos || antes.DespesasTotaisCentavos != depois.DespesasTotaisCentavos ||
		antes.SaldoDisponivelCentavos != depois.SaldoDisponivelCentavos {
		t.Errorf("transferência alterou indicadores: %+v → %+v", antes, depois)
	}
	cs, _ := a.s.Contas(a.ctx)
	for _, c := range cs {
		if c.ID == a.contaW && c.SaldoAtualCentavos != -100000 || c.ID == a.contaM && c.SaldoAtualCentavos != 100000 {
			t.Errorf("conta %s = %d", c.Nome, c.SaldoAtualCentavos)
		}
	}
	_, err := a.s.CriarTransferencia(a.ctx, a.wesley, TransferenciaEntrada{ContaOrigemID: a.contaW, ContaDestinoID: a.contaW, ValorCentavos: 1, Data: "2026-11-17"})
	if codigo(err) != "VALIDACAO" {
		t.Errorf("mesma conta: %v", err)
	}
}

// Caso de teste 12 (RN-CAR-11): estorno com fatura de jan fechada e fev aberta.
func TestCaso12Estorno(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	cid := a.cartaoA(t)
	out, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "Sofá", ValorTotalCentavos: 120000,
		NumParcelas: 6, DataCompra: "2026-11-10", CategoriaID: a.categoria(t, "Moradia")})
	if err != nil {
		t.Fatal(err)
	}
	a.rel.ir("2027-01-15")
	if _, err := a.s.ExcluirCompra(a.ctx, a.wesley, out.ID); codigo(err) != "COMPRA_FATURA_FECHADA" {
		t.Errorf("excluir compra travada: %v", err)
	}
	res, err := a.s.EstornarCompra(a.ctx, a.wesley, out.ID, EstornoEntrada{Data: "2027-01-15"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ParcelasCanceladas != 4 || res.ValorCentavos != 40000 || res.Competencia != "2027-02" {
		t.Errorf("estorno = %+v", res)
	}
	if v := a.somaGastos(t, "cartao_id=?", cid); v != 0 {
		t.Errorf("efeito líquido = %d; quer 0", v)
	}
	if v := a.somaGastos(t, "competencia='2027-02'"); v != -40000 {
		t.Errorf("fev = %d; quer -40000", v)
	}
	if _, err := a.s.EstornarCompra(a.ctx, a.wesley, out.ID, EstornoEntrada{Data: "2027-01-16"}); codigo(err) != "ESTORNO_JA_REALIZADO" {
		t.Errorf("estorno duplo: %v", err)
	}
}

func TestExcluirCompraEmFaturaAberta(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	cid := a.cartaoA(t)
	out, _ := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "Erro", ValorTotalCentavos: 100000,
		NumParcelas: 3, DataCompra: "2026-11-17", CategoriaID: a.categoria(t, "Lazer")})
	n, err := a.s.ExcluirCompra(a.ctx, a.wesley, out.ID)
	if err != nil || n != 3 {
		t.Fatalf("excluir: %d %v", n, err)
	}
	if v := a.somaGastos(t, "cartao_id=?", cid); v != 0 {
		t.Errorf("gastos após exclusão = %d", v)
	}
}

// RN-DES-01, RN-DES-05 e RN-REC.
func TestDespesasEReceitas(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	cat := a.categoria(t, "Educação")
	base := DespesaEntrada{Descricao: "Curso", ValorCentavos: 100000, CategoriaID: cat, TipoDespesa: "eventual",
		PagoPorUsuarioID: a.wesley, Natureza: "compartilhada", DataVencimento: "2027-01-31"}
	e := base
	e.FormaPagamento = "cartao_credito"
	if _, err := a.s.CriarDespesa(a.ctx, a.wesley, e); codigo(err) != "DESPESA_FORMA_CARTAO" {
		t.Errorf("forma cartão: %v", err)
	}
	e = base
	e.FormaPagamento, e.NumParcelas = "boleto", 3
	ids, err := a.s.CriarDespesa(a.ctx, a.wesley, e)
	if err != nil || len(ids) != 3 {
		t.Fatal(err)
	}
	ds, _ := a.s.Despesas(a.ctx, FiltroDespesas{})
	venc := map[string]int64{}
	for _, d := range ds {
		venc[*d.DataVencimento] = d.ValorCentavos
	}
	if venc["2027-01-31"] != 33334 || venc["2027-02-28"] != 33333 || venc["2027-03-31"] != 33333 {
		t.Errorf("carnê = %v", venc)
	}
	e = base
	e.FormaPagamento, e.Natureza = "pix", "individual"
	if _, err := a.s.CriarDespesa(a.ctx, a.wesley, e); codigo(err) != "VALIDACAO" {
		t.Errorf("individual sem beneficiário: %v", err)
	}

	var catPlantao int64
	a.s.DB.QueryRow(`SELECT id FROM categorias WHERE nome='Plantões médicos'`).Scan(&catPlantao)
	if _, err := a.s.CriarReceita(a.ctx, a.wesley, ReceitaEntrada{Descricao: "Plantão", ValorLiquidoCentavos: 180000,
		UsuarioID: a.wesley, CategoriaID: catPlantao, TipoRenda: "variavel", DataPrevista: "2026-12-10"}); codigo(err) != "CATEGORIA_INVALIDA" {
		t.Errorf("categoria de outro usuário: %v", err)
	}
	id, err := a.s.CriarReceita(a.ctx, a.marilia, ReceitaEntrada{Descricao: "Plantão", ValorLiquidoCentavos: 180000,
		UsuarioID: a.marilia, CategoriaID: catPlantao, TipoRenda: "variavel", DataPrevista: "2026-12-10"})
	if err != nil {
		t.Fatal(err)
	}
	a.rel.ir("2026-12-12")
	rs, _ := a.s.Receitas(a.ctx, FiltroReceitas{Competencia: "2026-12"})
	if len(rs) != 1 || rs[0].StatusExibido != "atrasada" {
		t.Errorf("receita atrasada: %+v", rs)
	}
	dsh, _ := a.s.Dashboard(a.ctx, "2026-12")
	if dsh.RendaRecebidaCentavos != 0 || len(dsh.ReceitasAtrasadas) != 1 {
		t.Errorf("dashboard: recebida=%d atrasadas=%d", dsh.RendaRecebidaCentavos, len(dsh.ReceitasAtrasadas))
	}
	if err := a.s.ReceberReceita(a.ctx, a.marilia, id, ReceberEntrada{DataRecebimento: "2027-01-02", ContaID: a.contaM}); err != nil {
		t.Fatal(err)
	}
	rs, _ = a.s.Receitas(a.ctx, FiltroReceitas{Competencia: "2027-01"})
	if len(rs) != 1 || rs[0].Status != "recebida" {
		t.Errorf("competência derivada do recebimento (RN-REC-03): %+v", rs)
	}
}

func TestLogin(t *testing.T) {
	a := novoAmbiente(t, "2026-11-17")
	tok, u, err := a.s.Login(a.ctx, "WESLEY", "senha-wesley-123")
	if err != nil || u.ID != a.wesley {
		t.Fatal(err)
	}
	if se, err := a.s.ValidarSessao(a.ctx, tok); err != nil || se.Usuario.ID != a.wesley {
		t.Errorf("sessão: %v", err)
	}
	for i := 0; i < 5; i++ {
		a.s.Login(a.ctx, "marilia", "errada")
	}
	if _, _, err := a.s.Login(a.ctx, "marilia", "senha-marilia-123"); codigo(err) != "LOGIN_BLOQUEADO" {
		t.Errorf("bloqueio: %v", err)
	}
}
