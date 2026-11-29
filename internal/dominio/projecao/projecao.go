// Package projecao contém as fórmulas puras das projeções (RN-PRJ).
// Mudar qualquer fórmula exige incrementar VersaoAlgoritmo (RN-PRJ-06).
package projecao

import "financas/internal/dinheiro"

const VersaoAlgoritmo = 1

type Cenario string

const (
	Conservador Cenario = "conservador"
	Base        Cenario = "base"
	Otimista    Cenario = "otimista"
)

var Cenarios = []Cenario{Conservador, Base, Otimista}

const (
	AvisoHistoricoInsuficiente = "HISTORICO_INSUFICIENTE"
	AvisoHistoricoCurto        = "HISTORICO_CURTO" // menos de 3 meses fechados na janela
)

// Hist resume a série mensal de variáveis recebidas por uma pessoa (RN-PRJ-02).
type Hist struct {
	Min int64 `json:"min_centavos"`
	Med int64 `json:"media_centavos"`
	Max int64 `json:"max_centavos"`
}

func Resumir(serie []int64) Hist {
	if len(serie) == 0 {
		return Hist{}
	}
	h := Hist{Min: serie[0], Max: serie[0]}
	var soma int64
	for _, v := range serie {
		soma += v
		h.Min = min(h.Min, v)
		h.Max = max(h.Max, v)
	}
	h.Med = dinheiro.MediaInteira(soma, int64(len(serie)))
	return h
}

// ReceitaVariavel aplica a tabela da RN-PRJ-02. Devolve a parte prevista
// (vinda de Vreg) e a parte estimada (vinda do histórico).
func ReceitaVariavel(c Cenario, vreg int64, h Hist) (previsto, estimado int64) {
	if vreg > 0 {
		switch c {
		case Conservador:
			return dinheiro.MulRatio(vreg, 8, 10), 0
		case Otimista:
			if h.Med > vreg {
				return vreg, h.Med - vreg
			}
		}
		return vreg, 0
	}
	switch c {
	case Conservador:
		return 0, h.Min
	case Otimista:
		return 0, h.Max
	}
	return 0, h.Med
}

// GCenario: média de gastos ajustada ao cenário (RN-PRJ-03).
func GCenario(c Cenario, g int64) int64 {
	switch c {
	case Conservador:
		return dinheiro.MulRatio(g, 11, 10)
	case Otimista:
		return dinheiro.MulRatio(g, 9, 10)
	}
	return g
}

// Estimado = max(0, G_s − Comprometido): o já comprometido "consome" a média.
func Estimado(gs, comprometido int64) int64 { return max(0, gs-comprometido) }

// VariavelPrevista30d: no fluxo de 30 dias o conservador aplica 8/10 (RN-PRJ-05).
func VariavelPrevista30d(c Cenario, v int64) int64 {
	if c == Conservador {
		return dinheiro.MulRatio(v, 8, 10)
	}
	return v
}

// EstimadoRestante do mês atual, proporcional aos dias que faltam (RN-PRJ-04).
func EstimadoRestante(estimado int64, diasRestantes, diasMes int) int64 {
	return dinheiro.MulRatio(estimado, int64(diasRestantes), int64(diasMes))
}
