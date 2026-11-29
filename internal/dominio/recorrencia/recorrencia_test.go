package recorrencia

import (
	"strings"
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

func lista(os []Ocorrencia) string {
	var p []string
	for _, o := range os {
		p = append(p, o.Vaga.String()+"="+o.Data.String())
	}
	return strings.Join(p, " ")
}

// Caso de teste 10: aluguel todo dia 10, início em 10/11/2026.
func TestCaso10Mensal(t *testing.T) {
	m := Modelo{Mensal: true, Dia: 10, Inicio: d("2026-11-10")}
	got := lista(m.Ocorrencias(c("2026-01"), c("2026-12")))
	if got != "2026-11=2026-11-10 2026-12=2026-12-10" {
		t.Errorf("ocorrências = %s", got)
	}
	if p, _ := m.Proxima(d("2026-11-17")); p.Data.String() != "2026-12-10" {
		t.Errorf("próxima = %s", p.Data)
	}
}

func TestDia31EFevereiro(t *testing.T) {
	m := Modelo{Mensal: true, Dia: 31, Inicio: d("2027-01-01")}
	got := lista(m.Ocorrencias(c("2027-01"), c("2027-03")))
	if got != "2027-01=2027-01-31 2027-02=2027-02-28 2027-03=2027-03-31" {
		t.Errorf("ocorrências = %s", got)
	}
}

func TestInicioNoMeioDoMesEFim(t *testing.T) {
	fim := d("2027-02-09")
	m := Modelo{Mensal: true, Dia: 10, Inicio: d("2026-11-15"), Fim: &fim}
	// nov: 10/11 é antes do início; fev: 10/02 é depois do fim
	if got := lista(m.Ocorrencias(c("2026-11"), c("2027-06"))); got != "2026-12=2026-12-10 2027-01=2027-01-10" {
		t.Errorf("ocorrências = %s", got)
	}
}

func TestAnual(t *testing.T) {
	m := Modelo{Mensal: false, Dia: 15, Mes: 3, Inicio: d("2026-01-01")}
	if got := lista(m.Ocorrencias(c("2026-01"), c("2027-12"))); got != "2026-03=2026-03-15 2027-03=2027-03-15" {
		t.Errorf("ocorrências = %s", got)
	}
	if _, ok := m.NaVaga(c("2026-04")); ok {
		t.Error("abril não deveria ter ocorrência")
	}
	if p, _ := m.Proxima(d("2026-03-16")); p.Data.String() != "2027-03-15" {
		t.Errorf("próxima anual = %s", p.Data)
	}
	if CustoMensal(120000, false) != 10000 || CustoMensal(100, false) != 8 {
		t.Error("custo mensal anual")
	}
}
