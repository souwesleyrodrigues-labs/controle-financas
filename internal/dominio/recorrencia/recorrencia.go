// Package recorrencia calcula as ocorrências de um modelo (RN-RCR-01).
// Regras puras: sem SQL e sem relógio global.
package recorrencia

import (
	"financas/internal/datas"
	"financas/internal/dinheiro"
)

type Modelo struct {
	Mensal bool // false = anual
	Dia    int  // 1..31, ajustado ao último dia do mês
	Mes    int  // 1..12, só no anual
	Inicio datas.Data
	Fim    *datas.Data
}

// Ocorrencia: Vaga é a competência que a ocorrência ocupa (imutável); Data é o dia calculado.
type Ocorrencia struct {
	Vaga datas.Competencia
	Data datas.Data
}

// Ocorrencias devolve as ocorrências válidas com vaga entre de e ate (inclusive).
func (m Modelo) Ocorrencias(de, ate datas.Competencia) []Ocorrencia {
	if ini := m.Inicio.Competencia(); de.Comparar(ini) < 0 {
		de = ini
	}
	if m.Fim != nil {
		if fim := m.Fim.Competencia(); ate.Comparar(fim) > 0 {
			ate = fim
		}
	}
	var out []Ocorrencia
	for c := de; c.Comparar(ate) <= 0; c = c.AddMeses(1) {
		if !m.Mensal && c.Mes != m.Mes {
			continue
		}
		d := datas.DiaClamp(c, m.Dia)
		if d.Antes(m.Inicio) || (m.Fim != nil && m.Fim.Antes(d)) {
			continue
		}
		out = append(out, Ocorrencia{c, d})
	}
	return out
}

// NaVaga devolve a ocorrência da vaga c, se o modelo atual ainda a prevê.
func (m Modelo) NaVaga(c datas.Competencia) (Ocorrencia, bool) {
	o := m.Ocorrencias(c, c)
	if len(o) == 0 {
		return Ocorrencia{}, false
	}
	return o[0], true
}

// Proxima: primeira ocorrência com data ≥ hoje (busca até 13 meses à frente).
func (m Modelo) Proxima(hoje datas.Data) (Ocorrencia, bool) {
	for _, o := range m.Ocorrencias(hoje.Competencia(), hoje.Competencia().AddMeses(13)) {
		if !o.Data.Antes(hoje) {
			return o, true
		}
	}
	return Ocorrencia{}, false
}

// CustoMensal equivalente: anual ÷ 12 (RN-REL, despesas recorrentes).
func CustoMensal(valor int64, mensal bool) int64 {
	if mensal {
		return valor
	}
	return dinheiro.MulRatio(valor, 1, 12)
}
