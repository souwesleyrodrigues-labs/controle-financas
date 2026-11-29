// financas-server: API + SPA embutida, num binário único (ADR-002).
//
// Subcomandos: serve (padrão), migrate, init, reset-senha, gerar-recorrencias.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"financas/internal/agenda"
	"financas/internal/api"
	"financas/internal/config"
	"financas/internal/db"
	"financas/internal/relogio"
	"financas/internal/servico"
	"financas/internal/webui"
)

var versao = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fl := flag.NewFlagSet(cmd, flag.ExitOnError)
	arqConfig := fl.String("config", "", "arquivo config.env (padrão ~/financas/config.env)")
	login := fl.String("login", "", "login do usuário (reset-senha)")
	fl.Parse(args)

	cfg, err := config.Carregar(*arqConfig)
	sair(err)
	rel, err := relogio.NovoReal(cfg.Fuso)
	sair(err)
	d, err := db.Abrir(cfg.DB)
	sair(err)
	defer d.Close()
	ctx := context.Background()
	sair(db.Migrar(ctx, d, cfg.BackupDir))
	s := servico.Novo(d, rel)

	switch cmd {
	case "migrate":
		fmt.Println("migrations aplicadas em", cfg.DB)
	case "init":
		sair(inicializar(ctx, s))
	case "reset-senha":
		if *login == "" {
			sair(errors.New("informe --login"))
		}
		uid, err := s.UsuarioPorLogin(ctx, *login)
		sair(err)
		nova := perguntar("Nova senha (mín. 10 caracteres): ")
		sair(s.DefinirSenha(ctx, uid, nova, 0))
		fmt.Println("senha redefinida; sessões anteriores revogadas")
	case "gerar-recorrencias":
		n, err := s.GerarRecorrencias(ctx, 0)
		sair(err)
		fmt.Println("ocorrências geradas:", n)
	case "serve":
		servir(cfg, s, rel.Fuso)
	default:
		sair(fmt.Errorf("subcomando desconhecido: %s", cmd))
	}
}

func servir(cfg config.Config, s *servico.Servico, fuso *time.Location) {
	ctxAgenda, pararAgenda := context.WithCancel(context.Background())
	defer pararAgenda()
	go (&agenda.Agenda{S: s, Fuso: fuso}).Rodar(ctxAgenda)

	a := &api.API{S: s, Web: webui.FS(), Dev: cfg.Dev(), Versao: versao}
	srv := &http.Server{Addr: cfg.Endereco, Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		slog.Info("financas-server no ar", "endereco", cfg.Endereco, "versao", versao, "db", cfg.DB, "modo", cfg.Modo)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			sair(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	slog.Info("encerrado")
}

var entrada = bufio.NewReader(os.Stdin)

func perguntar(p string) string {
	fmt.Print(p)
	l, _ := entrada.ReadString('\n')
	return strings.TrimSpace(l)
}

func inicializar(ctx context.Context, s *servico.Servico) error {
	d := servico.DadosInit{}
	d.NomeFamilia = padrao(perguntar("Nome da família [Família]: "), "Família")
	d.LoginWesley = padrao(perguntar("Login do Wesley [wesley]: "), "wesley")
	d.SenhaWesley = perguntar("Senha do Wesley (mín. 10): ")
	d.LoginMarilia = padrao(perguntar("Login da Marília [marilia]: "), "marilia")
	d.SenhaMarilia = perguntar("Senha da Marília (mín. 10): ")
	if err := s.Inicializar(ctx, d); err != nil {
		return err
	}
	fmt.Println("família, usuários, contas e categorias criados")
	return nil
}

func padrao(v, p string) string {
	if v == "" {
		return p
	}
	return v
}

func sair(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
