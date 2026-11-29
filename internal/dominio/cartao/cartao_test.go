package cartao

import (
	"testing"

	"financas/internal/datas"
)

func d(s string) datas.Data {
	v, err := datas.ParseData(s)
	if err != nil {
		panic(err)
	}
	return v
}

func c(s string) datas.Competencia {
	v, err := datas.ParseCompetencia(s)
	if err != nil {
		panic(err)
	}
	return v
}

var cartaoA = Ciclo{DiaFechamento: 5, DiaVencimento: 12}
var cartaoB = Ciclo{DiaFechamento: 28, DiaVencimento: 5}

func TestPrimeiraFatura(t *testing.T) {
	casos := []struct {
		k    Ciclo
		data string
		quer string
	}{
		{cartaoA, "2026-11-03", "2026-11"},
		{cartaoA, "2026-11-05", "2026-12"}, // dia do fechamento → seguinte
		{cartaoA, "2026-11-10", "2026-12"},
		{cartaoB, "2026-11-28", "2027-01"},
		{cartaoB, "2026-11-27", "2026-12"},
	}
	for _, cs := range casos {
		if got := cs.k.PrimeiraFatura(d(cs.data)).String(); got != cs.quer {
			t.Errorf("PrimeiraFatura(%s) = %s; quer %s", cs.data, got, cs.quer)
		}
	}
}

func TestDatasFatura(t *testing.T) {
	if got := cartaoA.Vencimento(c("2026-12")).String(); got != "2026-12-12" {
		t.Errorf("vencimento = %s", got)
	}
	if got := cartaoB.Fechamento(c("2027-01")).String(); got != "2026-12-28" {
		t.Errorf("fechamento B = %s", got)
	}
	k := Ciclo{DiaFechamento: 31, DiaVencimento: 10}
	if got := k.Fechamento(c("2027-03")).String(); got != "2027-02-28" {
		t.Errorf("fechamento com clamp = %s", got)
	}
}

// Caso de teste 1: R$ 1.200,00 em 6x no cartão A, compra em 10/11/2026.
func TestCaso1Parcelamento(t *testing.T) {
	primeira := cartaoA.PrimeiraFatura(d("2026-11-10"))
	ps := GerarParcelas(120000, 6, primeira, 0)
	quer := []string{"2026-12", "2027-01", "2027-02", "2027-03", "2027-04", "2027-05"}
	for i, p := range ps {
		if p.Competencia.String() != quer[i] || p.Valor != 20000 || p.Numero != i+1 {
			t.Errorf("parcela %d = %+v", i+1, p)
		}
	}
}

// Casos 4 e 5: fatura 2026-12 total 2.000,00.
func TestStatusFatura(t *testing.T) {
	f := DadosFatura{
		Competencia: c("2026-12"), InicioControle: c("2026-11"),
		Fechamento: d("2026-12-05"), Vencimento: d("2026-12-12"), Total: 200000,
	}
	if s := Status(f, d("2026-12-01")); s != Aberta {
		t.Errorf("antes do fechamento: %s", s)
	}
	if s := Status(f, d("2026-12-06")); s != Fechada {
		t.Errorf("fechada: %s", s)
	}
	f.Pago = 150000
	if s := Status(f, d("2026-12-10")); s != Parcial {
		t.Errorf("parcial: %s", s)
	}
	if s := Status(f, d("2026-12-13")); s != Vencida {
		t.Errorf("vencida: %s", s)
	}
	if SaldoDevedor(f.Total, f.Pago) != 50000 {
		t.Errorf("saldo devedor errado")
	}
	f.Pago = 200000
	if s := Status(f, d("2026-12-13")); s != Paga {
		t.Errorf("paga: %s", s)
	}
	f.Competencia = c("2026-10")
	if s := Status(f, d("2026-12-13")); s != AnteriorAoControle {
		t.Errorf("anterior: %s", s)
	}
}
