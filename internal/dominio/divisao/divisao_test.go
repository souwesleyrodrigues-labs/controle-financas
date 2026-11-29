package divisao

import "testing"

const W, M = int64(1), int64(2)

var us = []int64{W, M}

func vazio() Mes {
	return Mes{RendaMes: map[int64]int64{}, RendaMedia3m: map[int64]int64{}, Pago: map[int64]int64{},
		IndivPago: map[int64]int64{}, IndivRecebido: map[int64]int64{}, Acertos: map[int64]int64{}}
}

func saldos(r Resultado) map[int64]int64 {
	out := map[int64]int64{}
	for _, p := range r.Pessoas {
		out[p.UsuarioID] = p.SaldoCentavos
	}
	return out
}

// Caso de teste 7.
func TestCaso7(t *testing.T) {
	m := vazio()
	m.RendaMes[M], m.RendaMes[W] = 600000, 400000
	m.D, m.DPago = 500000, 500000
	m.Pago[M], m.Pago[W] = 450000, 50000
	cfg := Config{Modelo: Proporcional, BaseRenda: BaseMes}
	r := Calcular(cfg, us, m)
	if r.Pessoas[0].PesoBP != 4000 || r.Pessoas[1].PesoBP != 6000 {
		t.Fatalf("pesos = %d/%d", r.Pessoas[0].PesoBP, r.Pessoas[1].PesoBP)
	}
	if r.Pessoas[0].CotaCentavos != 200000 || r.Pessoas[1].CotaCentavos != 300000 {
		t.Errorf("cotas = %d/%d", r.Pessoas[0].CotaCentavos, r.Pessoas[1].CotaCentavos)
	}
	s := saldos(r)
	if s[M] != 150000 || s[W] != -150000 {
		t.Errorf("saldos = %v", s)
	}
	if sg := Sugerir(s, us); sg == nil || sg.DeUsuarioID != W || sg.ParaUsuarioID != M || sg.ValorCentavos != 150000 {
		t.Errorf("sugestão = %+v", sg)
	}
	// acerto registrado: W → M 1.500
	m.Acertos[W], m.Acertos[M] = 150000, -150000
	s = saldos(Calcular(cfg, us, m))
	if s[W] != 0 || s[M] != 0 {
		t.Errorf("após acerto = %v", s)
	}
	if Sugerir(s, us) != nil {
		t.Error("não deveria sugerir acerto")
	}
}

func TestArredondamentoIgualitaria(t *testing.T) {
	m := vazio()
	m.D, m.DPago = 10001, 10001
	m.Pago[M] = 10001
	r := Calcular(Config{Modelo: Igualitaria}, us, m)
	if r.Pessoas[0].CotaCentavos != 5001 || r.Pessoas[1].CotaCentavos != 5000 {
		t.Errorf("cotas = %d/%d", r.Pessoas[0].CotaCentavos, r.Pessoas[1].CotaCentavos)
	}
	s := saldos(r)
	if s[W]+s[M] != 0 {
		t.Errorf("invariante quebrada: %v", s)
	}
}

func TestRendaZeroEMedia(t *testing.T) {
	m := vazio()
	r := Calcular(Config{Modelo: Proporcional, BaseRenda: BaseMedia3m}, us, m)
	if len(r.Avisos) != 1 || r.Avisos[0] != AvisoRendaZero || r.Pessoas[0].PesoBP != 5000 {
		t.Errorf("renda zero: %+v", r)
	}
	// media_3m vazia cai para o mês
	m.RendaMes[W], m.RendaMes[M] = 100, 300
	r = Calcular(Config{Modelo: Proporcional, BaseRenda: BaseMedia3m}, us, m)
	if r.BaseUsada != BaseMes || r.Pessoas[0].PesoBP != 2500 {
		t.Errorf("fallback para mês: %+v", r)
	}
	m.RendaMedia3m[W], m.RendaMedia3m[M] = 1, 1
	if r = Calcular(Config{Modelo: Proporcional, BaseRenda: BaseMedia3m}, us, m); r.BaseUsada != BaseMedia3m || r.Pessoas[0].PesoBP != 5000 {
		t.Errorf("média 3m: %+v", r)
	}
}

func TestIndividualEPersonalizada(t *testing.T) {
	m := vazio()
	// Wesley pagou R$ 200 de algo individual da Marília
	m.IndivPago[W], m.IndivRecebido[M] = 20000, 20000
	cfg := Config{Modelo: Personalizada, Personalizados: map[int64]int64{W: 3000, M: 7000}}
	r := Calcular(cfg, us, m)
	s := saldos(r)
	if s[W] != 20000 || s[M] != -20000 || r.Pessoas[1].PesoBP != 7000 {
		t.Errorf("individual/personalizada: %v %+v", s, r.Pessoas)
	}
	r = Calcular(Config{Modelo: Personalizada, Personalizados: map[int64]int64{}}, us, m)
	if len(r.Avisos) != 1 || r.Pessoas[0].PesoBP != 5000 {
		t.Errorf("personalizada vazia: %+v", r)
	}
}
