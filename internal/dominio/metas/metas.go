// Package metas contém as regras puras de metas, reserva e orçamento (RN-MET, RN-ORC).
package metas

import (
	"financas/internal/datas"
	"financas/internal/dinheiro"
)

// Progresso em bp, limitado a 100% (RN-MET-01).
func Progresso(acumulado, alvo int64) int64 {
	if alvo <= 0 {
		return 0
	}
	return min(10000, max(0, dinheiro.MulRatio(acumulado, 10000, alvo)))
}

const (
	Atingida    = "atingida"
	NoPrazo     = "no_prazo"
	Atrasada    = "atrasada"
	SemPrazo    = "sem_prazo"
	SemPrevisao = "sem_previsao" // sem contribuição planejada
)

type Previsao struct {
	Situacao    string  `json:"situacao"`
	Meses       *int64  `json:"meses"`
	Competencia *string `json:"competencia"` // mês previsto de conclusão
}

// Prever aplica a RN-MET-03: meses = ⌈(alvo − acumulado)/C⌉ a partir do mês atual.
func Prever(alvo, acumulado, contribuicao int64, mesAtual datas.Competencia, prazo *datas.Data) Previsao {
	if acumulado >= alvo {
		return Previsao{Situacao: Atingida}
	}
	if contribuicao <= 0 {
		return Previsao{Situacao: SemPrevisao}
	}
	falta := alvo - acumulado
	meses := (falta + contribuicao - 1) / contribuicao
	c := mesAtual.AddMeses(int(meses)).String()
	p := Previsao{Meses: &meses, Competencia: &c, Situacao: SemPrazo}
	if prazo != nil {
		if c <= prazo.Competencia().String() {
			p.Situacao = NoPrazo
		} else {
			p.Situacao = Atrasada
		}
	}
	return p
}

// MesesCobertos em décimos: MulRatio(Reserva, 10, Essencial); nil se não há gasto essencial (RN-MET-04).
func MesesCobertos(reserva, essencialMedio int64) *int64 {
	if essencialMedio <= 0 {
		return nil
	}
	v := dinheiro.MulRatio(reserva, 10, essencialMedio)
	return &v
}

const (
	OrcamentoOK        = "ok"
	OrcamentoAtencao   = "atencao"
	OrcamentoEstourado = "estourado"
)

// UsoOrcamento devolve o uso em bp e o alerta (≥ 80% atenção, > 100% estourado).
func UsoOrcamento(planejado, executado int64) (*int64, string) {
	if planejado <= 0 {
		if executado > 0 {
			return nil, OrcamentoEstourado
		}
		return nil, OrcamentoOK
	}
	// O alerta compara os centavos exatos; o bp arredondado é só para exibir
	// (1.000,01 de 1.000,00 aparece como 100,00%, mas estourou).
	uso := dinheiro.MulRatio(executado, 10000, planejado)
	switch {
	case executado > planejado:
		return &uso, OrcamentoEstourado
	case executado*10 >= planejado*8:
		return &uso, OrcamentoAtencao
	}
	return &uso, OrcamentoOK
}
