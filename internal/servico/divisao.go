package servico

import (
	"context"
	"database/sql"
	"net/http"

	"financas/internal/datas"
	"financas/internal/dominio/divisao"
)

// ---------- configuração ----------

type PesoPersonalizado struct {
	UsuarioID int64 `json:"usuario_id"`
	BP        int64 `json:"bp"`
}

type ConfigDivisao struct {
	Modelo         string              `json:"modelo"`
	BaseRenda      string              `json:"base_renda"`
	Personalizados []PesoPersonalizado `json:"personalizados"`
}

func (s *Servico) ConfigDivisao(ctx context.Context) (ConfigDivisao, error) {
	var c ConfigDivisao
	if err := s.DB.QueryRowContext(ctx, `SELECT divisao_modelo, divisao_base_renda FROM familia WHERE id=1`).Scan(&c.Modelo, &c.BaseRenda); err != nil {
		return c, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, COALESCE(divisao_personalizada_bp, 0) FROM usuarios WHERE ativo=1 ORDER BY id`)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	c.Personalizados = []PesoPersonalizado{}
	for rows.Next() {
		var p PesoPersonalizado
		if err := rows.Scan(&p.UsuarioID, &p.BP); err != nil {
			return c, err
		}
		c.Personalizados = append(c.Personalizados, p)
	}
	return c, rows.Err()
}

func (c ConfigDivisao) dominio() divisao.Config {
	m := map[int64]int64{}
	for _, p := range c.Personalizados {
		m[p.UsuarioID] = p.BP
	}
	return divisao.Config{Modelo: c.Modelo, BaseRenda: c.BaseRenda, Personalizados: m}
}

// AtualizarConfigDivisao grava o modelo da família (RN-DIV-02).
func (s *Servico) AtualizarConfigDivisao(ctx context.Context, uid int64, e ConfigDivisao) error {
	v := validador{}
	v.checar(e.Modelo == divisao.Igualitaria || e.Modelo == divisao.Proporcional || e.Modelo == divisao.Personalizada, "modelo", "Modelo inválido.")
	v.checar(e.BaseRenda == divisao.BaseMes || e.BaseRenda == divisao.BaseMedia3m, "base_renda", "Base de renda inválida.")
	var total int64
	for _, p := range e.Personalizados {
		v.checar(p.BP >= 0 && p.BP <= 10000, "personalizados", "Percentuais entre 0% e 100%.")
		total += p.BP
	}
	if err := v.erro(); err != nil {
		return err
	}
	if e.Modelo == divisao.Personalizada && total != 10000 {
		return &Erro{http.StatusBadRequest, "PERCENTUAIS_INVALIDOS", "Os percentuais precisam somar 100%.", nil}
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE familia SET divisao_modelo=?, divisao_base_renda=?, atualizado_em=? WHERE id=1`,
			e.Modelo, e.BaseRenda, s.agora()); err != nil {
			return err
		}
		if len(e.Personalizados) > 0 {
			for _, p := range e.Personalizados {
				if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET divisao_personalizada_bp=?, atualizado_em=? WHERE id=?`, p.BP, s.agora(), p.UsuarioID); err != nil {
					return err
				}
			}
		}
		return s.auditar(ctx, tx, uid, "familia", 1, "atualizar", nil, e)
	})
}

// ---------- cálculo ----------

type SaldoPessoa struct {
	UsuarioID     int64 `json:"usuario_id"`
	SaldoCentavos int64 `json:"saldo_centavos"`
}

type HistoricoDivisao struct {
	Competencia   string        `json:"competencia"`
	Compartilhado int64         `json:"compartilhado_centavos"`
	Saldos        []SaldoPessoa `json:"saldos"`
}

type GastoIndividual struct {
	Descricao             string `json:"descricao"`
	Origem                string `json:"origem"` // despesa | parcela
	ValorCentavos         int64  `json:"valor_centavos"`
	PagoPorUsuarioID      int64  `json:"pago_por_usuario_id"`
	BeneficiarioUsuarioID int64  `json:"beneficiario_usuario_id"`
}

type DivisaoMes struct {
	Competencia                   string             `json:"competencia"`
	Modelo                        string             `json:"modelo"`
	BaseRenda                     string             `json:"base_renda"`
	BaseUsada                     string             `json:"base_usada"`
	Avisos                        []string           `json:"avisos"`
	Pessoas                       []divisao.Pessoa   `json:"pessoas"`
	CompartilhadoCentavos         int64              `json:"compartilhado_centavos"`          // D
	CompartilhadoPagoCentavos     int64              `json:"compartilhado_pago_centavos"`     // D_pago
	CompartilhadoPendenteCentavos int64              `json:"compartilhado_pendente_centavos"` // D − D_pago
	Sugestao                      *divisao.Sugestao  `json:"sugestao"`
	AcumuladoDesde                string             `json:"acumulado_desde"`
	Acumulado                     []SaldoPessoa      `json:"acumulado"`
	SugestaoAcumulada             *divisao.Sugestao  `json:"sugestao_acumulada"`
	Historico                     []HistoricoDivisao `json:"historico"`
	Individuais                   []GastoIndividual  `json:"individuais"`
	Acertos                       []Transferencia    `json:"acertos"`
}

func novoMes() *divisao.Mes {
	return &divisao.Mes{RendaMes: map[int64]int64{}, RendaMedia3m: map[int64]int64{}, Pago: map[int64]int64{},
		IndivPago: map[int64]int64{}, IndivRecebido: map[int64]int64{}, Acertos: map[int64]int64{}}
}

// agregar monta os totais de cada competência do intervalo com consultas agrupadas.
func (s *Servico) agregar(ctx context.Context, de, ate datas.Competencia) (map[string]*divisao.Mes, error) {
	out := map[string]*divisao.Mes{}
	for c := de; c.Comparar(ate) <= 0; c = c.AddMeses(1) {
		out[c.String()] = novoMes()
	}
	D, A := de.String(), ate.String()
	rodar := func(q string, args []any, dest []any, fn func()) error {
		rows, err := s.DB.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(dest...); err != nil {
				return err
			}
			fn()
		}
		return rows.Err()
	}
	var comp string
	var u, b *int64
	var v, vp int64

	// RN-DIV-01: compartilhado de consumo
	if err := rodar(`SELECT competencia, pago_por_usuario_id, SUM(valor_centavos), SUM(CASE WHEN realizado=1 THEN valor_centavos ELSE 0 END)
		FROM v_gastos WHERE natureza='compartilhada' AND conta_como_consumo=1 AND competencia BETWEEN ? AND ? GROUP BY 1, 2`,
		[]any{D, A}, []any{&comp, &u, &v, &vp}, func() {
			m := out[comp]
			m.D += v
			m.DPago += vp
			m.Pago[deref(u)] += vp
		}); err != nil {
		return nil, err
	}
	// RN-DIV-04: individual realizado pago pelo outro
	if err := rodar(`SELECT competencia, pago_por_usuario_id, beneficiario_usuario_id, SUM(valor_centavos) FROM v_gastos
		WHERE natureza='individual' AND realizado=1 AND pago_por_usuario_id<>beneficiario_usuario_id AND competencia BETWEEN ? AND ? GROUP BY 1, 2, 3`,
		[]any{D, A}, []any{&comp, &u, &b, &v}, func() {
			m := out[comp]
			m.IndivPago[deref(u)] += v
			m.IndivRecebido[deref(b)] += v
		}); err != nil {
		return nil, err
	}
	// RN-DIV-04: acertos (pelo mês da data da transferência)
	if err := rodar(`SELECT substr(t.data,1,7), o.titular_usuario_id, d.titular_usuario_id, SUM(t.valor_centavos)
		FROM transferencias t JOIN contas o ON o.id=t.conta_origem_id JOIN contas d ON d.id=t.conta_destino_id
		WHERE t.tipo='acerto_divisao' AND t.excluido_em IS NULL AND substr(t.data,1,7) BETWEEN ? AND ? GROUP BY 1, 2, 3`,
		[]any{D, A}, []any{&comp, &u, &b, &v}, func() {
			m := out[comp]
			if u != nil {
				m.Acertos[*u] += v
			}
			if b != nil {
				m.Acertos[*b] -= v
			}
		}); err != nil {
		return nil, err
	}
	// RN-DIV-02: renda líquida recebida (com 3 meses de folga para a média)
	renda := map[string]map[int64]int64{}
	if err := rodar(`SELECT competencia, usuario_id, SUM(valor_liquido_centavos) FROM receitas
		WHERE status='recebida' AND excluido_em IS NULL AND competencia BETWEEN ? AND ? GROUP BY 1, 2`,
		[]any{de.AddMeses(-3).String(), A}, []any{&comp, &u, &v}, func() {
			if renda[comp] == nil {
				renda[comp] = map[int64]int64{}
			}
			renda[comp][deref(u)] += v
		}); err != nil {
		return nil, err
	}
	for c := de; c.Comparar(ate) <= 0; c = c.AddMeses(1) {
		m := out[c.String()]
		for uid, x := range renda[c.String()] {
			m.RendaMes[uid] = x
		}
		for k := 1; k <= 3; k++ {
			for uid, x := range renda[c.AddMeses(-k).String()] {
				m.RendaMedia3m[uid] += x
			}
		}
	}
	return out, nil
}

// inicioDivisao: primeira competência com gasto compartilhado/individual ou acerto.
func (s *Servico) inicioDivisao(ctx context.Context) (datas.Competencia, bool) {
	var c sql.NullString
	s.DB.QueryRowContext(ctx, `SELECT MIN(c) FROM (
		SELECT MIN(competencia) AS c FROM v_gastos
		UNION ALL SELECT MIN(substr(data,1,7)) FROM transferencias WHERE tipo='acerto_divisao' AND excluido_em IS NULL)`).Scan(&c)
	if !c.Valid {
		return datas.Competencia{}, false
	}
	x, err := datas.ParseCompetencia(c.String)
	return x, err == nil
}

func (s *Servico) idsUsuarios(ctx context.Context) ([]int64, error) {
	us, err := s.Usuarios(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(us))
	for i, u := range us {
		ids[i] = u.ID
	}
	return ids, nil
}

// Divisao calcula a competência M e o acumulado desde o início do histórico (RN-DIV-05).
func (s *Servico) Divisao(ctx context.Context, competencia string) (DivisaoMes, error) {
	M := s.hoje().Competencia()
	if competencia != "" {
		c, err := datas.ParseCompetencia(competencia)
		if err != nil {
			return DivisaoMes{}, errValidacao(map[string]string{"competencia": "Competência inválida."})
		}
		M = c
	}
	cfg, err := s.ConfigDivisao(ctx)
	if err != nil {
		return DivisaoMes{}, err
	}
	us, err := s.idsUsuarios(ctx)
	if err != nil {
		return DivisaoMes{}, err
	}
	inicio := M
	if c, ok := s.inicioDivisao(ctx); ok && c.Comparar(M) < 0 {
		inicio = c
	}
	dados, err := s.agregar(ctx, inicio, M)
	if err != nil {
		return DivisaoMes{}, err
	}

	out := DivisaoMes{Competencia: M.String(), Modelo: cfg.Modelo, BaseRenda: cfg.BaseRenda, AcumuladoDesde: inicio.String(),
		Historico: []HistoricoDivisao{}}
	acum := map[int64]int64{}
	for c := inicio; c.Comparar(M) <= 0; c = c.AddMeses(1) {
		mes := dados[c.String()]
		r := divisao.Calcular(cfg.dominio(), us, *mes)
		h := HistoricoDivisao{Competencia: c.String(), Compartilhado: mes.D}
		for _, p := range r.Pessoas {
			acum[p.UsuarioID] += p.SaldoCentavos
			h.Saldos = append(h.Saldos, SaldoPessoa{p.UsuarioID, p.SaldoCentavos})
		}
		if c.Comparar(M.AddMeses(-5)) >= 0 {
			out.Historico = append(out.Historico, h)
		}
		if c == M {
			out.Pessoas, out.Avisos, out.BaseUsada = r.Pessoas, r.Avisos, r.BaseUsada
			out.CompartilhadoCentavos, out.CompartilhadoPagoCentavos = mes.D, mes.DPago
			out.CompartilhadoPendenteCentavos = mes.D - mes.DPago
			saldos := map[int64]int64{}
			for _, p := range r.Pessoas {
				saldos[p.UsuarioID] = p.SaldoCentavos
			}
			out.Sugestao = divisao.Sugerir(saldos, us)
		}
	}
	for _, u := range us {
		out.Acumulado = append(out.Acumulado, SaldoPessoa{u, acum[u]})
	}
	out.SugestaoAcumulada = divisao.Sugerir(acum, us)

	// detalhes do mês: individuais pagos pelo outro e acertos registrados
	out.Individuais = []GastoIndividual{}
	rows, err := s.DB.QueryContext(ctx, `SELECT descricao, origem, valor_centavos, pago_por_usuario_id, beneficiario_usuario_id FROM v_gastos
		WHERE natureza='individual' AND realizado=1 AND pago_por_usuario_id<>beneficiario_usuario_id AND competencia=? ORDER BY valor_centavos DESC`, M.String())
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var g GastoIndividual
		if err := rows.Scan(&g.Descricao, &g.Origem, &g.ValorCentavos, &g.PagoPorUsuarioID, &g.BeneficiarioUsuarioID); err != nil {
			rows.Close()
			return out, err
		}
		out.Individuais = append(out.Individuais, g)
	}
	rows.Close()
	out.Acertos = []Transferencia{}
	ts, err := s.Transferencias(ctx, M.String())
	if err != nil {
		return out, err
	}
	for _, t := range ts {
		if t.Tipo == "acerto_divisao" {
			out.Acertos = append(out.Acertos, t)
		}
	}
	return out, nil
}
