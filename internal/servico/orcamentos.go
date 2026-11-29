package servico

import (
	"context"
	"database/sql"

	"financas/internal/datas"
	"financas/internal/dinheiro"
	"financas/internal/dominio/metas"
)

type LinhaOrcamento struct {
	CategoriaID       int64  `json:"categoria_id"`
	Nome              string `json:"nome"`
	Essencial         bool   `json:"essencial"`
	PlanejadoCentavos *int64 `json:"planejado_centavos"` // nil = sem orçamento
	ExecutadoCentavos int64  `json:"executado_centavos"`
	Media3mCentavos   int64  `json:"media_3m_centavos"` // referência para planejar
	UsoBP             *int64 `json:"uso_bp"`
	Alerta            string `json:"alerta"`
}

type Orcamento struct {
	Competencia             string           `json:"competencia"`
	Linhas                  []LinhaOrcamento `json:"linhas"`
	PlanejadoCentavos       int64            `json:"planejado_centavos"`
	ExecutadoOrcadoCentavos int64            `json:"executado_orcado_centavos"` // nas categorias com orçamento
	ExecutadoForaCentavos   int64            `json:"executado_fora_centavos"`   // nas categorias sem orçamento
	DisponivelCentavos      int64            `json:"disponivel_centavos"`       // planejado − executado nas categorias planejadas
	UsoBP                   *int64           `json:"uso_bp"`
	Alerta                  string           `json:"alerta"`
	TemOrcamentoAnterior    bool             `json:"tem_orcamento_anterior"`
}

// Orcamento: planejado × executado por categoria raiz de despesa (RN-ORC).
func (s *Servico) Orcamento(ctx context.Context, competencia string) (Orcamento, error) {
	M := s.hoje().Competencia()
	if competencia != "" {
		c, err := datas.ParseCompetencia(competencia)
		if err != nil {
			return Orcamento{}, errValidacao(map[string]string{"competencia": "Competência inválida."})
		}
		M = c
	}
	out := Orcamento{Competencia: M.String(), Linhas: []LinhaOrcamento{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.nome, c.essencial, o.valor_planejado_centavos,
		COALESCE((SELECT SUM(g.valor_centavos) FROM v_gastos g WHERE g.categoria_raiz_id=c.id AND g.competencia=?), 0),
		COALESCE((SELECT SUM(g.valor_centavos) FROM v_gastos g WHERE g.categoria_raiz_id=c.id AND g.competencia BETWEEN ? AND ?), 0)
		FROM categorias c LEFT JOIN orcamentos o ON o.categoria_id=c.id AND o.competencia=?
		WHERE c.tipo='despesa' AND c.categoria_pai_id IS NULL AND (c.ativa=1 OR o.id IS NOT NULL)
		ORDER BY o.id IS NULL, c.ordem, c.nome`,
		M.String(), M.AddMeses(-3).String(), M.AddMeses(-1).String(), M.String())
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var l LinhaOrcamento
		var soma3 int64
		if err := rows.Scan(&l.CategoriaID, &l.Nome, &l.Essencial, &l.PlanejadoCentavos, &l.ExecutadoCentavos, &soma3); err != nil {
			rows.Close()
			return out, err
		}
		l.Media3mCentavos = dinheiro.MediaInteira(soma3, 3)
		if l.PlanejadoCentavos != nil {
			l.UsoBP, l.Alerta = metas.UsoOrcamento(*l.PlanejadoCentavos, l.ExecutadoCentavos)
			out.PlanejadoCentavos += *l.PlanejadoCentavos
			out.ExecutadoOrcadoCentavos += l.ExecutadoCentavos
		} else {
			l.Alerta = metas.OrcamentoOK
			out.ExecutadoForaCentavos += l.ExecutadoCentavos
		}
		out.Linhas = append(out.Linhas, l)
	}
	rows.Close()
	out.UsoBP, out.Alerta = metas.UsoOrcamento(out.PlanejadoCentavos, out.ExecutadoOrcadoCentavos)
	out.DisponivelCentavos = out.PlanejadoCentavos - out.ExecutadoOrcadoCentavos
	out.TemOrcamentoAnterior = existe(ctx, s.DB, `SELECT 1 FROM orcamentos WHERE competencia=?`, M.AddMeses(-1).String())
	return out, nil
}

type ItemOrcamento struct {
	CategoriaID            int64  `json:"categoria_id"`
	ValorPlanejadoCentavos *int64 `json:"valor_planejado_centavos"` // nil remove
}

type OrcamentoEntrada struct {
	Competencia string          `json:"competencia"`
	Itens       []ItemOrcamento `json:"itens"`
}

func (s *Servico) SalvarOrcamento(ctx context.Context, uid int64, e OrcamentoEntrada) error {
	v := validador{}
	v.checar(compValida(e.Competencia), "competencia", "Competência inválida.")
	for _, it := range e.Itens {
		v.checar(existe(ctx, s.DB, `SELECT 1 FROM categorias WHERE id=? AND tipo='despesa' AND categoria_pai_id IS NULL`, it.CategoriaID),
			"categoria_id", "Orçamento só vale para categorias principais de despesa.")
		v.checar(it.ValorPlanejadoCentavos == nil || *it.ValorPlanejadoCentavos >= 0, "valor_planejado_centavos", "Valor inválido.")
	}
	if err := v.erro(); err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for _, it := range e.Itens {
			var err error
			if it.ValorPlanejadoCentavos == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM orcamentos WHERE competencia=? AND categoria_id=?`, e.Competencia, it.CategoriaID)
			} else {
				err = s.upsertOrcamento(ctx, tx, uid, e.Competencia, it.CategoriaID, *it.ValorPlanejadoCentavos)
			}
			if err != nil {
				return err
			}
		}
		return s.auditar(ctx, tx, uid, "orcamentos", 0, "atualizar", nil, e)
	})
}

func (s *Servico) upsertOrcamento(ctx context.Context, tx *sql.Tx, uid int64, comp string, cat, valor int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO orcamentos (competencia, categoria_id, valor_planejado_centavos, criado_por, atualizado_por, criado_em, atualizado_em)
		VALUES (?,?,?,?,?,?,?) ON CONFLICT(competencia, categoria_id) DO UPDATE SET valor_planejado_centavos=excluded.valor_planejado_centavos,
		atualizado_por=excluded.atualizado_por, atualizado_em=excluded.atualizado_em`, comp, cat, valor, uid, uid, s.agora(), s.agora())
	return err
}

// CopiarOrcamento faz upsert do mês anterior no mês M (RN-ORC). Devolve quantas categorias copiou.
func (s *Servico) CopiarOrcamento(ctx context.Context, uid int64, competencia string) (int, error) {
	M, err := datas.ParseCompetencia(competencia)
	if err != nil {
		return 0, errValidacao(map[string]string{"competencia": "Competência inválida."})
	}
	n := 0
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT categoria_id, valor_planejado_centavos FROM orcamentos WHERE competencia=?`, M.AddMeses(-1).String())
		if err != nil {
			return err
		}
		type par struct{ cat, v int64 }
		var ps []par
		for rows.Next() {
			var p par
			rows.Scan(&p.cat, &p.v)
			ps = append(ps, p)
		}
		rows.Close()
		if len(ps) == 0 {
			return errRegra("SEM_ORCAMENTO_ANTERIOR", "O mês anterior não tem orçamento para copiar.")
		}
		for _, p := range ps {
			if err := s.upsertOrcamento(ctx, tx, uid, M.String(), p.cat, p.v); err != nil {
				return err
			}
			n++
		}
		return s.auditar(ctx, tx, uid, "orcamentos", 0, "criar", nil, map[string]any{"copiado_de": M.AddMeses(-1).String(), "para": M.String()})
	})
	return n, err
}
