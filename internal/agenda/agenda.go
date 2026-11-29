// Package agenda executa as tarefas periódicas (ARCHITECTURE.md §6) com um
// ticker de 1 minuto, no fuso da família.
package agenda

import (
	"context"
	"log/slog"
	"time"

	"financas/internal/servico"
)

type tarefa struct {
	nome         string
	hora, minuto int
	naPartida    bool
	rodar        func(context.Context) error
	ultimoDia    string
}

type Agenda struct {
	S    *servico.Servico
	Fuso *time.Location
}

// Rodar bloqueia até ctx ser cancelado.
func (a *Agenda) Rodar(ctx context.Context) {
	ts := []*tarefa{
		{nome: "recorrencias", hora: 0, minuto: 5, naPartida: true, rodar: func(ctx context.Context) error {
			n, err := a.S.GerarRecorrencias(ctx, 0)
			if err == nil {
				slog.Info("recorrências geradas", "ocorrencias", n)
			}
			return err
		}},
		{nome: "sessoes", hora: 4, minuto: 0, rodar: func(ctx context.Context) error {
			n, err := a.S.LimparSessoes(ctx)
			if err == nil {
				slog.Info("sessões removidas", "quantidade", n)
			}
			return err
		}},
	}
	agora := time.Now().In(a.Fuso)
	for _, t := range ts {
		if t.naPartida {
			a.executar(ctx, t, agora)
		}
	}
	tk := time.NewTicker(time.Minute)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			agora := time.Now().In(a.Fuso)
			for _, t := range ts {
				if t.ultimoDia != agora.Format("2006-01-02") && (agora.Hour()*60+agora.Minute()) >= t.hora*60+t.minuto {
					a.executar(ctx, t, agora)
				}
			}
		}
	}
}

func (a *Agenda) executar(ctx context.Context, t *tarefa, agora time.Time) {
	t.ultimoDia = agora.Format("2006-01-02")
	if err := t.rodar(ctx); err != nil {
		slog.Error("tarefa da agenda falhou", "tarefa", t.nome, "erro", err)
	}
}
