// Package relogio isola a leitura de "agora" (ADR-007, RN-GER-06).
package relogio

import (
	"time"
	_ "time/tzdata" // o Android não tem /usr/share/zoneinfo (ADR-004)

	"financas/internal/datas"
)

type Relogio interface {
	Agora() time.Time
	Hoje() datas.Data
}

type Real struct{ Fuso *time.Location }

func NovoReal(fuso string) (Real, error) {
	loc, err := time.LoadLocation(fuso)
	if err != nil {
		return Real{}, err
	}
	return Real{loc}, nil
}

func (r Real) Agora() time.Time { return time.Now() }
func (r Real) Hoje() datas.Data { return datas.DeTime(time.Now().In(r.Fuso)) }

// Fixo é usado nos testes.
type Fixo struct{ Dia datas.Data }

func (f Fixo) Agora() time.Time {
	return time.Date(f.Dia.Ano, time.Month(f.Dia.Mes), f.Dia.Dia, 15, 0, 0, 0, time.UTC)
}
func (f Fixo) Hoje() datas.Data { return f.Dia }

// Instante formata um instante em RFC3339 UTC.
func Instante(t time.Time) string { return t.UTC().Format(time.RFC3339) }
