// Package api decodifica, chama o serviço e codifica. Sem SQL e sem regra.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"financas/internal/relatorio"
	"financas/internal/servico"
)

const cookieSessao = "fin_sessao"

type API struct {
	S      *servico.Servico
	Web    fs.FS // SPA embutida (pode ser nil)
	Dev    bool
	Versao string
}

type chaveCtx struct{}

func sessao(r *http.Request) servico.Sessao { return r.Context().Value(chaveCtx{}).(servico.Sessao) }
func uid(r *http.Request) int64             { return sessao(r).Usuario.ID }

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	pub := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, h) }
	priv := func(p string, h http.HandlerFunc) { mux.Handle(p, a.autenticado(h)) }

	pub("GET /api/v1/saude", func(w http.ResponseWriter, r *http.Request) {
		escrever(w, 200, map[string]any{"status": "ok", "versao": a.Versao, "hoje": a.S.Rel.Hoje().String()})
	})
	pub("POST /api/v1/auth/login", a.login)
	priv("POST /api/v1/auth/logout", a.logout)
	priv("GET /api/v1/auth/eu", func(w http.ResponseWriter, r *http.Request) { escrever(w, 200, sessao(r).Usuario) })
	priv("POST /api/v1/auth/senha", a.trocarSenha)
	priv("GET /api/v1/usuarios", lista(a.S.Usuarios))

	priv("GET /api/v1/contas", lista(a.S.Contas))
	priv("POST /api/v1/contas", criar(a.S.CriarConta))
	priv("PUT /api/v1/contas/{id}", atualizar(a.S.AtualizarConta))
	priv("DELETE /api/v1/contas/{id}", acao(a.S.ExcluirConta))

	priv("GET /api/v1/categorias", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Categorias(r.Context(), r.URL.Query().Get("tipo")))
	})
	priv("POST /api/v1/categorias", criar(a.S.CriarCategoria))

	priv("GET /api/v1/transferencias", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Transferencias(r.Context(), r.URL.Query().Get("competencia")))
	})
	priv("POST /api/v1/transferencias", criar(a.S.CriarTransferencia))
	priv("DELETE /api/v1/transferencias/{id}", acao(a.S.ExcluirTransferencia))

	priv("GET /api/v1/receitas", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		responder(w, r)(a.S.Receitas(r.Context(), servico.FiltroReceitas{Competencia: q.Get("competencia"),
			UsuarioID: inteiro(q.Get("usuario_id")), Status: q.Get("status"), TipoRenda: q.Get("tipo_renda")}))
	})
	priv("POST /api/v1/receitas", criar(a.S.CriarReceita))
	priv("PUT /api/v1/receitas/{id}", atualizar(a.S.AtualizarReceita))
	priv("POST /api/v1/receitas/{id}/receber", atualizar(a.S.ReceberReceita))
	priv("POST /api/v1/receitas/{id}/desfazer-recebimento", acao(a.S.DesfazerRecebimento))
	priv("POST /api/v1/receitas/{id}/cancelar", acao(a.S.CancelarReceita))
	priv("DELETE /api/v1/receitas/{id}", acao(a.S.ExcluirReceita))

	priv("GET /api/v1/despesas", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		responder(w, r)(a.S.Despesas(r.Context(), servico.FiltroDespesas{Competencia: q.Get("competencia"), Status: q.Get("status"),
			PagoPor: inteiro(q.Get("pago_por_usuario_id")), CategoriaID: inteiro(q.Get("categoria_id"))}))
	})
	priv("POST /api/v1/despesas", func(w http.ResponseWriter, r *http.Request) {
		var e servico.DespesaEntrada
		if !ler(w, r, &e) {
			return
		}
		ids, err := a.S.CriarDespesa(r.Context(), uid(r), e)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, map[string]any{"ids": ids})
	})
	priv("PUT /api/v1/despesas/{id}", atualizar(a.S.AtualizarDespesa))
	priv("POST /api/v1/despesas/{id}/pagar", atualizar(a.S.PagarDespesa))
	priv("POST /api/v1/despesas/{id}/desfazer-pagamento", acao(a.S.DesfazerPagamento))
	priv("POST /api/v1/despesas/{id}/cancelar", acao(a.S.CancelarDespesa))
	priv("DELETE /api/v1/despesas/{id}", acao(a.S.ExcluirDespesa))

	priv("GET /api/v1/cartoes", lista(a.S.Cartoes))
	priv("POST /api/v1/cartoes", criar(a.S.CriarCartao))
	priv("GET /api/v1/cartoes/{id}", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.CartaoDetalhe(r.Context(), id(r)))
	})
	priv("PUT /api/v1/cartoes/{id}", atualizar(a.S.AtualizarCartao))
	priv("DELETE /api/v1/cartoes/{id}", acao(a.S.ExcluirCartao))
	priv("GET /api/v1/cartoes/{id}/primeira-fatura", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.PrimeiraFatura(r.Context(), id(r), r.URL.Query().Get("data")))
	})
	priv("GET /api/v1/cartoes/{id}/faturas/{competencia}", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.FaturaDetalhe(r.Context(), id(r), r.PathValue("competencia")))
	})

	priv("POST /api/v1/compras-cartao", func(w http.ResponseWriter, r *http.Request) {
		var e servico.CompraEntrada
		if !ler(w, r, &e) {
			return
		}
		out, err := a.S.CriarCompra(r.Context(), uid(r), e)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, out)
	})
	priv("PUT /api/v1/compras-cartao/{id}", atualizar(a.S.AtualizarCompra))
	priv("DELETE /api/v1/compras-cartao/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, err := a.S.ExcluirCompra(r.Context(), uid(r), id(r))
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 200, map[string]int{"parcelas_removidas": n})
	})
	priv("POST /api/v1/compras-cartao/{id}/estornar", func(w http.ResponseWriter, r *http.Request) {
		var e servico.EstornoEntrada
		if !ler(w, r, &e) {
			return
		}
		responder(w, r)(a.S.EstornarCompra(r.Context(), uid(r), id(r), e))
	})

	priv("POST /api/v1/pagamentos-fatura", func(w http.ResponseWriter, r *http.Request) {
		var e servico.PagamentoEntrada
		if !ler(w, r, &e) {
			return
		}
		out, err := a.S.PagarFatura(r.Context(), uid(r), e)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, out)
	})
	priv("DELETE /api/v1/pagamentos-fatura/{id}", acao(a.S.ExcluirPagamentoFatura))

	priv("GET /api/v1/recorrencias", lista(a.S.Recorrencias))
	priv("POST /api/v1/recorrencias", func(w http.ResponseWriter, r *http.Request) {
		var e servico.RecorrenciaEntrada
		if !ler(w, r, &e) {
			return
		}
		out, err := a.S.CriarRecorrencia(r.Context(), uid(r), e)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, out)
	})
	priv("PUT /api/v1/recorrencias/{id}", func(w http.ResponseWriter, r *http.Request) {
		var e servico.RecorrenciaEntrada
		if !ler(w, r, &e) {
			return
		}
		responder(w, r)(a.S.AtualizarRecorrencia(r.Context(), uid(r), id(r), e))
	})
	priv("POST /api/v1/recorrencias/{id}/ativa", func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			Ativa bool `json:"ativa"`
		}
		if !ler(w, r, &e) {
			return
		}
		if err := a.S.AtivarRecorrencia(r.Context(), uid(r), id(r), e.Ativa); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})
	priv("DELETE /api/v1/recorrencias/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.S.ExcluirRecorrencia(r.Context(), uid(r), id(r), r.URL.Query().Get("cancelar_futuras") == "1"); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})
	priv("POST /api/v1/recorrencias/gerar", func(w http.ResponseWriter, r *http.Request) {
		n, err := a.S.GerarRecorrencias(r.Context(), uid(r))
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 200, map[string]int{"geradas": n})
	})

	priv("GET /api/v1/divisao", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Divisao(r.Context(), r.URL.Query().Get("competencia")))
	})
	priv("GET /api/v1/divisao/config", lista(a.S.ConfigDivisao))
	priv("PUT /api/v1/divisao/config", func(w http.ResponseWriter, r *http.Request) {
		var e servico.ConfigDivisao
		if !ler(w, r, &e) {
			return
		}
		if err := a.S.AtualizarConfigDivisao(r.Context(), uid(r), e); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})

	priv("GET /api/v1/projecoes", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Projecoes(r.Context(), uid(r)))
	})

	priv("GET /api/v1/cartoes/{id}/layout", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.LayoutCartao(r.Context(), id(r)))
	})
	priv("PUT /api/v1/cartoes/{id}/layout", atualizar(a.S.SalvarLayout))
	priv("POST /api/v1/importacoes/previa", func(w http.ResponseWriter, r *http.Request) {
		b, _, ok := lerArquivo(w, r)
		if ok {
			escrever(w, 200, a.S.Previa(b))
		}
	})
	priv("GET /api/v1/importacoes", lista(a.S.Importacoes))
	priv("POST /api/v1/importacoes", func(w http.ResponseWriter, r *http.Request) {
		b, nome, ok := lerArquivo(w, r)
		if !ok {
			return
		}
		out, err := a.S.Importar(r.Context(), uid(r), inteiro(r.FormValue("cartao_id")), r.FormValue("competencia"), nome, b)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, out)
	})
	priv("GET /api/v1/importacoes/{id}", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.ImportacaoDetalhe(r.Context(), id(r)))
	})
	priv("PUT /api/v1/importacoes/{id}/transacoes", func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			IDs []int64 `json:"ids"`
			servico.EdicaoTransacao
		}
		if !ler(w, r, &e) {
			return
		}
		if err := a.S.AtualizarTransacoes(r.Context(), uid(r), id(r), e.IDs, e.EdicaoTransacao); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})
	priv("PUT /api/v1/importacoes/{id}/fatura", func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			Competencia string `json:"competencia"`
		}
		if !ler(w, r, &e) {
			return
		}
		if err := a.S.TrocarFatura(r.Context(), uid(r), id(r), e.Competencia); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})
	priv("POST /api/v1/importacoes/{id}/confirmar", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.ConfirmarImportacao(r.Context(), uid(r), id(r)))
	})
	priv("POST /api/v1/importacoes/{id}/descartar", acao(a.S.DescartarImportacao))
	priv("GET /api/v1/regras-categorizacao", lista(a.S.RegrasCategorizacao))
	priv("POST /api/v1/regras-categorizacao", criar(a.S.CriarRegra))
	priv("DELETE /api/v1/regras-categorizacao/{id}", acao(a.S.ExcluirRegra))

	priv("GET /api/v1/metas", lista(a.S.Metas))
	priv("POST /api/v1/metas", criar(a.S.CriarMeta))
	priv("PUT /api/v1/metas/{id}", atualizar(a.S.AtualizarMeta))
	priv("POST /api/v1/metas/{id}/status", func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			Status string `json:"status"`
		}
		if !ler(w, r, &e) {
			return
		}
		if err := a.S.MudarStatusMeta(r.Context(), uid(r), id(r), e.Status); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})
	priv("DELETE /api/v1/metas/{id}", acao(a.S.ExcluirMeta))
	priv("GET /api/v1/metas/{id}/contribuicoes", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Contribuicoes(r.Context(), id(r)))
	})
	priv("POST /api/v1/metas/{id}/contribuicoes", func(w http.ResponseWriter, r *http.Request) {
		var e servico.ContribuicaoEntrada
		if !ler(w, r, &e) {
			return
		}
		novo, err := a.S.Contribuir(r.Context(), uid(r), id(r), e)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, map[string]int64{"id": novo})
	})
	priv("DELETE /api/v1/contribuicoes-meta/{id}", acao(a.S.ExcluirContribuicao))

	priv("GET /api/v1/orcamentos", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Orcamento(r.Context(), r.URL.Query().Get("competencia")))
	})
	priv("PUT /api/v1/orcamentos", func(w http.ResponseWriter, r *http.Request) {
		var e servico.OrcamentoEntrada
		if !ler(w, r, &e) {
			return
		}
		if err := a.S.SalvarOrcamento(r.Context(), uid(r), e); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	})
	priv("POST /api/v1/orcamentos/copiar", func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			Competencia string `json:"competencia"`
		}
		if !ler(w, r, &e) {
			return
		}
		n, err := a.S.CopiarOrcamento(r.Context(), uid(r), e.Competencia)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 200, map[string]int{"copiadas": n})
	})

	priv("GET /api/v1/relatorios", func(w http.ResponseWriter, r *http.Request) {
		escrever(w, 200, servico.CatalogoRelatorios())
	})
	priv("GET /api/v1/relatorios/{tipo}", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := servico.FiltrosRelatorio{De: q.Get("de"), Ate: q.Get("ate"), UsuarioID: inteiro(q.Get("usuario_id")),
			Natureza: q.Get("natureza"), CategoriaID: inteiro(q.Get("categoria_id")), CartaoID: inteiro(q.Get("cartao_id"))}
		rel, err := a.S.Relatorio(r.Context(), r.PathValue("tipo"), f)
		if err != nil {
			falhar(w, r, err)
			return
		}
		if q.Get("formato") != "csv" {
			escrever(w, 200, rel)
			return
		}
		nome := "relatorio-" + rel.Tipo + ".csv"
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+nome+`"`)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(relatorio.CSV(rel))
	})

	priv("GET /api/v1/dashboard", func(w http.ResponseWriter, r *http.Request) {
		responder(w, r)(a.S.Dashboard(r.Context(), r.URL.Query().Get("competencia")))
	})

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		escrever(w, 404, map[string]any{"erro": servico.Erro{Codigo: "ROTA_INEXISTENTE", Mensagem: "Rota inexistente."}})
	})
	if a.Web != nil {
		mux.Handle("/", spa(a.Web))
	}
	return a.registrar(a.cors(mux))
}

// ---------- middleware ----------

type gravador struct {
	http.ResponseWriter
	status int
}

func (g *gravador) WriteHeader(s int) { g.status = s; g.ResponseWriter.WriteHeader(s) }

// registrar: uma linha por requisição, sem corpo nem tokens (ARCHITECTURE.md §5).
func (a *API) registrar(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ini := time.Now()
		g := &gravador{w, 200}
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("pânico", "erro", rec, "rota", r.URL.Path)
				escrever(g, 500, map[string]any{"erro": servico.Erro{Codigo: "ERRO_INTERNO", Mensagem: "Erro interno."}})
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				slog.Info("http", "metodo", r.Method, "rota", r.URL.Path, "status", g.status, "ms", time.Since(ini).Milliseconds())
			}
		}()
		h.ServeHTTP(g, r)
	})
}

func (a *API) cors(h http.Handler) http.Handler {
	if !a.Dev {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o == "http://localhost:5173" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Requested-With")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
			if r.Method == http.MethodOptions {
				w.WriteHeader(204)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

func (a *API) autenticado(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RN-AUT-03: proteção CSRF para escritas
		if r.Method != http.MethodGet && r.Header.Get("X-Requested-With") != "financas" {
			falhar(w, r, &servico.Erro{Status: 403, Codigo: "CABECALHO_AUSENTE", Mensagem: "Requisição sem o cabeçalho X-Requested-With."})
			return
		}
		c, _ := r.Cookie(cookieSessao)
		tok := ""
		if c != nil {
			tok = c.Value
		}
		se, err := a.S.ValidarSessao(r.Context(), tok)
		if err != nil {
			falhar(w, r, err)
			return
		}
		if se.Tipo == "painel" && r.Method != http.MethodGet {
			falhar(w, r, &servico.Erro{Status: 403, Codigo: "SOMENTE_LEITURA", Mensagem: "Sessão somente leitura."})
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), chaveCtx{}, se)))
	})
}

// ---------- autenticação ----------

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Requested-With") != "financas" {
		falhar(w, r, &servico.Erro{Status: 403, Codigo: "CABECALHO_AUSENTE", Mensagem: "Requisição sem o cabeçalho X-Requested-With."})
		return
	}
	var e struct{ Login, Senha string }
	if !ler(w, r, &e) {
		return
	}
	tok, u, err := a.S.Login(r.Context(), e.Login, e.Senha)
	if err != nil {
		falhar(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieSessao, Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: 30 * 24 * 3600})
	escrever(w, 200, u)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	a.S.Logout(r.Context(), sessao(r).ID)
	http.SetCookie(w, &http.Cookie{Name: cookieSessao, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(204)
}

func (a *API) trocarSenha(w http.ResponseWriter, r *http.Request) {
	var e struct {
		Atual string `json:"atual"`
		Nova  string `json:"nova"`
	}
	if !ler(w, r, &e) {
		return
	}
	if err := a.S.TrocarSenha(r.Context(), sessao(r), e.Atual, e.Nova); err != nil {
		falhar(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// ---------- adaptadores genéricos ----------

func lista[T any](f func(context.Context) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { responder(w, r)(f(r.Context())) }
}

func criar[E any](f func(context.Context, int64, E) (int64, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var e E
		if !ler(w, r, &e) {
			return
		}
		novo, err := f(r.Context(), uid(r), e)
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 201, map[string]int64{"id": novo})
	}
}

func atualizar[E any](f func(context.Context, int64, int64, E) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var e E
		if !ler(w, r, &e) {
			return
		}
		if err := f(r.Context(), uid(r), id(r), e); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	}
}

func acao(f func(context.Context, int64, int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := f(r.Context(), uid(r), id(r)); err != nil {
			falhar(w, r, err)
			return
		}
		w.WriteHeader(204)
	}
}

func responder(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(v any, err error) {
		if err != nil {
			falhar(w, r, err)
			return
		}
		escrever(w, 200, v)
	}
}

func id(r *http.Request) int64 { return inteiro(r.PathValue("id")) }

func inteiro(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

func ler(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		falhar(w, r, &servico.Erro{Status: 400, Codigo: "JSON_INVALIDO", Mensagem: "Corpo da requisição inválido."})
		return false
	}
	return true
}

// lerArquivo lê o campo "arquivo" de um multipart com limite de 5 MB (413 acima).
func lerArquivo(w http.ResponseWriter, r *http.Request) ([]byte, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, servico.TamanhoMaxArquivo+64<<10)
	if err := r.ParseMultipartForm(servico.TamanhoMaxArquivo + 64<<10); err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			falhar(w, r, &servico.Erro{Status: 413, Codigo: "ARQUIVO_GRANDE", Mensagem: "O arquivo passa de 5 MB."})
			return nil, "", false
		}
		falhar(w, r, &servico.Erro{Status: 400, Codigo: "ARQUIVO_INVALIDO", Mensagem: "Envie o arquivo no campo 'arquivo'."})
		return nil, "", false
	}
	f, h, err := r.FormFile("arquivo")
	if err != nil {
		falhar(w, r, &servico.Erro{Status: 400, Codigo: "ARQUIVO_INVALIDO", Mensagem: "Envie o arquivo no campo 'arquivo'."})
		return nil, "", false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, servico.TamanhoMaxArquivo+1))
	if err != nil || len(b) > servico.TamanhoMaxArquivo {
		falhar(w, r, &servico.Erro{Status: 413, Codigo: "ARQUIVO_GRANDE", Mensagem: "O arquivo passa de 5 MB."})
		return nil, "", false
	}
	return b, h.Filename, true
}

func escrever(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func falhar(w http.ResponseWriter, r *http.Request, err error) {
	var e *servico.Erro
	if errors.As(err, &e) {
		st := e.Status
		if st == 0 {
			st = 400
		}
		escrever(w, st, map[string]any{"erro": e})
		return
	}
	slog.Error("erro interno", "rota", r.URL.Path, "erro", err)
	escrever(w, 500, map[string]any{"erro": servico.Erro{Codigo: "ERRO_INTERNO", Mensagem: "Erro interno."}})
}

// spa serve os arquivos estáticos com fallback para index.html.
func spa(web fs.FS) http.Handler {
	arquivos := http.FileServer(http.FS(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if f, err := web.Open(p); err == nil {
				f.Close()
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				arquivos.ServeHTTP(w, r)
				return
			}
		}
		idx, err := fs.ReadFile(web, "index.html")
		if err != nil {
			http.Error(w, "frontend não compilado (rode make web)", 404)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(idx)
	})
}
