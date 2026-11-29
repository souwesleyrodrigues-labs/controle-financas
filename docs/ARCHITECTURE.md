# Arquitetura

## 1. Visão geral

```mermaid
flowchart LR
  subgraph LAN[Rede Wi-Fi doméstica]
    T[Tablet - painel] -->|HTTP :8080| S
    C[Celulares] -->|HTTP :8080| S
    TV[Navegador da TV] -->|HTTP :8080| S
    subgraph S[Galaxy S10+ / Termux]
      R[runit / termux-services] --> B[financas-server<br/>API + SPA embutida + agenda]
      B --> DB[(financas.db<br/>SQLite WAL)]
      B --> BK[backups/]
    end
  end
  BK -.Syncthing / download, criptografado.-> PC[Cópia externa]
```

Um único processo, `financas-server`, cumpre todas as funções:

1. Serve a API REST em `/api/v1/*`.
2. Serve o frontend estático (SPA), com fallback para `index.html`.
3. Executa a agenda interna: recorrências e backups.

O banco é um arquivo no diretório privado do Termux e nunca fica exposto na rede.

## 2. Pilha

| Camada | Escolha |
|---|---|
| Linguagem do backend | Go, versão estável mais recente (mínimo 1.22) |
| HTTP | `net/http` (ServeMux com padrões `GET /api/v1/receitas/{id}`) |
| Banco | SQLite 3 via `modernc.org/sqlite`, driver `"sqlite"` |
| Frontend | React 18+ / TS / Vite / Tailwind / shadcn/ui |
| Dados no frontend | TanStack Query (cache e refetch). Sem store global. |
| Formulários | React Hook Form + Zod |
| Gráficos | Recharts |
| Execução | Termux + runit + Termux:Boot |

## 3. Estrutura de diretórios

```text
financas/
├── AGENTS.md
├── Makefile                      # alvos: web, build, build-arm64, test, test-web, e2e, deploy
├── go.mod / go.sum
├── cmd/financas-server/main.go   # subcomandos: serve, migrate, init, criar-usuario,
│                                 #   reset-senha, backup, restaurar, gerar-recorrencias
├── internal/
│   ├── config/        # leitura do config.env (FIN_*)
│   ├── relogio/       # interface Relogio { Agora() time.Time; Hoje() datas.Data }
│   ├── dinheiro/      # Centavos, ParseBRL, FormatBRL, Ratear, MulRatio, MediaInteira
│   ├── datas/         # Data (civil), Competencia, AddMeses, DiaClamp, UltimoDia
│   ├── db/            # Abrir(), pragmas, migrador, migrations/*.sql (embed)
│   ├── dominio/       # regras PURAS: sem SQL, sem HTTP, sem relógio global
│   │   ├── cartao/        # ciclo de fatura, primeira fatura, parcelamento, status, estorno
│   │   ├── recorrencia/   # ocorrências de um modelo em um intervalo
│   │   ├── projecao/      # cenários e fórmulas
│   │   ├── divisao/       # modelos de divisão
│   │   ├── indicadores/   # KPIs do dashboard e reserva
│   │   └── metas/
│   ├── importacao/    # csv, ofx, normalizar, impressao, detectar, conciliar, sugerir
│   ├── repo/          # SQL por agregado; WithTx(ctx, fn)
│   ├── servico/       # casos de uso: validação + transação + auditoria
│   ├── auth/          # bcrypt, sessões, limitador de tentativas
│   ├── api/           # rotas, handlers, DTOs, middleware, erros
│   ├── agenda/        # tarefas periódicas (ticker de 1 min)
│   ├── backup/        # VACUUM INTO, retenção, criptografia age, restauração
│   ├── seed/          # categorias de receita por usuário, contas padrão
│   └── webui/         # embed.go + dist/ (gerado pelo build do frontend)
├── web/
│   ├── index.html, vite.config.ts, tailwind.config.ts, package.json
│   └── src/
│       ├── api/          # cliente.ts (fetch), tipos.ts (espelho dos contratos), hooks por módulo
│       ├── lib/          # dinheiro.ts, datas.ts, formatos.ts, cn.ts
│       ├── componentes/  # ui/ (shadcn), layout/, graficos/, formularios/, indicadores/
│       ├── paginas/      # uma pasta por rota
│       ├── contexto/     # PreferenciasContext (tema, ocultarValores, escala)
│       └── main.tsx, App.tsx, rotas.tsx
├── e2e/                  # Playwright
├── scripts/
│   ├── deploy.sh         # build-arm64 + scp + sv restart
│   └── termux/           # instalar.sh, run do serviço, script de boot, coletar-info.sh
└── docs/
```

## 4. Camadas e regras de dependência

```text
api  →  servico  →  dominio   (puro)
             ↘    repo  →  db
```

- **`dominio`** não importa `repo`, `api`, `db` nem `time.Now()`. Recebe `hoje` como parâmetro. É a camada mais testada.
- **`repo`** contém apenas SQL e mapeamento. Não tem regra de negócio. Toda leitura filtra `excluido_em IS NULL`, salvo na listagem da lixeira.
- **`servico`** valida, abre a transação (`repo.WithTx`), chama o domínio, persiste e grava a `auditoria` na **mesma** transação.
- **`api`** decodifica, chama o serviço e codifica. Não tem SQL nem regra.
- O **frontend nunca calcula** totais, saldos, parcelas, divisões ou projeções. Só formata o que a API devolve.

## 5. Convenções do backend

- **JSON:** campos em `snake_case`. Valores em `*_centavos` (inteiro). Datas `"AAAA-MM-DD"`. Competência `"AAAA-MM"`. Percentuais em `*_bp`.
- **Erro padrão:** `{"erro":{"codigo":"COMPRA_FATURA_FECHADA","mensagem":"...","campos":{"valor":"..."}}}`. HTTP 400 validação · 401 sem sessão · 403 somente leitura · 404 · 409 conflito/regra · 413 arquivo grande · 500. A lista completa de códigos fica em `API_CONTRACTS.md`.
- **Paginação:** `?pagina=1&por_pagina=50` (máximo 200). Resposta `{itens, total, pagina, por_pagina}`.
- **Transações:** toda escrita que toca mais de uma linha usa `WithTx`.
- **Relógio:** sempre `relogio.Relogio`. Nos testes, usar `RelogioFixo`.
- **SQLite:** a conexão abre com `_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)` e `db.SetMaxOpenConns(1)`.
- **Logs:** `slog`, nível INFO, uma linha por requisição (método, rota, status, duração). Nunca registrar senha, token ou corpo de requisição.

## 6. Agenda interna (`internal/agenda`)

| Tarefa | Quando | Idempotente por |
|---|---|---|
| Gerar recorrências (RN-RCR) | Na inicialização e diariamente às 00:05 (America/Sao_Paulo) | Índices únicos `(recorrencia_id, recorrencia_competencia)` |
| Backup diário (ADR-015) | 03:00, e na inicialização se o último tiver mais de 24 h | Nome do arquivo com data |
| Limpar sessões expiradas | Diariamente às 04:00 | — |
| Purgar lixeira com mais de 30 dias | Diariamente às 04:10 | — |
| Snapshot automático de projeção | Na primeira chamada de projeção de cada mês | Índice único |

## 7. Frontend

### 7.1 Mapa de rotas

| Rota | Página |
|---|---|
| `/login` | Login |
| `/` | Dashboard |
| `/receitas` | Lista, filtros e formulário (drawer) |
| `/despesas` | Lista, filtros e formulário. A opção "Cartão de crédito" envia para compras de cartão. |
| `/cartoes` · `/cartoes/:id` · `/cartoes/:id/faturas/:competencia` | Cartões, faturas, detalhe da fatura |
| `/importacoes` · `/importacoes/nova` · `/importacoes/:id` | Histórico, upload, revisão |
| `/projecoes` | 30 dias, 3, 6 e 12 meses por cenário |
| `/divisao` | Divisão familiar |
| `/metas` | Metas e reserva |
| `/orcamentos` | Planejado × executado |
| `/relatorios/:tipo` | Relatórios com filtros e CSV |
| `/configuracoes/*` | Contas, categorias, recorrências, senha, dispositivos do painel, sistema/backup, lixeira |
| `/painel` | Modo painel em tela cheia (tablet). `?escala=tv` para TV. |

### 7.2 Layout responsivo

- **Abaixo de 768 px (celular):** navegação inferior com 5 itens (Início, Despesas, **+** lançamento rápido, Cartões, Mais).
- **De 768 a 1279 px (tablet):** barra lateral recolhida com ícones.
- **A partir de 1280 px:** barra lateral expandida.
- **`/painel`:** grade 12 colunas, sem navegação, KPIs com fonte ≥ 40 px, atualização automática a cada 5 min (`refetchInterval: 300000`), botão de tela cheia (Fullscreen API). `?escala=tv` multiplica a escala tipográfica por 1,5.

### 7.3 Identidade visual (decidida, não interpretar)

- **Tipografia:** Inter (via `@fontsource-variable/inter`, sem CDN), `font-variant-numeric: tabular-nums` em todo valor.
- **Base neutra:** `slate`. Receitas `emerald-600`. Despesas `rose-600`. Previsto `amber-500`. Estimado `sky-500`.
- **Cores dos usuários:** `usuarios.cor` (padrão Wesley `#0D9488`, Marília `#7C3AED`).
- **Semântica dos gráficos:** realizado = preenchimento sólido · previsto = sólido a 50% de opacidade · estimado = contorno tracejado. Em todo gráfico com estimativa aparece a legenda "Estimado — não garantido".
- **Temas:** claro e escuro (classe `dark` do Tailwind), com preferência salva em `localStorage`.
- **Ocultar valores:** controlado pelo `PreferenciasContext`. Substitui todo valor monetário por `R$ •••••` via o componente único `<Valor centavos={...}/>`. É proibido formatar dinheiro fora desse componente ou de `lib/dinheiro.ts`.

### 7.4 Regras obrigatórias do frontend

1. Dinheiro chega e sai em centavos. Na entrada, `parseBRL("1.234,56") → 123456`, por string e **nunca com `parseFloat`**.
2. Nunca usar `new Date("AAAA-MM-DD")`, que interpreta como UTC e erra o dia no Brasil. Usar `lib/datas.ts` (`parseData`, `formatarData → DD/MM/AAAA`).
3. Não usar APIs que exigem contexto seguro: `crypto.randomUUID`, Clipboard API, service worker.
4. Todas as chamadas passam por `api/cliente.ts` (`credentials: 'same-origin'`, cabeçalho `X-Requested-With: financas`). Respostas 401 redirecionam para `/login`.
5. Hooks por módulo (`useReceitas`, `useCriarReceita`...) com chaves de query documentadas em `API_CONTRACTS.md`. Toda mutação invalida as chaves listadas no contrato.

## 8. Configuração (`~/financas/config.env`)

| Variável | Padrão | Uso |
|---|---|---|
| `FIN_ENDERECO` | `0.0.0.0:8080` | Escuta HTTP |
| `FIN_DB` | `~/financas/dados/financas.db` | Arquivo do banco |
| `FIN_BACKUP_DIR` | `~/financas/backups` | Backups locais |
| `FIN_BACKUP_EXTERNO_DIR` | `~/financas/backups-externos` | Pasta sincronizada (cópias `.age`) |
| `FIN_BACKUP_SENHA` | (obrigatória) | Passphrase do `age` |
| `FIN_FUSO` | `America/Sao_Paulo` | Fuso do relógio |
| `FIN_MODO` | `producao` | `desenvolvimento` libera CORS para `localhost:5173` |

O arquivo deve ter permissão `600`. Nenhuma credencial fica no código.

## 9. Orçamento de recursos

| Recurso | Meta |
|---|---|
| Memória do processo em repouso | ≤ 60 MB RSS (limite de alerta: 150 MB) |
| CPU em repouso | ~0% |
| Dashboard | ≤ 300 ms com 5 anos de dados (~20 mil lançamentos) |
| Binário | ≤ 40 MB |

## 10. Build e deploy (resumo; detalhes em `DEPLOYMENT.md`)

1. `make web`: `vite build` gera `internal/webui/dist/`.
2. `make build-arm64`: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w -X main.versao=$(git describe)" -o dist/financas-server ./cmd/financas-server`.
3. `make deploy`: `scp -P 8022` para o aparelho, troca atômica do binário, `sv restart financas`, verificação em `/api/v1/saude`.
