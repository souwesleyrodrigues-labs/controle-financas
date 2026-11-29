// Package cartao contém as regras puras de cartão de crédito (RN-CAR).
// Sem SQL, sem HTTP, sem relógio global: "hoje" chega por parâmetro.
package cartao

import (
	"financas/internal/datas"
	"financas/internal/dinheiro"
)

type Ciclo struct {
	DiaFechamento int
	DiaVencimento int
}

// Vencimento da fatura de competência c (RN-CAR-02).
func (k Ciclo) Vencimento(c datas.Competencia) datas.Data {
	return datas.DiaClamp(c, k.DiaVencimento)
}

// Fechamento da fatura de competência c (RN-CAR-02).
func (k Ciclo) Fechamento(c datas.Competencia) datas.Data {
	if k.DiaFechamento < k.DiaVencimento {
		return datas.DiaClamp(c, k.DiaFechamento)
	}
	return datas.DiaClamp(c.AddMeses(-1), k.DiaFechamento)
}

// PrimeiraFatura de uma compra na data d (RN-CAR-03). Compra no dia do
// fechamento vai para a fatura seguinte.
func (k Ciclo) PrimeiraFatura(d datas.Data) datas.Competencia {
	c := d.Competencia()
	for i := 0; i < 3; i++ {
		if d.Antes(k.Fechamento(c)) {
			return c
		}
		c = c.AddMeses(1)
	}
	return c
}

// Parcelas calcula competência e valor de cada parcela (RN-CAR-05).
type Parcela struct {
	Numero      int
	Competencia datas.Competencia
	Valor       int64
}

func GerarParcelas(total int64, n int, primeira datas.Competencia, valorInformado int64) []Parcela {
	var valores []int64
	if valorInformado > 0 {
		valores = make([]int64, n)
		for i := range valores {
			valores[i] = valorInformado
		}
	} else {
		valores = dinheiro.Parcelar(total, n)
	}
	out := make([]Parcela, n)
	for i := 0; i < n; i++ {
		out[i] = Parcela{i + 1, primeira.AddMeses(i), valores[i]}
	}
	return out
}

type StatusFatura string

const (
	AnteriorAoControle StatusFatura = "anterior_ao_controle"
	Aberta             StatusFatura = "aberta"
	Paga               StatusFatura = "paga"
	Parcial            StatusFatura = "parcial"
	Fechada            StatusFatura = "fechada"
	Vencida            StatusFatura = "vencida"
)

type DadosFatura struct {
	Competencia    datas.Competencia
	InicioControle datas.Competencia
	Fechamento     datas.Data
	Vencimento     datas.Data
	Total, Pago    int64
}

// Status derivado, avaliado na ordem da RN-CAR-06.
func Status(f DadosFatura, hoje datas.Data) StatusFatura {
	switch {
	case f.Competencia.Comparar(f.InicioControle) < 0:
		return AnteriorAoControle
	case hoje.Antes(f.Fechamento):
		return Aberta
	case f.Pago >= f.Total:
		return Paga
	case hoje.Comparar(f.Vencimento) <= 0:
		if f.Pago > 0 {
			return Parcial
		}
		return Fechada
	default:
		return Vencida
	}
}

// SaldoDevedor e Credito (RN-CAR-07).
func SaldoDevedor(total, pago int64) int64 { return max(0, total-pago) }
func Credito(total, pago int64) int64      { return max(0, pago-total) }

// FaturaEditavel indica se uma fatura ainda aceita alteração de compras
// (RN-CAR-10): hoje < fechamento e nenhum pagamento.
func FaturaEditavel(fechamento datas.Data, pago int64, hoje datas.Data) bool {
	return hoje.Antes(fechamento) && pago == 0
}
