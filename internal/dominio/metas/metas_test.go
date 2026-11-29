package metas

import (
	"testing"

	"financas/internal/datas"
)

func TestProgressoEReserva(t *testing.T) {
	if Progresso(2500, 10000) != 2500 || Progresso(15000, 10000) != 10000 || Progresso(1, 3) != 3333 {
		t.Error("progresso")
	}
	// exemplo do roteiro: 30.000 de reserva, 6.000 de essencial médio → 5,0 meses
	if m := MesesCobertos(3000000, 600000); m == nil || *m != 50 {
		t.Errorf("meses cobertos = %v", m)
	}
	if MesesCobertos(100, 0) != nil {
		t.Error("essencial zero deveria ser nil")
	}
}

func TestPrever(t *testing.T) {
	nov, _ := datas.ParseCompetencia("2026-11")
	prazo, _ := datas.ParseData("2027-06-30")
	// faltam 10.000 a 1.500/mês → ⌈6,67⌉ = 7 meses → jun/2027
	p := Prever(2000000, 1000000, 150000, nov, &prazo)
	if *p.Meses != 7 || *p.Competencia != "2027-06" || p.Situacao != NoPrazo {
		t.Errorf("previsão = %+v %v %v", p, *p.Meses, *p.Competencia)
	}
	cedo, _ := datas.ParseData("2027-03-31")
	if p := Prever(2000000, 1000000, 150000, nov, &cedo); p.Situacao != Atrasada {
		t.Errorf("deveria estar atrasada: %s", p.Situacao)
	}
	if Prever(100, 100, 0, nov, nil).Situacao != Atingida || Prever(100, 0, 0, nov, nil).Situacao != SemPrevisao {
		t.Error("atingida / sem previsão")
	}
}

func TestUsoOrcamento(t *testing.T) {
	casos := []struct {
		plan, exec int64
		alerta     string
	}{{100000, 79999, OrcamentoOK}, {100000, 80000, OrcamentoAtencao}, {100000, 100000, OrcamentoAtencao},
		{100000, 100001, OrcamentoEstourado}, {0, 1, OrcamentoEstourado}, {0, 0, OrcamentoOK}}
	for _, c := range casos {
		if _, a := UsoOrcamento(c.plan, c.exec); a != c.alerta {
			t.Errorf("UsoOrcamento(%d, %d) = %s; quer %s", c.plan, c.exec, a, c.alerta)
		}
	}
}
