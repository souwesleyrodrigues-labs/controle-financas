// Package divisao calcula a divisão familiar de uma competência (RN-DIV).
// Regras puras: recebe os totais já agregados e devolve pesos, cotas e saldos.
package divisao

import "financas/internal/dinheiro"

const (
	Igualitaria   = "igualitaria"
	Proporcional  = "proporcional"
	Personalizada = "personalizada"

	BaseMes     = "mes"
	BaseMedia3m = "media_3m"

	AvisoRendaZero          = "RENDA_ZERO_DIVISAO_IGUAL"
	AvisoPersonalizadaVazia = "PERCENTUAIS_NAO_DEFINIDOS_DIVISAO_IGUAL"
)

// Config da família.
type Config struct {
	Modelo         string
	BaseRenda      string
	Personalizados map[int64]int64 // usuário → bp
}

// Mes reúne os totais de uma competência, por usuário.
type Mes struct {
	RendaMes      map[int64]int64 // renda líquida recebida na competência M
	RendaMedia3m  map[int64]int64 // soma de M−3 a M−1
	D, DPago      int64           // compartilhado de consumo (total e realizado)
	Pago          map[int64]int64 // P_u
	IndivPago     map[int64]int64 // I_u: individual realizado pago por u para o outro
	IndivRecebido map[int64]int64 // individual realizado com beneficiário u pago pelo outro
	Acertos       map[int64]int64 // A_u: acertos com origem em conta de u − com destino
}

type Pessoa struct {
	UsuarioID          int64 `json:"usuario_id"`
	RendaBaseCentavos  int64 `json:"renda_base_centavos"`
	PesoBP             int64 `json:"peso_bp"`
	CotaCentavos       int64 `json:"cota_centavos"`      // Q_u (planejada)
	CotaPagaCentavos   int64 `json:"cota_paga_centavos"` // Qp_u
	PagoCentavos       int64 `json:"pago_centavos"`      // P_u
	IndivPagoCentavos  int64 `json:"individual_pago_centavos"`
	IndivRecebCentavos int64 `json:"individual_recebido_centavos"`
	AcertosCentavos    int64 `json:"acertos_centavos"`
	SaldoCentavos      int64 `json:"saldo_centavos"` // + a receber, − a pagar
}

type Sugestao struct {
	DeUsuarioID   int64 `json:"de_usuario_id"`
	ParaUsuarioID int64 `json:"para_usuario_id"`
	ValorCentavos int64 `json:"valor_centavos"`
}

type Resultado struct {
	Pessoas   []Pessoa `json:"pessoas"`
	Avisos    []string `json:"avisos"`
	BaseUsada string   `json:"base_usada"` // mes | media_3m (proporcional)
}

func soma(m map[int64]int64, us []int64) int64 {
	var t int64
	for _, u := range us {
		t += m[u]
	}
	return t
}

// Pesos em bp, sempre somando 10000 (RN-DIV-02). usuarios em ordem de id.
func Pesos(cfg Config, usuarios []int64, mes Mes) (pesos []int64, renda []int64, base string, avisos []string) {
	igual := func() []int64 { return dinheiro.Ratear(10000, repetir(1, len(usuarios))) }
	renda = make([]int64, len(usuarios))
	switch cfg.Modelo {
	case Personalizada:
		p := make([]int64, len(usuarios))
		var t int64
		for i, u := range usuarios {
			p[i] = cfg.Personalizados[u]
			t += p[i]
		}
		if t != 10000 {
			return igual(), renda, "", []string{AvisoPersonalizadaVazia}
		}
		return p, renda, "", nil
	case Proporcional:
		fontes := []struct {
			nome string
			m    map[int64]int64
		}{{BaseMedia3m, mes.RendaMedia3m}, {BaseMes, mes.RendaMes}}
		if cfg.BaseRenda == BaseMes {
			fontes = fontes[1:]
		}
		for _, f := range fontes {
			if soma(f.m, usuarios) > 0 {
				for i, u := range usuarios {
					renda[i] = f.m[u]
				}
				return dinheiro.Ratear(10000, renda), renda, f.nome, nil
			}
		}
		return igual(), renda, "", []string{AvisoRendaZero}
	}
	return igual(), renda, "", nil
}

func repetir(v int64, n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// Calcular aplica RN-DIV-03 a 05.
func Calcular(cfg Config, usuarios []int64, mes Mes) Resultado {
	pesos, renda, base, avisos := Pesos(cfg, usuarios, mes)
	q := dinheiro.Ratear(mes.D, pesos)
	qp := dinheiro.Ratear(mes.DPago, pesos)
	r := Resultado{Avisos: avisos, BaseUsada: base}
	if r.Avisos == nil {
		r.Avisos = []string{}
	}
	for i, u := range usuarios {
		p := Pessoa{UsuarioID: u, RendaBaseCentavos: renda[i], PesoBP: pesos[i], CotaCentavos: q[i], CotaPagaCentavos: qp[i],
			PagoCentavos: mes.Pago[u], IndivPagoCentavos: mes.IndivPago[u], IndivRecebCentavos: mes.IndivRecebido[u], AcertosCentavos: mes.Acertos[u]}
		p.SaldoCentavos = p.PagoCentavos - p.CotaPagaCentavos + p.IndivPagoCentavos - p.IndivRecebCentavos + p.AcertosCentavos
		r.Pessoas = append(r.Pessoas, p)
	}
	return r
}

// Sugerir: quem tem saldo negativo transfere |saldo| para o outro (dois usuários).
func Sugerir(saldos map[int64]int64, usuarios []int64) *Sugestao {
	if len(usuarios) != 2 {
		return nil
	}
	a, b := usuarios[0], usuarios[1]
	switch {
	case saldos[a] < 0:
		return &Sugestao{a, b, -saldos[a]}
	case saldos[b] < 0:
		return &Sugestao{b, a, -saldos[b]}
	}
	return nil
}
