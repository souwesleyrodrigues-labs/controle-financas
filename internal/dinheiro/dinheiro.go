// Package dinheiro implementa valores monetários em centavos (RN-GER-01 a 03).
// É proibido usar ponto flutuante em qualquer etapa.
package dinheiro

import (
	"errors"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// Centavos é a única representação de dinheiro do sistema.
type Centavos = int64

var ErrFormato = errors.New("valor monetário inválido")

// ParseBRL converte "1.234,56", "1234,5", "R$ 10" ou "-3,00" em centavos, por string.
func ParseBRL(s string) (Centavos, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "R$")
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimSpace(s[1:])
	}
	if s == "" {
		return 0, ErrFormato
	}
	inteira, frac := s, ""
	if i := strings.LastIndex(s, ","); i >= 0 {
		inteira, frac = s[:i], s[i+1:]
	}
	inteira = strings.ReplaceAll(inteira, ".", "")
	if inteira == "" {
		inteira = "0"
	}
	if len(frac) > 2 || strings.ContainsAny(frac, ".,") {
		return 0, ErrFormato
	}
	for len(frac) < 2 {
		frac += "0"
	}
	for _, r := range inteira + frac {
		if r < '0' || r > '9' {
			return 0, ErrFormato
		}
	}
	v, err := strconv.ParseInt(inteira+frac, 10, 64)
	if err != nil {
		return 0, ErrFormato
	}
	if neg {
		v = -v
	}
	return v, nil
}

// FormatBRL formata como "R$ 1.234,56".
func FormatBRL(v Centavos) string {
	neg := v < 0
	if neg {
		v = -v
	}
	inteira := strconv.FormatInt(v/100, 10)
	frac := v % 100
	var b strings.Builder
	for i, r := range inteira {
		if i > 0 && (len(inteira)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := "R$ " + b.String() + "," + strconv.FormatInt(frac/10, 10) + strconv.FormatInt(frac%10, 10)
	if neg {
		return "-" + out
	}
	return out
}

// MulRatio calcula v·num/den com arredondamento half-up para longe do zero.
// Exemplo: MulRatio(1001, 8, 10) = 801.
func MulRatio(v, num, den int64) int64 {
	if den == 0 {
		panic("dinheiro.MulRatio: divisor zero")
	}
	p := new(big.Int).Mul(big.NewInt(v), big.NewInt(num))
	d := big.NewInt(den)
	neg := (p.Sign() < 0) != (d.Sign() < 0)
	p.Abs(p)
	d.Abs(d)
	q, r := new(big.Int).QuoRem(p, d, new(big.Int))
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q.Int64()
}

// MediaInteira = MulRatio(soma, 1, n).
func MediaInteira(soma int64, n int64) int64 { return MulRatio(soma, 1, n) }

// Ratear distribui total entre pesos pelo método do maior resto.
// Empates vão para o menor índice. A soma das partes é sempre igual ao total.
func Ratear(total int64, pesos []int64) []int64 {
	partes := make([]int64, len(pesos))
	var W int64
	for _, w := range pesos {
		W += w
	}
	if W == 0 || len(pesos) == 0 {
		return partes
	}
	sinal := int64(1)
	if total < 0 {
		sinal, total = -1, -total
	}
	type resto struct {
		i int
		r *big.Int
	}
	restos := make([]resto, len(pesos))
	var soma int64
	bw := big.NewInt(W)
	for i, w := range pesos {
		p := new(big.Int).Mul(big.NewInt(total), big.NewInt(w))
		q, r := new(big.Int).QuoRem(p, bw, new(big.Int))
		partes[i] = q.Int64()
		soma += partes[i]
		restos[i] = resto{i, r}
	}
	sort.SliceStable(restos, func(a, b int) bool {
		c := restos[a].r.Cmp(restos[b].r)
		if c != 0 {
			return c > 0
		}
		return restos[a].i < restos[b].i
	})
	for k := 0; soma < total; k++ {
		partes[restos[k%len(restos)].i]++
		soma++
	}
	for i := range partes {
		partes[i] *= sinal
	}
	return partes
}

// Parcelar aplica RN-GER-03: a parcela 1 recebe base + resto.
func Parcelar(total int64, n int) []int64 {
	if n < 1 {
		return nil
	}
	base := total / int64(n)
	resto := total - base*int64(n)
	out := make([]int64, n)
	for i := range out {
		out[i] = base
	}
	out[0] += resto
	return out
}
