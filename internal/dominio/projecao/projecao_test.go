package projecao

import "testing"

// Caso de teste 11, competência 2027-01.
func TestCaso11(t *testing.T) {
	const fixas, recorrentes, comprometido, g = 1600000, 800000, 150000, 400000
	marilia := Hist{Med: 250000}
	wesley := Resumir([]int64{0, 150000, 0, 200000, 50000, 0})
	if wesley != (Hist{Min: 0, Med: 66667, Max: 200000}) {
		t.Fatalf("hist Wesley = %+v", wesley)
	}
	quer := map[Cenario]struct{ receitas, estimado, despesas, resultado int64 }{
		Conservador: {1840000, 290000, 1240000, 600000},
		Base:        {1966667, 250000, 1200000, 766667},
		Otimista:    {2100000, 210000, 1160000, 940000},
	}
	for _, c := range Cenarios {
		pm, em := ReceitaVariavel(c, 300000, marilia)
		pw, ew := ReceitaVariavel(c, 0, wesley)
		receitas := fixas + pm + em + pw + ew
		est := Estimado(GCenario(c, g), comprometido)
		despesas := recorrentes + comprometido + est
		q := quer[c]
		if receitas != q.receitas || est != q.estimado || despesas != q.despesas || receitas-despesas != q.resultado {
			t.Errorf("%s: receitas=%d estimado=%d despesas=%d resultado=%d; quer %+v", c, receitas, est, despesas, receitas-despesas, q)
		}
		if pw != 0 || (c == Base && em != 0) {
			t.Errorf("%s: classes erradas (pw=%d em=%d)", c, pw, em)
		}
	}
}

func TestClassesOtimista(t *testing.T) {
	// Hmed acima do Vreg: o excedente é estimado, não previsto
	p, e := ReceitaVariavel(Otimista, 100000, Hist{Med: 180000})
	if p != 100000 || e != 80000 {
		t.Errorf("otimista: previsto=%d estimado=%d", p, e)
	}
	if Estimado(100, 500) != 0 {
		t.Error("estimado não pode ser negativo")
	}
	if EstimadoRestante(310000, 10, 31) != 100000 {
		t.Error("estimado restante proporcional")
	}
	if VariavelPrevista30d(Conservador, 1001) != 801 || VariavelPrevista30d(Base, 1001) != 1001 {
		t.Error("30 dias conservador")
	}
}
