// Package datas implementa datas civis (sem fuso) e competências (ADR-007).
package datas

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var ErrFormato = errors.New("data inválida")

// Data é uma data civil AAAA-MM-DD.
type Data struct{ Ano, Mes, Dia int }

// Competencia é um mês AAAA-MM.
type Competencia struct{ Ano, Mes int }

func UltimoDia(ano, mes int) int {
	return time.Date(ano, time.Month(mes)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// DiaClamp = min(dia, último dia do mês).
func DiaClamp(c Competencia, dia int) Data {
	u := UltimoDia(c.Ano, c.Mes)
	if dia > u {
		dia = u
	}
	return Data{c.Ano, c.Mes, dia}
}

func ParseData(s string) (Data, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Data{}, ErrFormato
	}
	return Data{t.Year(), int(t.Month()), t.Day()}, nil
}

func ParseCompetencia(s string) (Competencia, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return Competencia{}, ErrFormato
	}
	return Competencia{t.Year(), int(t.Month())}, nil
}

func DeTime(t time.Time) Data { return Data{t.Year(), int(t.Month()), t.Day()} }

func (d Data) String() string           { return fmt.Sprintf("%04d-%02d-%02d", d.Ano, d.Mes, d.Dia) }
func (d Data) Competencia() Competencia { return Competencia{d.Ano, d.Mes} }
func (d Data) IsZero() bool             { return d.Ano == 0 }
func (d Data) time() time.Time {
	return time.Date(d.Ano, time.Month(d.Mes), d.Dia, 12, 0, 0, 0, time.UTC)
}
func (d Data) AddDias(n int) Data { return DeTime(d.time().AddDate(0, 0, n)) }
func (d Data) Antes(o Data) bool  { return d.Comparar(o) < 0 }
func (d Data) DiasAte(o Data) int { return int(o.time().Sub(d.time()).Hours() / 24) }
func (d Data) Comparar(o Data) int {
	switch {
	case d.Ano != o.Ano:
		return cmp(d.Ano, o.Ano)
	case d.Mes != o.Mes:
		return cmp(d.Mes, o.Mes)
	default:
		return cmp(d.Dia, o.Dia)
	}
}

// AddMeses soma meses mantendo o dia original, ajustado ao último dia do mês.
func (d Data) AddMeses(n int) Data { return DiaClamp(d.Competencia().AddMeses(n), d.Dia) }

func (c Competencia) String() string { return fmt.Sprintf("%04d-%02d", c.Ano, c.Mes) }
func (c Competencia) AddMeses(n int) Competencia {
	t := time.Date(c.Ano, time.Month(c.Mes)+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	return Competencia{t.Year(), int(t.Month())}
}
func (c Competencia) Comparar(o Competencia) int {
	if c.Ano != o.Ano {
		return cmp(c.Ano, o.Ano)
	}
	return cmp(c.Mes, o.Mes)
}
func (c Competencia) PrimeiroDia() Data { return Data{c.Ano, c.Mes, 1} }
func (c Competencia) UltimoDia() Data   { return Data{c.Ano, c.Mes, UltimoDia(c.Ano, c.Mes)} }

func (d Data) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }
func (d *Data) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return ErrFormato
	}
	v, err := ParseData(s)
	*d = v
	return err
}

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
