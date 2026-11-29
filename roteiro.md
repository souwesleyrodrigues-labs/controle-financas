# Entrega 1 de 5: Partes 1 a 4 (diagnóstico, arquitetura, banco de dados e regras de negócio)

Nesta conversa não tenho acesso ao repositório nem como gravar arquivos. Por isso, cada bloco abaixo corresponde a um arquivo do repositório e pode ser salvo como está, no caminho indicado no cabeçalho.

**Plano das entregas.** A especificação inteira não cabe em uma única resposta, então ela foi dividida assim:

| Entrega | Conteúdo | Arquivos |
|---|---|---|
| **1 (esta)** | Partes 1 a 4 | `docs/AUDITORIA.md`, `docs/DECISIONS.md`, `docs/ARCHITECTURE.md`, `docs/DATABASE.md`, `docs/BUSINESS_RULES.md` |
| 2 | Partes 5 e 6 | `docs/API_CONTRACTS.md`, `docs/TESTING.md` (todos os casos financeiros com valores) |
| 3 | Partes 7 e 9 | `AGENTS.md`, `docs/IMPLEMENTATION_PLAN.md` (com protocolo de execução), `docs/DEPLOYMENT.md` (prova de conceito no S10+), `docs/BACKUP.md` |
| 4 a N | Parte 8 | `docs/TASKS/TASK-xxx.md` com o prompt do Cursor, entregues por fase |
| Final | Parte 10 | Checklist de conclusão |

---

> **Arquivo:** `docs/AUDITORIA.md`

# Auditoria do projeto existente

## 1. Limitação registrada

O repositório não foi disponibilizado durante o planejamento. A tabela da seção 3 é **presumida** a partir do padrão de projetos gerados pelo Lovable e **precisa ser substituída pela auditoria real** (seção 4) antes do início da Fase 02.

Enquanto isso, a arquitetura deste documento serve como **arquitetura de referência**. Ela foi escolhida de propósito para coincidir com a pilha que o Lovable costuma gerar (Vite, React, TypeScript, Tailwind, shadcn/ui, TanStack Query e Recharts). Assim, quase todo o frontend existente pode ser reaproveitado.

## 2. Padrão típico de um projeto Lovable (premissa)

- Vite + React + TypeScript, com `src/components/ui/*` (shadcn/ui) e Tailwind.
- React Router e TanStack Query.
- `src/integrations/supabase/client.ts` e `types.ts`.
- Pasta `supabase/` com `migrations/`, `functions/` e `config.toml`.
- `.env` contendo `VITE_SUPABASE_URL` e `VITE_SUPABASE_PUBLISHABLE_KEY`.
- Plugin `lovable-tagger` no `vite.config.ts`.
- Lockfile `bun.lockb` e/ou `package-lock.json`.

## 3. Classificação presumida

Legenda da situação: 1 = funcional · 2 = parcial · 3 = visual com dados fictícios · 4 = inexistente · 5 = inadequada para a arquitetura.

| Componente | Situação | Problema | Ação recomendada |
|---|---|---|---|
| Build Vite + TS | 1 | Plugin `lovable-tagger` e build na raiz | Reaproveitar. Mover para `web/` e remover `lovable-tagger`. |
| Tailwind + shadcn/ui | 1 | — | Reaproveitar integralmente. |
| Layout, páginas e navegação | 3 | Dados fictícios | Reaproveitar o visual e trocar os dados pelos hooks da API (`web/src/api`). |
| Gráficos (Recharts) | 3 | Números aleatórios ou fixos | Reaproveitar os componentes e alimentá-los pelos endpoints de relatório. |
| Rotas | 2 | Rotas diferentes do mapa oficial | Ajustar ao mapa de `ARCHITECTURE.md` §7.1. |
| Autenticação Supabase | 5 | Depende de serviço externo | Substituir pela sessão do backend Go (ADR-010). |
| Banco Supabase/Postgres e RLS | 5 | Externo e superdimensionado | Substituir por SQLite. As migrations antigas servem só como referência de campos. |
| `integrations/supabase/*` | 5 | Acoplamento | Remover depois que todas as telas usarem `web/src/api`. |
| Edge Functions | 5 | Externo | Reimplementar no Go apenas se houver lógica útil. |
| Supabase Storage | 5 | Desnecessário | Remover. O upload de extrato é processado em memória. |
| Cálculos financeiros no frontend | 5 | Fonte de divergência | Mover para o backend. O frontend só formata. |
| Formulários | 2 | Validação incompleta | Reaproveitar com React Hook Form + Zod alinhados aos contratos. |
| Variáveis de ambiente | 5 | Chaves do Supabase | Remover. O frontend usa a API relativa `/api/v1` e não precisa de `.env`. |
| Backend próprio | 4 | — | Criar (Go). |
| Testes | 4 | — | Criar (ver `TESTING.md`). |

**O que será reaproveitado:** design system, componentes visuais, páginas como layout, configuração Tailwind/TS e componentes de gráfico.

**O que será substituído:** toda camada de dados, autenticação e cálculo.

## 4. Coleta para a auditoria real

Rodar na raiz do repositório e enviar a saída, mascarando segredos:

```bash
git log --oneline | head -20
find . -path ./node_modules -prune -o -type f -print | grep -v '^./.git/' | head -300
cat package.json
cat vite.config.* tsconfig*.json 2>/dev/null
ls -R supabase 2>/dev/null | head -80
grep -rln "supabase" src | sort
grep -rlnE "mock|fake|faker|Math\.random|dados(Ficticios|Mock)" src | sort
cat src/App.tsx src/main.tsx
ls src/pages src/components src/hooks src/lib 2>/dev/null
sed 's/=.*/=***/' .env* 2>/dev/null
```

Com essa saída, esta tabela será reescrita e as tarefas da Fase 00 serão ajustadas. **Nenhuma tarefa de frontend deve reconstruir um componente marcado como 1.**

---

> **Arquivo:** `docs/DECISIONS.md`

# Registro de decisões arquiteturais (ADR)

Regra: uma decisão só muda se este arquivo for atualizado **antes** da implementação. O executor nunca altera uma ADR.

| ID | Decisão | Justificativa | Alternativas descartadas | Depende da prova de conceito? |
|---|---|---|---|---|
| ADR-001 | Execução **nativa no Termux**, sem containers | Docker exige root e recursos do kernel indisponíveis em Android sem root. O binário Go estático roda direto. | Docker/Compose (inviável), proot-distro com Ubuntu (sobrecarga e mais pontos de falha) | Sim (PoC-1) |
| ADR-002 | **Backend em Go**, só biblioteca padrão `net/http` com roteamento por método e padrão (Go ≥ 1.22). **Binário único** que serve API e SPA embutida (`embed.FS`) | Um processo, ~20–40 MB de RAM, deploy por cópia de um arquivo | Node/Express (mais memória, runtime no aparelho), chi/gin/echo (desnecessários), nginx separado (processo extra) | Não |
| ADR-003 | **SQLite** com driver `modernc.org/sqlite` (Go puro, **sem CGO**), modo WAL, `SetMaxOpenConns(1)` | Dois usuários. Sem servidor de banco. Arquivo único fácil de copiar. Uma conexão elimina `SQLITE_BUSY`. | PostgreSQL (servidor desnecessário), `mattn/go-sqlite3` (exige CGO e NDK), `ncruces/go-sqlite3` (menos difundido) | Sim (PoC-2) |
| ADR-004 | Compilação cruzada `CGO_ENABLED=0 GOOS=linux GOARCH=arm64` na máquina de desenvolvimento, com **`import _ "time/tzdata"`** | O Android não tem `/usr/share/zoneinfo`. Sem tzdata embutido, `America/Sao_Paulo` falha. O binário estático linux/arm64 roda no kernel Android. | Compilar no aparelho (`pkg install golang`): mantido como plano B | Sim (PoC-1) |
| ADR-005 | **Frontend:** React + TypeScript + Vite + Tailwind + shadcn/ui + React Router + TanStack Query + React Hook Form + Zod + Recharts + date-fns (ptBR) + lucide-react + sonner | Coincide com a pilha do Lovable e maximiza o reaproveitamento | Next.js (SSR desnecessário), Redux/Zustand (o estado do servidor fica no TanStack Query) | Não |
| ADR-006 | Dinheiro em **centavos `INTEGER` (int64)**. Percentuais em **pontos-base** (10000 = 100%) | Precisão exata, sem ponto flutuante | `REAL`/float (perde precisão), `DECIMAL` em texto (complexo) | Não |
| ADR-007 | Datas civis em `TEXT 'AAAA-MM-DD'`, competência em `TEXT 'AAAA-MM'`, instantes em `TEXT` RFC3339 UTC. **"Hoje" é sempre calculado no Go em America/Sao_Paulo.** Proibido `date('now')` em regra de negócio no SQL. | O fuso do Termux pode estar em UTC. Datas civis não têm fuso. | Unix timestamps (ambíguos para datas civis) | Não |
| ADR-008 | **Competência = mês em que o valor impacta o caixa da família.** Para cartão, a competência da parcela é o mês de **vencimento da fatura**. | É como a família planeja ("quanto sai este mês"). Unifica despesas, parcelas e projeções. | Competência pela data da compra (desalinha do caixa) | Não |
| ADR-009 | Compra no cartão **não é despesa**: gera parcelas. **Pagamento de fatura não é despesa. Transferência não é receita nem despesa.** A única fonte de gastos é a view `v_gastos`. | Elimina dupla contabilização na origem | Tabela única de lançamentos em partidas dobradas (correta, mas complexa demais para o executor) | Não |
| ADR-010 | Sessão no servidor com cookie `HttpOnly` + `SameSite=Strict`, senha com **bcrypt (custo 12)**. Sem e-mail: redefinição pelo cônjuge (confirmando a própria senha) ou por CLI no aparelho. | Proporcional ao ambiente doméstico | JWT (revogação ruim), OAuth/IdP (excessivo), argon2 (mais memória, ganho irrelevante aqui) | Não |
| ADR-011 | **Instância única de família** (tabela `familia` com uma linha). Sem `familia_id` nas tabelas. | Requisito real: uma família | Multi-tenant (complexidade sem uso) | Não |
| ADR-012 | Exclusão lógica (`excluido_em`) com lixeira de 30 dias e tabela `auditoria` simples gravada na mesma transação | Proteção contra exclusão acidental e histórico | Event sourcing e trilhas sofisticadas (excessivo) | Não |
| ADR-013 | Supervisão por **termux-services (runit)** + **Termux:Boot** + `termux-wake-lock`. Termux instalado pelo **F-Droid ou GitHub**, nunca pela Play Store. | Reinício automático de processo, logs rotacionados, partida no boot | cron/nohup (sem supervisão), app Android nativo (escopo maior) | Sim (PoC-3/4) |
| ADR-014 | Porta **8080**. IP fixo por **reserva DHCP no roteador**. Nome amigável via DNS do roteador (se suportar). mDNS só como experimento opcional. | Sem root não é possível abrir porta < 1024. mDNS no Android é instável com a tela desligada. | Porta 80 (exige root), mDNS como requisito | Sim (PoC-5) |
| ADR-015 | Backup por `VACUUM INTO` (online e consistente) diariamente às 03:00. Retenção de 30 diárias + 12 mensais. **Cópia externa criptografada com `age` (passphrase)**, sincronizada por Syncthing ou baixada pela UI. | O celular é um ponto único de falha | Cópia do arquivo com o banco aberto (pode corromper) | Não |
| ADR-016 | **HTTP sem TLS na v1**, apenas na LAN | Certificados em LAN são trabalhosos. O risco é mitigado pela WPA2/WPA3. | HTTPS autoassinado (avisos em todos os aparelhos e TV), Tailscale (futuro) | Não |
| ADR-017 | Importação de **CSV com mapeamento de colunas por cartão** e de **OFX** com parser próprio tolerante. **Um arquivo = uma fatura.** PDF fora da v1. | Os bancos ainda não foram informados. O mapeamento cobre qualquer layout. | Parsers fixos por banco, PDF (frágil) | Não |
| ADR-018 | Categorização por **regras determinísticas** (padrão de texto → categoria) com aprendizado pelas correções | Previsível e testável. Sem serviço externo. | IA/LLM externa (dados financeiros saindo de casa) | Não |
| ADR-019 | Recorrências **materializadas até o mês seguinte ao atual**. Meses posteriores são calculados virtualmente nas projeções. | Evita poluir o banco e permite editar o modelo | Gerar 12 meses à frente | Não |
| ADR-020 | Projeções **calculadas sob demanda**. Snapshot mensal imutável só para comparação "projetado × realizado". | Projeção nunca vira dado. Evita alterações incorretas. | Projeção persistida e editável | Não |
| ADR-021 | **Painel e TV** acessam com **token de dispositivo somente leitura** (sessão `painel`), revogável | Digitar senha na TV é inviável | Login normal na TV | Não |
| ADR-022 | **Sem service worker / PWA offline.** Apenas manifest e "Adicionar à tela inicial". | Service worker exige contexto seguro (HTTPS) | — | Não |
| ADR-023 | Migrations próprias, **somente avanço**, SQL embutido, com checksum e backup automático antes de migrar | Uma tabela de controle, sem dependência extra | golang-migrate (dependência desnecessária) | Não |
| ADR-024 | Testes: `go test` (unitário, integração com SQLite temporário, API com `httptest`), Vitest + Testing Library, Playwright **só na máquina de desenvolvimento** | Cobertura proporcional | Rodar E2E no celular | Não |
| ADR-025 | Logs em `log/slog` (texto) na saída padrão, capturados e rotacionados pelo `svlogd` | Zero configuração | Arquivo de log próprio | Não |

## Dependências autorizadas (lista fechada)

Qualquer outra dependência exige atualização desta lista antes de ser usada.

- **Go:** `modernc.org/sqlite`, `golang.org/x/crypto` (bcrypt), `golang.org/x/text` (codificação ISO-8859-1 e remoção de acentos), `filippo.io/age`. Todo o resto vem da biblioteca padrão.
- **Web:** `react`, `react-dom`, `react-router-dom`, `@tanstack/react-query`, `react-hook-form`, `zod`, `@hookform/resolvers`, `recharts`, `date-fns`, `lucide-react`, `sonner`, `clsx`, `tailwind-merge`, `class-variance-authority`, pacotes `@radix-ui/*` gerados pelo shadcn, `@fontsource-variable/inter`.
- **Web (desenvolvimento):** `typescript`, `vite`, `@vitejs/plugin-react`, `tailwindcss`, `vitest`, `jsdom`, `@testing-library/react`, `@testing-library/user-event`, `@playwright/test`, `eslint`.

## Conflitos de requisitos e resoluções

| # | Conflito | Resolução |
|---|---|---|
| C-01 | URL `http://financas.local` exige porta 80 e mDNS | Sem root não há porta 80. URL oficial: `http://<IP-reservado>:8080`. Nome amigável opcional `http://financas.lan:8080` via DNS do roteador. Atalho na tela inicial de cada aparelho. |
| C-02 | "Acesso com tela desligada" × gerenciamento de energia do Android | wake-lock, bateria "Irrestrita", "Apps nunca em suspensão" e ajuste do phantom process killer. Validado na PoC-3. |
| C-03 | "Sessões protegidas" sem HTTPS | Cookie `HttpOnly`/`SameSite=Strict`, rede WPA2+, nenhuma porta na internet. Risco documentado. |
| C-04 | Recuperação de senha sem e-mail | Cônjuge redefine (confirmando a própria senha) ou CLI `financas-server reset-senha`. |
| C-05 | "Limite disponível" como campo de cadastro | É **calculado** (RN-CAR-09). Não é editável. |
| C-06 | Responsável pela compra × quem paga a fatura | A compra é atribuída a `pago_por_usuario_id` (padrão: titular). Se outra pessoa pagar a fatura, o acerto é registrado como transferência `acerto_divisao`. |
| C-07 | Importar 3 meses de histórico × faturas já pagas fora do sistema | `cartoes.competencia_inicio_controle`: faturas anteriores contam como quitadas e entram nos relatórios, mas não em pendências. |
| C-08 | Painel na TV × autenticação | Token de dispositivo somente leitura (ADR-021). |
| C-09 | PWA × HTTP | Sem modo offline (ADR-022). |
| C-10 | Navegador da TV possivelmente antigo | Build com `target: 'es2019'`. Validar no aparelho (pendência P-08). |

## Premissas provisórias e pendências

| ID | Premissa provisória | Como confirmar | Decisão afetada |
|---|---|---|---|
| P-01 | CPU 64 bits (`arm64-v8a`) | `uname -m` → `aarch64`. `getprop ro.product.cpu.abi` | ADR-004 |
| P-02 | Android 12 / One UI 4.x (última versão conhecida do S10+) | `getprop ro.build.version.release` e `getprop ro.build.version.sdk` (31 = Android 12) | Comandos do phantom process killer |
| P-03 | RAM ≥ 8 GB. Orçamento do app ≤ 150 MB RSS | `grep MemTotal /proc/meminfo` | Nenhuma (folga ampla) |
| P-04 | ≥ 5 GB livres | `df -h $HOME` | Retenção de backups |
| P-05 | Roteador permite reserva DHCP | Painel do roteador | ADR-014 (plano B: IP estático no Android) |
| P-06 | Roteador resolve nomes locais | Painel do roteador | Nome amigável |
| P-07 | Bancos e formatos de exportação dos cartões | Exemplos de arquivos (com valores mascarados) | Layouts pré-configurados |
| P-08 | Modelo e navegador da TV | Abrir `/api/v1/saude` na TV | C-10 |
| P-09 | Sistema da máquina de desenvolvimento (Linux/macOS/WSL) | Informar | Makefile/scripts (Windows exige WSL) |
| P-10 | Existe repositório Lovable | Auditoria §4 | Fase 00 |

---

> **Arquivo:** `docs/ARCHITECTURE.md`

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

---

> **Arquivo:** `docs/DATABASE.md`

# Banco de dados

## 1. Convenções

- Nomes em português, `snake_case`, tabelas no plural.
- Chave primária `id INTEGER PRIMARY KEY`.
- **Dinheiro:** `*_centavos INTEGER`. **Percentual:** `*_bp INTEGER`. **Booleano:** `INTEGER` 0/1 com `CHECK`.
- **Datas civis:** `TEXT` com `CHECK GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'`. **Competência:** `TEXT` com `GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'`. **Instantes:** `TEXT` RFC3339 UTC (`2026-11-17T23:32:00Z`).
- **Bloco de auditoria** (tabelas de domínio): `criado_por`, `atualizado_por`, `criado_em`, `atualizado_em`, `excluido_em`, `excluido_por`.
- **Valores derivados não são armazenados** (total de fatura, saldo, limite, progresso). São calculados por views ou consultas.
- **Data de lançamento** = `criado_em`.

## 2. Modelo conceitual

| Entidade | Descrição | Relações principais |
|---|---|---|
| Família | Configuração única (modelo de divisão) | — |
| Usuário | Wesley e Marília | 1:N sessões, receitas, cartões (titular) |
| Conta | Onde o dinheiro está (corrente, carteira, reserva...) | 1:N receitas recebidas, despesas pagas, pagamentos de fatura, transferências |
| Categoria | Classificação hierárquica (dois níveis) | 1:N subcategorias, lançamentos, orçamentos |
| Recorrência | Modelo que gera receitas, despesas ou compras | 1:N ocorrências geradas |
| Receita | Entrada de dinheiro (fixa ou variável) | N:1 usuário, categoria, conta |
| Despesa | Gasto pago fora do cartão de crédito | N:1 categoria, conta, pagador, beneficiário |
| Cartão | Cartão de crédito | 1:N faturas, compras |
| Fatura | Ciclo mensal do cartão (identidade: cartão + competência) | 1:N parcelas, pagamentos |
| Compra de cartão | Compra, estorno, encargo ou tarifa | 1:N parcelas (pelo menos 1) |
| Parcela | Fração da compra alocada a uma fatura | N:1 compra, fatura |
| Pagamento de fatura | Saída de caixa que quita a fatura (não é despesa) | N:1 fatura, conta |
| Transferência | Movimento entre contas (não é receita nem despesa) | N:1 conta origem/destino, meta |
| Meta | Objetivo financeiro | 1:N contribuições |
| Contribuição | Aporte (+) ou retirada (−) de meta | 0..1 transferência |
| Orçamento | Valor planejado por categoria raiz e competência | N:1 categoria |
| Layout de importação | Mapeamento de colunas CSV por cartão | 1:1 cartão |
| Importação | Arquivo enviado (uma fatura) | 1:N transações importadas |
| Transação importada | Linha normalizada e decisão do usuário | 0..1 compra gerada ou conciliada |
| Regra de categorização | Padrão → categoria | N:1 categoria |
| Snapshot de projeção | Projeção congelada para comparação | — |
| Auditoria | Histórico de alterações | N:1 usuário |
| Backup | Registro de backups | — |

## 3. Diagrama ER

```mermaid
erDiagram
  USUARIOS ||--o{ SESSOES : possui
  USUARIOS |o--o{ CONTAS : titular
  USUARIOS ||--o{ RECEITAS : responsavel
  USUARIOS ||--o{ CARTOES : titular
  CATEGORIAS |o--o{ CATEGORIAS : subcategoria
  CATEGORIAS ||--o{ RECEITAS : classifica
  CATEGORIAS ||--o{ DESPESAS : classifica
  CATEGORIAS ||--o{ COMPRAS_CARTAO : classifica
  CATEGORIAS ||--o{ ORCAMENTOS : planeja
  CATEGORIAS ||--o{ REGRAS_CATEGORIZACAO : sugere
  CONTAS |o--o{ RECEITAS : recebe
  CONTAS |o--o{ DESPESAS : paga
  CONTAS ||--o{ PAGAMENTOS_FATURA : debita
  CONTAS ||--o{ TRANSFERENCIAS : origem_destino
  RECORRENCIAS |o--o{ RECEITAS : gera
  RECORRENCIAS |o--o{ DESPESAS : gera
  RECORRENCIAS |o--o{ COMPRAS_CARTAO : gera
  CARTOES ||--o{ FATURAS : possui
  CARTOES ||--o{ COMPRAS_CARTAO : registra
  CARTOES ||--o| LAYOUTS_IMPORTACAO : usa
  CARTOES ||--o{ IMPORTACOES : recebe
  COMPRAS_CARTAO ||--|{ PARCELAS_CARTAO : divide
  FATURAS ||--o{ PARCELAS_CARTAO : agrupa
  FATURAS ||--o{ PAGAMENTOS_FATURA : quitada_por
  IMPORTACOES ||--|{ TRANSACOES_IMPORTADAS : contem
  TRANSACOES_IMPORTADAS }o--o| COMPRAS_CARTAO : gera_ou_concilia
  METAS ||--o{ CONTRIBUICOES_META : recebe
  CONTRIBUICOES_META |o--o| TRANSFERENCIAS : movimenta
  USUARIOS ||--o{ AUDITORIA : registra
```

## 4. Modelo lógico/relacional e dicionário de dados

O DDL abaixo é a **migration `0001_inicial.sql`** e deve ser reproduzido **exatamente**. Os comentários `--` formam o dicionário de dados.

```sql
-- ===================== FAMÍLIA E ACESSO =====================
CREATE TABLE familia (
  id                    INTEGER PRIMARY KEY CHECK (id = 1),            -- instância única
  nome                  TEXT    NOT NULL,
  divisao_modelo        TEXT    NOT NULL DEFAULT 'proporcional'
                        CHECK (divisao_modelo IN ('igualitaria','proporcional','personalizada')),
  divisao_base_renda    TEXT    NOT NULL DEFAULT 'media_3m'
                        CHECK (divisao_base_renda IN ('mes','media_3m')),  -- RN-DIV-02
  meses_media_historica INTEGER NOT NULL DEFAULT 6 CHECK (meses_media_historica BETWEEN 3 AND 12), -- RN-PRJ
  criado_em             TEXT    NOT NULL,
  atualizado_em         TEXT    NOT NULL
);

CREATE TABLE usuarios (
  id                       INTEGER PRIMARY KEY,
  nome                     TEXT    NOT NULL,
  login                    TEXT    NOT NULL UNIQUE COLLATE NOCASE,
  senha_hash               TEXT    NOT NULL,                              -- bcrypt custo 12
  cor                      TEXT    NOT NULL DEFAULT '#0D9488',
  divisao_personalizada_bp INTEGER CHECK (divisao_personalizada_bp BETWEEN 0 AND 10000),
  conta_padrao_id          INTEGER REFERENCES contas(id),                 -- pré-seleção nos formulários
  ativo                    INTEGER NOT NULL DEFAULT 1 CHECK (ativo IN (0,1)),
  senha_alterada_em        TEXT    NOT NULL,
  criado_em                TEXT    NOT NULL,
  atualizado_em            TEXT    NOT NULL
);

CREATE TABLE sessoes (
  id               INTEGER PRIMARY KEY,
  token_hash       TEXT    NOT NULL UNIQUE,                               -- SHA-256 hex do token do cookie
  usuario_id       INTEGER NOT NULL REFERENCES usuarios(id),
  tipo             TEXT    NOT NULL CHECK (tipo IN ('usuario','painel')), -- painel = somente leitura
  descricao        TEXT,                                                  -- ex.: "Tablet da sala"
  criado_em        TEXT    NOT NULL,
  expira_em        TEXT    NOT NULL,
  ultimo_acesso_em TEXT    NOT NULL,
  revogada_em      TEXT
);
CREATE INDEX ix_sessoes_usuario ON sessoes(usuario_id);

-- ===================== CONTAS E CATEGORIAS =====================
CREATE TABLE contas (
  id                     INTEGER PRIMARY KEY,
  nome                   TEXT    NOT NULL,
  tipo                   TEXT    NOT NULL CHECK (tipo IN ('corrente','poupanca','carteira','investimento','reserva')),
  instituicao            TEXT,
  titular_usuario_id     INTEGER REFERENCES usuarios(id),                 -- NULL = conta conjunta
  saldo_inicial_centavos INTEGER NOT NULL DEFAULT 0,                      -- saldo no INÍCIO de data_saldo_inicial
  data_saldo_inicial     TEXT    NOT NULL CHECK (data_saldo_inicial GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  liquida                INTEGER NOT NULL DEFAULT 1 CHECK (liquida IN (0,1)), -- entra no "saldo disponível"
  ativa                  INTEGER NOT NULL DEFAULT 1 CHECK (ativa IN (0,1)),
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id)
);

CREATE TABLE categorias (
  id                 INTEGER PRIMARY KEY,
  nome               TEXT    NOT NULL,
  tipo               TEXT    NOT NULL CHECK (tipo IN ('receita','despesa')),
  categoria_pai_id   INTEGER REFERENCES categorias(id),                   -- NULL = raiz; máximo 2 níveis
  usuario_id         INTEGER REFERENCES usuarios(id),                     -- NULL = da família; receitas usam por pessoa
  essencial          INTEGER NOT NULL DEFAULT 0 CHECK (essencial IN (0,1)),          -- RN-MET-04
  conta_como_consumo INTEGER NOT NULL DEFAULT 1 CHECK (conta_como_consumo IN (0,1)), -- 0 = aporte/poupança
  sistema            INTEGER NOT NULL DEFAULT 0 CHECK (sistema IN (0,1)),            -- não pode ser renomeada ou desativada
  cor                TEXT,
  icone              TEXT,                                                -- nome do ícone lucide
  ordem              INTEGER NOT NULL DEFAULT 0,
  ativa              INTEGER NOT NULL DEFAULT 1 CHECK (ativa IN (0,1)),   -- categorias nunca são excluídas
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL
);
CREATE UNIQUE INDEX ux_categorias_nome
  ON categorias(tipo, IFNULL(usuario_id,0), IFNULL(categoria_pai_id,0), nome COLLATE NOCASE);

-- ===================== RECORRÊNCIAS =====================
CREATE TABLE recorrencias (
  id                      INTEGER PRIMARY KEY,
  alvo                    TEXT    NOT NULL CHECK (alvo IN ('receita','despesa','compra_cartao')),
  descricao               TEXT    NOT NULL,
  valor_centavos          INTEGER NOT NULL CHECK (valor_centavos > 0),    -- receita: valor LÍQUIDO previsto
  valor_bruto_centavos    INTEGER CHECK (valor_bruto_centavos > 0),       -- só receita
  frequencia              TEXT    NOT NULL CHECK (frequencia IN ('mensal','anual')),
  dia                     INTEGER NOT NULL CHECK (dia BETWEEN 1 AND 31),  -- ajustado ao último dia do mês
  mes                     INTEGER CHECK (mes BETWEEN 1 AND 12),           -- obrigatório se anual
  data_inicio             TEXT    NOT NULL CHECK (data_inicio GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  data_fim                TEXT    CHECK (data_fim IS NULL OR data_fim GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  categoria_id            INTEGER NOT NULL REFERENCES categorias(id),
  usuario_id              INTEGER NOT NULL REFERENCES usuarios(id),       -- receita: dono; demais: pago_por
  natureza                TEXT    CHECK (natureza IN ('individual','compartilhada')),
  beneficiario_usuario_id INTEGER REFERENCES usuarios(id),
  tipo_renda              TEXT    CHECK (tipo_renda IN ('fixa','variavel')),
  tipo_despesa            TEXT    CHECK (tipo_despesa IN ('fixa','variavel','eventual')),
  forma_pagamento         TEXT    CHECK (forma_pagamento IN ('pix','boleto','debito','dinheiro','transferencia','debito_automatico','outro')),
  conta_id                INTEGER REFERENCES contas(id),
  cartao_id               INTEGER REFERENCES cartoes(id),
  origem                  TEXT,                                           -- receita: fonte (hospital, cliente)
  ativa                   INTEGER NOT NULL DEFAULT 1 CHECK (ativa IN (0,1)),
  observacoes             TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id),
  CHECK (frequencia = 'mensal' OR mes IS NOT NULL),
  CHECK (alvo <> 'receita' OR tipo_renda IS NOT NULL),
  CHECK (alvo = 'receita' OR natureza IS NOT NULL),
  CHECK (alvo <> 'despesa' OR (tipo_despesa IS NOT NULL AND forma_pagamento IS NOT NULL)),
  CHECK (alvo <> 'compra_cartao' OR cartao_id IS NOT NULL),
  CHECK (natureza IS NULL OR (natureza = 'individual') = (beneficiario_usuario_id IS NOT NULL)),
  CHECK (data_fim IS NULL OR data_fim >= data_inicio)
);

-- ===================== RECEITAS =====================
CREATE TABLE receitas (
  id                      INTEGER PRIMARY KEY,
  descricao               TEXT    NOT NULL CHECK (length(trim(descricao)) > 0),
  valor_bruto_centavos    INTEGER NOT NULL CHECK (valor_bruto_centavos > 0),
  valor_liquido_centavos  INTEGER NOT NULL CHECK (valor_liquido_centavos > 0), -- usado em TODOS os cálculos
  usuario_id              INTEGER NOT NULL REFERENCES usuarios(id),       -- responsável (quem recebe)
  categoria_id            INTEGER NOT NULL REFERENCES categorias(id),
  origem                  TEXT,
  tipo_renda              TEXT    NOT NULL CHECK (tipo_renda IN ('fixa','variavel')),
  data_prevista           TEXT    NOT NULL CHECK (data_prevista GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  data_recebimento        TEXT    CHECK (data_recebimento IS NULL OR data_recebimento GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  competencia             TEXT    NOT NULL CHECK (competencia GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'), -- RN-REC-03 (derivada)
  status                  TEXT    NOT NULL CHECK (status IN ('prevista','recebida','cancelada')),
  conta_id                INTEGER REFERENCES contas(id),
  recorrencia_id          INTEGER REFERENCES recorrencias(id),
  recorrencia_competencia TEXT,                                           -- vaga original da ocorrência (imutável)
  observacoes             TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id),
  CHECK (valor_liquido_centavos <= valor_bruto_centavos),
  CHECK (status <> 'recebida' OR (data_recebimento IS NOT NULL AND conta_id IS NOT NULL)),
  CHECK ((recorrencia_id IS NULL) = (recorrencia_competencia IS NULL))
);
CREATE INDEX ix_receitas_competencia ON receitas(competencia, status);
CREATE INDEX ix_receitas_usuario ON receitas(usuario_id, competencia);
CREATE UNIQUE INDEX ux_receitas_recorrencia ON receitas(recorrencia_id, recorrencia_competencia)
  WHERE recorrencia_id IS NOT NULL;

-- ===================== DESPESAS (fora do cartão de crédito) =====================
CREATE TABLE despesas (
  id                      INTEGER PRIMARY KEY,
  descricao               TEXT    NOT NULL CHECK (length(trim(descricao)) > 0),
  valor_centavos          INTEGER NOT NULL CHECK (valor_centavos > 0),
  categoria_id            INTEGER NOT NULL REFERENCES categorias(id),     -- folha (raiz ou subcategoria)
  tipo_despesa            TEXT    NOT NULL CHECK (tipo_despesa IN ('fixa','variavel','eventual')),
  pago_por_usuario_id     INTEGER NOT NULL REFERENCES usuarios(id),       -- responsável pelo pagamento
  natureza                TEXT    NOT NULL CHECK (natureza IN ('individual','compartilhada')),
  beneficiario_usuario_id INTEGER REFERENCES usuarios(id),                -- obrigatório se individual
  data_compra             TEXT    CHECK (data_compra IS NULL OR data_compra GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  competencia             TEXT    NOT NULL CHECK (competencia GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
  data_vencimento         TEXT    CHECK (data_vencimento IS NULL OR data_vencimento GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  data_pagamento          TEXT    CHECK (data_pagamento IS NULL OR data_pagamento GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  forma_pagamento         TEXT    NOT NULL CHECK (forma_pagamento IN ('pix','boleto','debito','dinheiro','transferencia','debito_automatico','outro')),
  conta_id                INTEGER REFERENCES contas(id),
  status                  TEXT    NOT NULL CHECK (status IN ('pendente','paga','cancelada')),
  recorrencia_id          INTEGER REFERENCES recorrencias(id),
  recorrencia_competencia TEXT,
  grupo_parcelamento      TEXT,                                           -- parcelamento fora do cartão (carnê)
  parcela_numero          INTEGER,
  parcela_total           INTEGER,
  observacoes             TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id),
  CHECK ((natureza = 'individual') = (beneficiario_usuario_id IS NOT NULL)),
  CHECK (status <> 'paga' OR (data_pagamento IS NOT NULL AND conta_id IS NOT NULL)),
  CHECK ((grupo_parcelamento IS NULL AND parcela_numero IS NULL AND parcela_total IS NULL)
      OR (grupo_parcelamento IS NOT NULL AND parcela_total BETWEEN 2 AND 120 AND parcela_numero BETWEEN 1 AND parcela_total)),
  CHECK ((recorrencia_id IS NULL) = (recorrencia_competencia IS NULL))
);
CREATE INDEX ix_despesas_competencia ON despesas(competencia, status);
CREATE INDEX ix_despesas_vencimento ON despesas(status, data_vencimento);
CREATE INDEX ix_despesas_pagador ON despesas(pago_por_usuario_id, competencia);
CREATE INDEX ix_despesas_grupo ON despesas(grupo_parcelamento) WHERE grupo_parcelamento IS NOT NULL;
CREATE UNIQUE INDEX ux_despesas_recorrencia ON despesas(recorrencia_id, recorrencia_competencia)
  WHERE recorrencia_id IS NOT NULL;

-- ===================== CARTÕES =====================
CREATE TABLE cartoes (
  id                          INTEGER PRIMARY KEY,
  nome                        TEXT    NOT NULL,
  instituicao                 TEXT    NOT NULL,
  bandeira                    TEXT,
  final_numero                TEXT    CHECK (final_numero IS NULL OR final_numero GLOB '[0-9][0-9][0-9][0-9]'), -- NUNCA o número completo
  titular_usuario_id          INTEGER NOT NULL REFERENCES usuarios(id),
  limite_centavos             INTEGER NOT NULL CHECK (limite_centavos >= 0),
  dia_fechamento              INTEGER NOT NULL CHECK (dia_fechamento BETWEEN 1 AND 31),
  dia_vencimento              INTEGER NOT NULL CHECK (dia_vencimento BETWEEN 1 AND 31),
  cor                         TEXT    NOT NULL DEFAULT '#334155',
  conta_pagamento_padrao_id   INTEGER REFERENCES contas(id),
  competencia_inicio_controle TEXT    NOT NULL CHECK (competencia_inicio_controle GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'), -- RN-CAR-13
  ativo                       INTEGER NOT NULL DEFAULT 1 CHECK (ativo IN (0,1)),
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id),
  CHECK (dia_fechamento <> dia_vencimento)
);

CREATE TABLE faturas (
  id              INTEGER PRIMARY KEY,
  cartao_id       INTEGER NOT NULL REFERENCES cartoes(id),
  competencia     TEXT    NOT NULL CHECK (competencia GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'), -- mês do vencimento
  data_fechamento TEXT    NOT NULL,  -- gravada na criação; mudar o dia no cartão não move faturas existentes
  data_vencimento TEXT    NOT NULL,
  observacoes     TEXT,
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  UNIQUE (cartao_id, competencia),
  CHECK (data_fechamento < data_vencimento),
  CHECK (substr(data_vencimento,1,7) = competencia)
);

CREATE TABLE compras_cartao (
  id                               INTEGER PRIMARY KEY,
  cartao_id                        INTEGER NOT NULL REFERENCES cartoes(id),
  tipo                             TEXT    NOT NULL DEFAULT 'compra' CHECK (tipo IN ('compra','estorno','encargo','tarifa')),
  descricao                        TEXT    NOT NULL CHECK (length(trim(descricao)) > 0),
  estabelecimento                  TEXT,                                  -- normalizado (RN-IMP-04)
  valor_total_centavos             INTEGER NOT NULL CHECK (valor_total_centavos > 0), -- magnitude; o sinal vem do tipo
  num_parcelas                     INTEGER NOT NULL DEFAULT 1 CHECK (num_parcelas BETWEEN 1 AND 48),
  modo_valor_parcela               TEXT    NOT NULL DEFAULT 'calculado' CHECK (modo_valor_parcela IN ('calculado','informado')),
  valor_parcela_informado_centavos INTEGER CHECK (valor_parcela_informado_centavos > 0),
  data_compra                      TEXT    NOT NULL CHECK (data_compra GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  competencia_primeira_fatura      TEXT    NOT NULL CHECK (competencia_primeira_fatura GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
  categoria_id                     INTEGER NOT NULL REFERENCES categorias(id),
  pago_por_usuario_id              INTEGER NOT NULL REFERENCES usuarios(id), -- quem arca (padrão: titular)
  natureza                         TEXT    NOT NULL CHECK (natureza IN ('individual','compartilhada')),
  beneficiario_usuario_id          INTEGER REFERENCES usuarios(id),
  compra_original_id               INTEGER REFERENCES compras_cartao(id),  -- usado por estornos
  recorrencia_id                   INTEGER REFERENCES recorrencias(id),
  recorrencia_competencia          TEXT,
  observacoes                      TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id),
  CHECK (tipo = 'compra' OR num_parcelas = 1),
  CHECK ((modo_valor_parcela = 'informado') = (valor_parcela_informado_centavos IS NOT NULL)),
  CHECK ((natureza = 'individual') = (beneficiario_usuario_id IS NOT NULL)),
  CHECK ((recorrencia_id IS NULL) = (recorrencia_competencia IS NULL))
);
CREATE INDEX ix_compras_cartao_data ON compras_cartao(cartao_id, data_compra);
CREATE INDEX ix_compras_estabelecimento ON compras_cartao(estabelecimento);
CREATE UNIQUE INDEX ux_compras_recorrencia ON compras_cartao(recorrencia_id, recorrencia_competencia)
  WHERE recorrencia_id IS NOT NULL;

CREATE TABLE parcelas_cartao (
  id             INTEGER PRIMARY KEY,
  compra_id      INTEGER NOT NULL REFERENCES compras_cartao(id),
  fatura_id      INTEGER NOT NULL REFERENCES faturas(id),
  numero         INTEGER NOT NULL CHECK (numero >= 1),
  competencia    TEXT    NOT NULL,       -- redundante com faturas.competencia (garantido por trigger)
  valor_centavos INTEGER NOT NULL CHECK (valor_centavos <> 0),  -- NEGATIVO para estorno
  status         TEXT    NOT NULL DEFAULT 'ativa' CHECK (status IN ('ativa','cancelada')),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  UNIQUE (compra_id, numero)
);
CREATE INDEX ix_parcelas_fatura ON parcelas_cartao(fatura_id);
CREATE INDEX ix_parcelas_competencia ON parcelas_cartao(competencia);

CREATE TRIGGER trg_parcela_consistente_ins BEFORE INSERT ON parcelas_cartao
BEGIN
  SELECT RAISE(ABORT, 'PARCELA_INCONSISTENTE') WHERE NOT EXISTS (
    SELECT 1 FROM faturas f JOIN compras_cartao c ON c.id = NEW.compra_id
    WHERE f.id = NEW.fatura_id AND f.cartao_id = c.cartao_id AND f.competencia = NEW.competencia);
END;
CREATE TRIGGER trg_parcela_consistente_upd BEFORE UPDATE OF compra_id, fatura_id, competencia ON parcelas_cartao
BEGIN
  SELECT RAISE(ABORT, 'PARCELA_INCONSISTENTE') WHERE NOT EXISTS (
    SELECT 1 FROM faturas f JOIN compras_cartao c ON c.id = NEW.compra_id
    WHERE f.id = NEW.fatura_id AND f.cartao_id = c.cartao_id AND f.competencia = NEW.competencia);
END;

CREATE TABLE pagamentos_fatura (                    -- saída de caixa; NUNCA é despesa
  id                  INTEGER PRIMARY KEY,
  fatura_id           INTEGER NOT NULL REFERENCES faturas(id),
  conta_id            INTEGER NOT NULL REFERENCES contas(id),
  pago_por_usuario_id INTEGER NOT NULL REFERENCES usuarios(id),
  valor_centavos      INTEGER NOT NULL CHECK (valor_centavos > 0),
  data_pagamento      TEXT    NOT NULL CHECK (data_pagamento GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  observacoes         TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id)
);
CREATE INDEX ix_pagamentos_fatura ON pagamentos_fatura(fatura_id);

-- ===================== TRANSFERÊNCIAS E METAS =====================
CREATE TABLE metas (
  id                                     INTEGER PRIMARY KEY,
  nome                                   TEXT    NOT NULL,
  tipo                                   TEXT    NOT NULL CHECK (tipo IN ('reserva_emergencia','viagem','reforma','compra_bem','educacao','investimento','outro')),
  valor_alvo_centavos                    INTEGER NOT NULL CHECK (valor_alvo_centavos > 0),
  prazo                                  TEXT    CHECK (prazo IS NULL OR prazo GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  contribuicao_mensal_planejada_centavos INTEGER NOT NULL DEFAULT 0 CHECK (contribuicao_mensal_planejada_centavos >= 0),
  conta_id                               INTEGER REFERENCES contas(id),   -- onde o dinheiro fica (opcional)
  status                                 TEXT    NOT NULL DEFAULT 'ativa' CHECK (status IN ('ativa','pausada','concluida')),
  concluida_em                           TEXT,
  observacoes                            TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id)
);

CREATE TABLE transferencias (                       -- NUNCA é receita nem despesa
  id               INTEGER PRIMARY KEY,
  conta_origem_id  INTEGER NOT NULL REFERENCES contas(id),
  conta_destino_id INTEGER NOT NULL REFERENCES contas(id),
  valor_centavos   INTEGER NOT NULL CHECK (valor_centavos > 0),
  data             TEXT    NOT NULL CHECK (data GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  tipo             TEXT    NOT NULL DEFAULT 'movimentacao'
                   CHECK (tipo IN ('movimentacao','acerto_divisao','aporte_meta','resgate_meta')),
  meta_id          INTEGER REFERENCES metas(id),
  descricao        TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id),
  CHECK (conta_origem_id <> conta_destino_id),
  CHECK ((tipo IN ('aporte_meta','resgate_meta')) = (meta_id IS NOT NULL))
);
CREATE INDEX ix_transferencias_data ON transferencias(data);
CREATE INDEX ix_transferencias_origem ON transferencias(conta_origem_id);
CREATE INDEX ix_transferencias_destino ON transferencias(conta_destino_id);

CREATE TABLE contribuicoes_meta (
  id               INTEGER PRIMARY KEY,
  meta_id          INTEGER NOT NULL REFERENCES metas(id),
  usuario_id       INTEGER NOT NULL REFERENCES usuarios(id),              -- quem contribuiu ou retirou
  valor_centavos   INTEGER NOT NULL CHECK (valor_centavos <> 0),          -- + aporte; − retirada
  data             TEXT    NOT NULL CHECK (data GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
  transferencia_id INTEGER UNIQUE REFERENCES transferencias(id),
  observacoes      TEXT,
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  excluido_em TEXT, excluido_por INTEGER REFERENCES usuarios(id)
);
CREATE INDEX ix_contribuicoes_meta ON contribuicoes_meta(meta_id, data);

-- ===================== ORÇAMENTOS =====================
CREATE TABLE orcamentos (
  id                       INTEGER PRIMARY KEY,
  competencia              TEXT    NOT NULL CHECK (competencia GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
  categoria_id             INTEGER NOT NULL REFERENCES categorias(id),    -- somente categoria RAIZ de despesa
  valor_planejado_centavos INTEGER NOT NULL CHECK (valor_planejado_centavos >= 0),
  criado_por INTEGER NOT NULL REFERENCES usuarios(id), atualizado_por INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL,
  UNIQUE (competencia, categoria_id)
);

-- ===================== IMPORTAÇÃO =====================
CREATE TABLE layouts_importacao (
  id                    INTEGER PRIMARY KEY,
  cartao_id             INTEGER NOT NULL UNIQUE REFERENCES cartoes(id),
  delimitador           TEXT    NOT NULL CHECK (delimitador IN (',',';','tab')),
  codificacao           TEXT    NOT NULL DEFAULT 'utf-8' CHECK (codificacao IN ('utf-8','iso-8859-1')),
  linhas_ignorar_inicio INTEGER NOT NULL DEFAULT 0 CHECK (linhas_ignorar_inicio >= 0),
  tem_cabecalho         INTEGER NOT NULL DEFAULT 1 CHECK (tem_cabecalho IN (0,1)),
  coluna_data           INTEGER NOT NULL CHECK (coluna_data >= 0),        -- índice base 0
  coluna_descricao      INTEGER NOT NULL CHECK (coluna_descricao >= 0),
  coluna_valor          INTEGER NOT NULL CHECK (coluna_valor >= 0),
  formato_data          TEXT    NOT NULL CHECK (formato_data IN ('DD/MM/AAAA','AAAA-MM-DD','DD/MM/AA')),
  separador_decimal     TEXT    NOT NULL CHECK (separador_decimal IN (',','.')),
  sinal_compra          TEXT    NOT NULL CHECK (sinal_compra IN ('positivo','negativo')), -- como o banco representa compras
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL
);

CREATE TABLE importacoes (
  id                  INTEGER PRIMARY KEY,
  cartao_id           INTEGER NOT NULL REFERENCES cartoes(id),
  competencia_fatura  TEXT    NOT NULL CHECK (competencia_fatura GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'), -- 1 arquivo = 1 fatura
  formato             TEXT    NOT NULL CHECK (formato IN ('csv','ofx')),
  nome_arquivo        TEXT    NOT NULL,
  hash_arquivo        TEXT    NOT NULL,                                   -- SHA-256 hex dos bytes
  status              TEXT    NOT NULL CHECK (status IN ('em_revisao','confirmada','descartada')),
  total_linhas        INTEGER NOT NULL DEFAULT 0,
  total_novas         INTEGER NOT NULL DEFAULT 0,
  total_duplicadas    INTEGER NOT NULL DEFAULT 0,
  total_conciliadas   INTEGER NOT NULL DEFAULT 0,
  total_ignoradas     INTEGER NOT NULL DEFAULT 0,
  criado_por          INTEGER NOT NULL REFERENCES usuarios(id),
  criado_em           TEXT    NOT NULL,
  confirmado_por      INTEGER REFERENCES usuarios(id),
  confirmado_em       TEXT
);
CREATE UNIQUE INDEX ux_importacoes_hash ON importacoes(cartao_id, hash_arquivo) WHERE status <> 'descartada';

CREATE TABLE transacoes_importadas (
  id                    INTEGER PRIMARY KEY,
  importacao_id         INTEGER NOT NULL REFERENCES importacoes(id),
  linha                 INTEGER NOT NULL,
  data                  TEXT    NOT NULL,
  descricao_original    TEXT    NOT NULL,
  descricao_normalizada TEXT    NOT NULL,
  estabelecimento       TEXT    NOT NULL,
  valor_centavos        INTEGER NOT NULL CHECK (valor_centavos <> 0),     -- + débito (compra) / − crédito
  fitid                 TEXT,
  impressao_digital     TEXT    NOT NULL,                                 -- RN-IMP-07
  tipo_detectado        TEXT    NOT NULL CHECK (tipo_detectado IN ('compra','parcela','estorno','pagamento','encargo','saldo_anterior')),
  parcela_numero        INTEGER,
  parcela_total         INTEGER,
  recorrente_sugerido   INTEGER NOT NULL DEFAULT 0 CHECK (recorrente_sugerido IN (0,1)),
  categoria_sugerida_id INTEGER REFERENCES categorias(id),
  situacao              TEXT    NOT NULL CHECK (situacao IN ('nova','duplicada','conciliavel','ignoravel')),
  decisao               TEXT    NOT NULL CHECK (decisao IN ('importar','conciliar','ignorar')),
  compra_conciliada_id  INTEGER REFERENCES compras_cartao(id),
  categoria_final_id    INTEGER REFERENCES categorias(id),
  natureza_final        TEXT    CHECK (natureza_final IN ('individual','compartilhada')),
  beneficiario_final_id INTEGER REFERENCES usuarios(id),
  pago_por_final_id     INTEGER REFERENCES usuarios(id),
  compra_gerada_id      INTEGER REFERENCES compras_cartao(id),
  efetivada             INTEGER NOT NULL DEFAULT 0 CHECK (efetivada IN (0,1)),
  UNIQUE (importacao_id, linha),
  CHECK (decisao <> 'conciliar' OR compra_conciliada_id IS NOT NULL)
);
CREATE INDEX ix_ti_importacao ON transacoes_importadas(importacao_id);
CREATE UNIQUE INDEX ux_ti_impressao_efetivada ON transacoes_importadas(impressao_digital) WHERE efetivada = 1;

CREATE TABLE regras_categorizacao (
  id             INTEGER PRIMARY KEY,
  padrao         TEXT    NOT NULL UNIQUE,                                 -- texto normalizado contido no estabelecimento
  categoria_id   INTEGER NOT NULL REFERENCES categorias(id),
  origem         TEXT    NOT NULL CHECK (origem IN ('usuario','aprendida')),
  vezes_aplicada INTEGER NOT NULL DEFAULT 0,
  criado_em TEXT NOT NULL, atualizado_em TEXT NOT NULL
);

-- ===================== PROJEÇÕES, AUDITORIA, BACKUP =====================
CREATE TABLE projecoes_snapshot (
  id                INTEGER PRIMARY KEY,
  competencia_base  TEXT    NOT NULL,
  cenario           TEXT    NOT NULL CHECK (cenario IN ('conservador','base','otimista')),
  horizonte_meses   INTEGER NOT NULL,
  origem            TEXT    NOT NULL CHECK (origem IN ('automatica','manual')),
  versao_algoritmo  INTEGER NOT NULL,                                     -- constante projecao.VersaoAlgoritmo
  dados_json        TEXT    NOT NULL,                                     -- resposta completa, imutável
  gerado_em         TEXT    NOT NULL,
  gerado_por        INTEGER REFERENCES usuarios(id)
);
CREATE UNIQUE INDEX ux_projecao_automatica ON projecoes_snapshot(competencia_base, cenario) WHERE origem = 'automatica';

CREATE TABLE auditoria (
  id          INTEGER PRIMARY KEY,
  usuario_id  INTEGER REFERENCES usuarios(id),                           -- NULL = sistema (agenda)
  entidade    TEXT    NOT NULL,                                          -- nome da tabela
  entidade_id INTEGER NOT NULL,
  acao        TEXT    NOT NULL CHECK (acao IN ('criar','atualizar','excluir','restaurar','estornar','confirmar_importacao','pagar','receber')),
  antes_json  TEXT,
  depois_json TEXT,
  criado_em   TEXT    NOT NULL
);
CREATE INDEX ix_auditoria_entidade ON auditoria(entidade, entidade_id);
CREATE INDEX ix_auditoria_data ON auditoria(criado_em);

CREATE TABLE backups (
  id            INTEGER PRIMARY KEY,
  arquivo       TEXT    NOT NULL,
  tipo          TEXT    NOT NULL CHECK (tipo IN ('diario','mensal','pre_migracao','manual')),
  tamanho_bytes INTEGER NOT NULL,
  sha256        TEXT    NOT NULL,
  externo       INTEGER NOT NULL DEFAULT 0 CHECK (externo IN (0,1)),       -- 1 = cópia .age gerada
  criado_em     TEXT    NOT NULL
);
```

## 5. Views (também na `0001_inicial.sql`)

`v_gastos` é a **única fonte** para qualquer soma de gastos (dashboard, relatórios, projeções, divisão).

```sql
CREATE VIEW v_faturas_resumo AS
SELECT f.id AS fatura_id, f.cartao_id, f.competencia, f.data_fechamento, f.data_vencimento,
  COALESCE((SELECT SUM(p.valor_centavos) FROM parcelas_cartao p
            JOIN compras_cartao c ON c.id = p.compra_id
            WHERE p.fatura_id = f.id AND p.status = 'ativa' AND c.excluido_em IS NULL), 0) AS total_centavos,
  COALESCE((SELECT SUM(pg.valor_centavos) FROM pagamentos_fatura pg
            WHERE pg.fatura_id = f.id AND pg.excluido_em IS NULL), 0) AS pago_centavos,
  CASE WHEN f.competencia < ct.competencia_inicio_controle THEN 1 ELSE 0 END AS anterior_ao_controle
FROM faturas f JOIN cartoes ct ON ct.id = f.cartao_id;

CREATE VIEW v_gastos AS
SELECT 'despesa' AS origem, d.id AS origem_id, d.descricao, d.competencia,
       d.categoria_id, raiz.id AS categoria_raiz_id, raiz.essencial, raiz.conta_como_consumo,
       d.valor_centavos, d.pago_por_usuario_id, d.natureza, d.beneficiario_usuario_id,
       CASE WHEN d.status = 'paga' THEN 1 ELSE 0 END AS realizado,
       NULL AS cartao_id, NULL AS compra_id, d.recorrencia_id,
       d.tipo_despesa AS tipo_gasto,
       COALESCE(d.data_vencimento, d.data_compra) AS data_referencia
FROM despesas d
JOIN categorias cat  ON cat.id  = d.categoria_id
JOIN categorias raiz ON raiz.id = COALESCE(cat.categoria_pai_id, cat.id)
WHERE d.excluido_em IS NULL AND d.status <> 'cancelada'
UNION ALL
SELECT 'parcela', p.id,
       c.descricao || CASE WHEN c.num_parcelas > 1 THEN ' (' || p.numero || '/' || c.num_parcelas || ')' ELSE '' END,
       p.competencia, c.categoria_id, raiz.id, raiz.essencial, raiz.conta_como_consumo,
       p.valor_centavos, c.pago_por_usuario_id, c.natureza, c.beneficiario_usuario_id,
       CASE WHEN fr.anterior_ao_controle = 1 OR fr.pago_centavos >= fr.total_centavos THEN 1 ELSE 0 END,
       c.cartao_id, c.id, c.recorrencia_id,
       CASE WHEN c.num_parcelas > 1 THEN 'parcelada' ELSE 'cartao' END,
       fr.data_vencimento
FROM parcelas_cartao p
JOIN compras_cartao c    ON c.id = p.compra_id
JOIN v_faturas_resumo fr ON fr.fatura_id = p.fatura_id
JOIN categorias cat      ON cat.id = c.categoria_id
JOIN categorias raiz     ON raiz.id = COALESCE(cat.categoria_pai_id, cat.id)
WHERE p.status = 'ativa' AND c.excluido_em IS NULL;
```

**Não existem** na view: `pagamentos_fatura`, `transferencias` nem `contribuicoes_meta`. Essa ausência é a garantia estrutural contra dupla contabilização (ADR-009).

## 6. Dados iniciais

**Migration `0002_categorias_despesa.sql`.** Os timestamps de semente podem usar `strftime('%Y-%m-%dT%H:%M:%SZ','now')`; é a única exceção à proibição de `now`.

| Categoria | essencial | conta_como_consumo | sistema |
|---|---|---|---|
| Moradia, Alimentação, Supermercado, Saúde, Transporte, Combustível, Educação, Contas domésticas, Despesas com o bebê, Seguros, Impostos | 1 | 1 | 0 |
| Restaurantes e delivery, Lazer, Assinaturas, Vestuário, Outros | 0 | 1 | 0 |
| Investimentos | 0 | **0** | 0 |
| Tarifas e encargos | 0 | 1 | **1** |

**Comando `financas-server init`** (interativo, executado uma única vez, aborta se `familia` já existir):

1. Cria a família.
2. Cria os usuários Wesley e Marília (senha mínima de 10 caracteres).
3. Cria as contas "Conta Wesley" (corrente, titular Wesley), "Conta Marília" (corrente, titular Marília) e "Dinheiro" (carteira, conjunta). Define a `conta_padrao_id` de cada usuário.
4. Cria as categorias de receita por usuário:
   - **Marília:** Salário, Plantões médicos, Preceptoria, Consultas particulares, Outras atividades médicas, Outras receitas.
   - **Wesley:** Salário, Freelancer de desenvolvimento, Projetos extras, Trabalhos eventuais, Outras receitas.

## 7. Estratégia de migrations

1. Os arquivos ficam em `internal/db/migrations/NNNN_descricao.sql` (embutidos), executados em ordem numérica.
2. Tabela de controle: `schema_migrations(versao INTEGER PRIMARY KEY, nome TEXT NOT NULL, sha256 TEXT NOT NULL, aplicado_em TEXT NOT NULL)`.
3. Cada arquivo roda numa transação e registra a si mesmo. Em caso de falha: rollback e abortar a inicialização.
4. **Somente avanço.** Migration aplicada nunca é editada. Se o checksum divergir, a inicialização aborta com `MIGRATION_ALTERADA`.
5. Antes de aplicar migrations pendentes num banco **existente**, fazer `VACUUM INTO backups/pre-migracao-<versao>-<data>.db`.
6. Mudança de esquema exige atualizar este documento na mesma tarefa.

---

> **Arquivo:** `docs/BUSINESS_RULES.md`

# Regras de negócio

As regras são identificadas por código (RN-XXX-NN). Tarefas e testes referenciam esses códigos. Exemplos usam R$; no sistema, tudo é centavos.

## RN-GER: Regras gerais

**RN-GER-01 · Dinheiro.** `int64` em centavos (tipo `dinheiro.Centavos`). É proibido usar float em qualquer etapa. A entrada `"1.234,56"` vira `123456`. A formatação sai como `R$ 1.234,56`.

**RN-GER-02 · Arredondamento.** Três funções, todas com produto intermediário em `math/big` para evitar overflow:

- **`MulRatio(v, num, den)`:** arredondamento *half-up* para longe do zero. Exemplo: 1001 × 8/10 = 800,8 → **801**.
- **`MediaInteira(soma, n)`:** igual a `MulRatio(soma, 1, n)`.
- **`Ratear(total, pesos[])`:** método do maior resto. Calcula `q_i = ⌊total·w_i/W⌋`, distribui os centavos restantes um a um pelos maiores restos e desempata pelo menor índice (usuários em ordem de `id`). **A soma das partes é sempre igual ao total.**

**RN-GER-03 · Parcelamento calculado.**
- `base = ⌊total/n⌋`
- `resto = total − base·n`
- **A parcela 1 recebe `base + resto`** e as demais recebem `base`.

Exemplos:
- R$ 1.000,00 em 3x → 333,34 + 333,33 + 333,33.
- R$ 1.200,00 em 6x → 6 × 200,00.

**RN-GER-04 · Percentuais** em pontos-base. A exibição de `6000` é `60,00%`.

**RN-GER-05 · Datas.**

| Data | Significado | Onde existe |
|---|---|---|
| Compra | Quando o consumo ocorreu | despesas (opcional), compras_cartao |
| Competência (`AAAA-MM`) | Mês em que o valor pesa no orçamento (ADR-008) | receitas, despesas, parcelas, orçamentos |
| Vencimento | Prazo para pagar | despesas, faturas |
| Pagamento | Quando o dinheiro saiu | despesas, pagamentos_fatura |
| Recebimento | Quando o dinheiro entrou | receitas |
| Prevista | Quando a receita deve entrar | receitas |
| Lançamento | Quando o registro foi criado | `criado_em` |

**RN-GER-06 · Hoje.** `Relogio.Hoje()` em America/Sao_Paulo. "Mês atual" é a competência de hoje. "Mês fechado" é qualquer competência menor que o mês atual. Toda consulta que depende de "hoje" recebe a data como parâmetro.

**RN-GER-07 · Status persistidos × derivados.** Persistidos: `prevista/recebida/cancelada` e `pendente/paga/cancelada`. Derivados (nunca gravados): `atrasada` (receita prevista ou despesa pendente com data anterior a hoje) e todos os status de fatura (RN-CAR-06).

**RN-GER-08 · Exclusão.** Sempre lógica, com auditoria. A lixeira restaura em até 30 dias e depois a agenda apaga fisicamente. A UI pede confirmação mostrando o impacto (por exemplo, "6 parcelas serão removidas").

**RN-GER-09 · Fonte única.**
- Gastos: somente `v_gastos`.
- Receitas: `receitas` com `excluido_em IS NULL AND status <> 'cancelada'`, sempre pelo **valor líquido**.
- Pagamentos de fatura, transferências e contribuições **nunca** entram em somas de receita ou despesa.

## RN-REC: Receitas

- **Objetivo:** registrar entradas por pessoa, distinguindo renda fixa de variável.
- **Entidades:** receitas, categorias (tipo receita), contas, recorrências.
- **Operações:** criar, editar, marcar como recebida, desfazer recebimento, cancelar, excluir, listar com filtros (competência, usuário, tipo de renda, status, categoria).

**RN-REC-01 · Validações.**
- Descrição não vazia.
- Valor líquido > 0. Bruto ≥ líquido; se o bruto não for informado, recebe o valor do líquido.
- Categoria do tipo receita e (`usuario_id` NULL ou igual ao responsável). Erro `CATEGORIA_INVALIDA`.

**RN-REC-02 · Status.**
- `prevista → recebida` exige `data_recebimento` e `conta_id`. O valor líquido final pode ser ajustado nesse momento.
- `recebida → prevista` limpa a data de recebimento.
- Qualquer status pode ir para `cancelada`.

**RN-REC-03 · Competência derivada.** `competencia = AAAA-MM(COALESCE(data_recebimento, data_prevista))`. É recalculada pelo serviço a cada gravação e não é editável.

**RN-REC-04 · Renda variável.**
- `variavel` nunca é tratada como garantida: só conta como realizada quando `recebida`.
- Uma receita variável prevista e atrasada **não entra** em realizado nem em projeção automática. O dashboard mostra o alerta "Receita prevista não recebida" com as ações receber, remarcar ou cancelar.

**Exemplo:** plantão de R$ 1.800,00 previsto para 10/12/2026 e não recebido até 12/12. O status exibido é "atrasada". A renda realizada de dez/2026 não inclui esse valor.

**Critério de aceitação:** a renda realizada do mês é igual à soma dos líquidos com status `recebida` e competência no mês.

## RN-DES: Despesas

- **Objetivo:** registrar gastos pagos **fora** do cartão de crédito.
- **Operações:** criar (avulsa ou parcelada em carnê), editar, pagar, desfazer pagamento, cancelar, excluir, listar.

**RN-DES-01 · Cartão de crédito não é forma de pagamento de despesa.** No formulário único "Nova despesa", escolher "Cartão de crédito" envia a requisição para `POST /compras-cartao`. A API de despesas rejeita a forma com o erro `DESPESA_FORMA_CARTAO`.

**RN-DES-02 · Natureza.**
- `individual` exige beneficiário.
- `compartilhada` exige beneficiário NULL. Exemplo: despesas com o bebê são compartilhadas.

**RN-DES-03 · Competência padrão** (o usuário pode alterar): `AAAA-MM(data_vencimento)`; se não houver, `AAAA-MM(data_compra)`; se não houver, o mês atual.

**RN-DES-04 · Classificação.**

| Tipo | Definição | Exemplo |
|---|---|---|
| Fixa | Valor e periodicidade previsíveis | Aluguel |
| Variável | Recorrente, valor oscila | Energia, supermercado |
| Eventual | Pontual | Conserto |

"Recorrente" significa `recorrencia_id` não nulo. "Parcelada" significa `grupo_parcelamento` não nulo.

**RN-DES-05 · Parcelamento fora do cartão.**
- Gera N despesas com valores pela RN-GER-03.
- O vencimento da parcela k é o vencimento da primeira + (k−1) meses, com o dia ajustado ao último dia do mês quando necessário (RN-CAR-02).
- Competência de cada parcela = mês do seu vencimento.

**RN-DES-06 · Pagamento.** `pendente → paga` exige `data_pagamento` e `conta_id` (a padrão do pagador vem pré-selecionada).

**Critério de aceitação:** nenhuma despesa pode ter `forma_pagamento` de crédito, e o CHECK de natureza impede gravações inconsistentes.

## RN-CTA: Contas e transferências

**RN-CTA-01 · Saldo da conta na data D.**
- Ponto de partida: `saldo_inicial`.
- Considerar apenas movimentos com data entre `data_saldo_inicial` e D, inclusive.
- **Soma:** receitas `recebida` (por `data_recebimento`) e transferências de entrada.
- **Subtrai:** despesas `paga` (por `data_pagamento`), pagamentos de fatura e transferências de saída.
- Registros excluídos são ignorados.

**RN-CTA-02 · Saldo disponível** = soma dos saldos das contas `liquida = 1` e ativas.

**RN-TRF-01 · Transferências.**
- Contas distintas e ativas, valor > 0.
- Nunca altera renda ou despesa.
- O tipo `acerto_divisao` exige que as duas contas tenham titulares **diferentes e não nulos**. Erro `ACERTO_CONTAS_INVALIDAS`.

**Exemplo (caso de teste 6):** transferência de R$ 1.000,00 da Conta Wesley para a Conta Marília.
- Conta Wesley: −1.000,00. Conta Marília: +1.000,00.
- Renda e despesas do mês: inalteradas.
- Saldo disponível: inalterado.

## RN-CAR: Cartões, faturas, parcelas e pagamentos

**RN-CAR-01 · Cadastro.**
- Dias de fechamento e vencimento entre 1 e 31, diferentes entre si.
- Guardar só os 4 últimos dígitos.
- `competencia_inicio_controle` padrão = competência da fatura aberta na data do cadastro (RN-CAR-03 aplicada a hoje).

**RN-CAR-02 · Datas de uma fatura de competência C.**

```
DiaClamp(ano, mes, dia) = min(dia, último dia do mês)
Vencimento(C)  = DiaClamp(C, dia_vencimento)
Fechamento(C)  = DiaClamp(C,     dia_fechamento)   se dia_fechamento < dia_vencimento
               = DiaClamp(C − 1, dia_fechamento)   caso contrário
```

Se a fatura já existe, valem as datas **gravadas** nela, que o usuário pode ajustar em caso de feriado. O vencimento ajustado precisa continuar dentro do mês C.

**RN-CAR-03 · Primeira fatura de uma compra na data d.**

```
C = AAAA-MM(d)
repetir: se d < Fechamento(C) → retornar C; senão C = C + 1   (no máximo 2 iterações)
```

Compra **no dia do fechamento** vai para a fatura seguinte. O formulário preenche o valor calculado e permite sobrescrever.

Exemplos com cartão A (fecha dia 5, vence dia 12):

| Compra | Fechamento testado | Fatura |
|---|---|---|
| 03/11/2026 | 05/11 | **2026-11** (vence 12/11/2026) |
| 05/11/2026 | 05/11 (não é menor) → 05/12 | **2026-12** |
| 10/11/2026 | 05/12 | **2026-12** (vence 12/12/2026) |

Exemplo com cartão B (fecha dia 28, vence dia 5): compra em 28/11/2026.
- C = 2026-11: fechamento 28/10, e 28/11 não é menor.
- C = 2026-12: fechamento 28/11, e 28/11 não é menor.
- C = 2027-01: fechamento 28/12, e 28/11 é menor → **fatura 2027-01**, vencimento 05/01/2027.

**RN-CAR-04 · Faturas sob demanda.** "Obter ou criar" `(cartao, competencia)` dentro da mesma transação da compra, gravando as datas da RN-CAR-02.

**RN-CAR-05 · Geração de parcelas.**
- Parcela k (1..n) vai para a competência `primeira + (k−1)`.
- Valores: no modo `calculado`, pela RN-GER-03; no modo `informado`, todas iguais a `valor_parcela_informado` (usado na importação).
- Estorno: uma parcela de valor **negativo**.
- Invariante (modo calculado): Σ |parcelas| = `valor_total`.

**Exemplo (caso de teste 1):** R$ 1.200,00 em 6x no cartão A, compra em 10/11/2026. Seis parcelas de R$ 200,00 nas faturas 2026-12, 2027-01, 2027-02, 2027-03, 2027-04 e 2027-05.

**RN-CAR-06 · Status da fatura** (derivado, avaliado nesta ordem):
1. `anterior_ao_controle` se a competência é menor que o início do controle.
2. `aberta` se hoje < fechamento.
3. `paga` se pago ≥ total (inclui total ≤ 0).
4. Se hoje ≤ vencimento: `parcial` (pago > 0) ou `fechada`.
5. Caso contrário: `vencida`.

**RN-CAR-07 · Valores da fatura.**
- `total` = soma das parcelas ativas.
- `saldo_devedor` = max(0, total − pago).
- `credito` = max(0, pago − total).

**RN-CAR-08 · Pagamento de fatura.**
- Valor > 0, conta ativa e fatura com competência ≥ início do controle.
- O excedente é permitido, com o aviso `PAGAMENTO_EXCEDENTE` (não bloqueia).
- **Nunca gera despesa.**

**Exemplo (casos 4 e 5):** fatura 2026-12 com total de R$ 2.000,00.
- **Pagamento integral** de 2.000,00 → `paga`. As despesas do mês continuam em 2.000,00, sem dobrar.
- **Pagamento parcial** de 1.500,00 → `parcial` e, depois do vencimento, `vencida`, com saldo devedor de 500,00.
- Em 2027-01 o banco cobra juros de R$ 45,00. Registrar uma compra tipo `encargo` (categoria "Tarifas e encargos") na fatura 2027-01. A linha "saldo anterior" do extrato **não** é importada (RN-IMP-06).
- O pagamento posterior de 500,00 vinculado à fatura 2026-12 a deixa `paga`.
- Gastos totais nas duas competências: 2.000,00 + 45,00. Pagamentos somados: 2.000,00, que não aparecem como gasto.

**RN-CAR-09 · Comprometido e limite.**
- `comprometido` = Σ parcelas ativas em faturas com competência ≥ início do controle − Σ pagamentos dessas faturas.
- `limite_disponivel = limite − comprometido`. Pode ficar negativo, com destaque em vermelho.

**RN-CAR-10 · Edição de compra.**
- Descrição, categoria, natureza, beneficiário e pagador: sempre editáveis.
- Valor, número de parcelas, data, cartão e primeira fatura: editáveis **somente se nenhuma parcela** estiver em fatura com hoje ≥ fechamento ou com pagamentos. Nesse caso, apagar as parcelas e regerar. Caso contrário, erro `COMPRA_FATURA_FECHADA` com a orientação "use estorno e lance uma nova compra".

**RN-CAR-11 · Exclusão × estorno (caso de teste 12).**
- **Excluir** serve para lançamento errado. Permitido só nas mesmas condições da RN-CAR-10. Exclusão lógica da compra; as parcelas saem da `v_gastos` pelo filtro.
- **Estornar** serve para devolução real, na data e:
  - parcelas em faturas **ainda não fechadas** em e passam a `cancelada`;
  - é criada uma compra tipo `estorno` (1x), com `compra_original_id`, valor = Σ das parcelas que permanecem ativas, na fatura da data e (RN-CAR-03).
- **Exemplo:** compra de 1.200 em 6x (faturas dez a mai) estornada em 15/01/2027, com a fatura 2027-01 já fechada e a 2027-02 aberta.
  - Parcelas de fev a mai: canceladas (4 × 200).
  - Permanecem dez e jan (400).
  - Estorno de −400 na fatura 2027-02.
  - Efeito líquido: 400 − 400 = **0**.

**RN-CAR-12 · Encargos e tarifas.** Tipos `encargo` e `tarifa`, 1x, categoria padrão "Tarifas e encargos".

**RN-CAR-13 · Início do controle.**
- Faturas anteriores contam como quitadas: `realizado = 1` na `v_gastos`, ficam fora de pendências e de comprometido, e **entram** nos relatórios de consumo.
- Parcelas futuras de compras antigas, em competência ≥ início, contam normalmente.

**RN-CAR-14 · Visões.**
- **Fatura atual:** a menor competência com status `aberta`.
- **Próxima:** atual + 1.
- **Futuras:** as seguintes.
- **Parcelamentos ativos:** compras com n > 1 e alguma parcela ativa em competência ≥ mês atual.
- **Comprometimento de 12 meses:** Σ parcelas por competência, do mês atual até 11 meses à frente, por cartão e no total.

## RN-RCR: Recorrências

**RN-RCR-01 · Ocorrências.**
- Mensal: uma por mês. Anual: só no mês `mes`.
- Data da ocorrência = `DiaClamp(competencia, dia)`.
- Válida se `data_inicio ≤ data ≤ data_fim` (quando houver fim).

**RN-RCR-02 · Materialização.** A agenda gera as ocorrências de recorrências ativas **até o mês atual + 1**:
- receita `prevista` (competência pela RN-REC-03);
- despesa `pendente` (vencimento = data da ocorrência);
- compra de cartão 1x (data_compra = data da ocorrência, fatura pela RN-CAR-03).

`recorrencia_competencia` guarda a vaga. A operação é idempotente pelo índice único: uma ocorrência excluída **não** volta a ser gerada.

**RN-RCR-03 · Edição do modelo.** Afeta o que ainda não foi gerado. O usuário pode marcar "aplicar às ocorrências futuras pendentes", o que atualiza ocorrências `prevista`/`pendente` com data ≥ hoje. Desativar interrompe a geração.

**Exemplo (caso de teste 10):** aluguel de R$ 2.500,00 todo dia 10, início em 10/11/2026.
- Em 17/11/2026 já existem nov/2026 (pendente) e dez/2026.
- Rodar a geração de novo não cria duplicatas.
- Em 01/12/2026 surge jan/2027.

## RN-IMP: Importação de extratos de cartão

**RN-IMP-01 · Entrada.**
- Cartão, **competência da fatura** (um arquivo = uma fatura; padrão = fatura calculada para a maior data do arquivo) e arquivo `.csv` ou `.ofx` de até 5 MB (erro 413 acima disso).
- CSV exige `layouts_importacao` do cartão. Na primeira importação, a UI mostra as 10 primeiras linhas brutas para o mapeamento.

**RN-IMP-02 · Arquivo repetido (caso de teste 9).** É calculado o SHA-256 do arquivo.
- Se já existir importação **confirmada** com o mesmo hash para o cartão → 409 `IMPORTACAO_DUPLICADA`, com o id existente.
- Se existir importação em revisão → devolver a mesma importação.

**RN-IMP-03 · Leitura.**
- **CSV:** pelo layout, decodificando ISO-8859-1 quando configurado. Linhas que não interpretam são reportadas e não abortam a importação.
- **OFX:** parser tolerante (SGML v1 e XML v2), lendo blocos `<STMTTRN>` com `DTPOSTED`, `TRNAMT`, `FITID`, `NAME`/`MEMO`. No OFX de cartão, `TRNAMT` negativo = compra, então `valor = −TRNAMT`.

**RN-IMP-04 · Normalização.**
- `descricao_normalizada` = maiúsculas, sem acentos (NFD sem marcas), espaços colapsados e removidos das pontas.
- `estabelecimento` = normalizada, sem o padrão de parcela, com caracteres não alfanuméricos trocados por espaço, espaços colapsados e cortada em 40 caracteres.

**RN-IMP-05 · Detecção de parcela.** Regex, em ordem:
1. `PARC(?:ELA)?\.?\s*(\d{1,2})\s*(?:/|DE)\s*(\d{1,2})`
2. `(\d{1,2})/(\d{1,2})\s*$`

Aceitar somente se 1 ≤ k ≤ n ≤ 48 e n ≥ 2. É sempre uma sugestão editável.

**RN-IMP-06 · Tipo detectado.**

| Situação da linha | Tipo |
|---|---|
| Valor < 0 e contém `PAGAMENTO`, `PAGTO` ou `PGTO` | `pagamento` |
| Valor < 0 nos demais casos | `estorno` |
| Contém `SALDO ANTERIOR` | `saldo_anterior` |
| Contém `JUROS`, `IOF`, `MULTA`, `ENCARGO`, `ANUIDADE` ou `TARIFA` | `encargo` |
| Parcela detectada | `parcela` |
| Nenhum dos anteriores | `compra` |

`pagamento` e `saldo_anterior` → situação `ignoravel` e decisão `ignorar`. Pagamentos são lançados em "Pagar fatura".

**RN-IMP-07 · Impressão digital** (SHA-256 hex).
- OFX com FITID: `"ofx|" + cartao_id + "|" + fitid`.
- Demais casos: `cartao_id|data|valor_centavos|descricao_normalizada|ocorrencia`, em que `ocorrencia` é o ordinal (a partir de 1) entre linhas idênticas em (data, valor, descrição) no **mesmo arquivo**. Isso preserva dois cafés iguais no mesmo dia.
- Se a impressão já existe com `efetivada = 1` → `duplicada` e decisão `ignorar`.

**RN-IMP-08 · Conciliação** (evita duplicar o que já foi lançado à mão ou por recorrência).
- **Compra/encargo 1x:** candidata = compra do mesmo cartão, mesmo tipo, n = 1, mesmo valor, |data_compra − data| ≤ 3 dias e ainda sem transação efetivada vinculada. Escolher a de data mais próxima.
- **Parcela k/n de valor v na fatura F:** candidata = compra com n parcelas, `competencia_primeira_fatura = F − (k−1)`, parcela k de valor v e (mesmo estabelecimento **ou** |data_compra − data| ≤ 3 dias).
- Se houver candidata → `conciliavel` e decisão `conciliar`.

**RN-IMP-09 · Criação** (decisão `importar`).
- **Compra:** n = 1, primeira fatura = F.
- **Parcela k/n:** compra em modo `informado` com valor v, `valor_total = v·n`, primeira fatura = F − (k−1), parcelas de 1 a n.
- **Estorno:** compra tipo `estorno` 1x na fatura F.
- **Encargo:** tipo `encargo`, categoria "Tarifas e encargos".
- **Ganho:** importar fev (2/6) e depois mar (3/6) da mesma compra **concilia** com a compra criada na primeira importação, sem criar uma segunda.

**RN-IMP-10 · Sugestão de categoria.** Regra cujo `padrao` está contido no estabelecimento, escolhida nesta ordem:
1. maior comprimento do padrão;
2. origem `usuario` antes de `aprendida`;
3. maior `vezes_aplicada`.

Sem regra → "Outros", marcada como "sem sugestão".

**RN-IMP-11 · Recorrência sugerida.** O mesmo estabelecimento aparece em ≥ 2 competências distintas entre esta fatura e as duas anteriores, com valores a até ±10% da média → `recorrente_sugerido = 1`. Só mostra o indicador; não cria recorrência automaticamente.

**RN-IMP-12 · Padrões editáveis em lote.** Natureza `compartilhada`; pagador = titular do cartão.

**RN-IMP-13 · Confirmação.** Uma única transação (tudo ou nada):
- aplica as decisões;
- marca `efetivada = 1` em importar e conciliar;
- atualiza os totais;
- para cada categoria final diferente da sugerida, faz upsert de regra `aprendida` (padrão = estabelecimento);
- grava auditoria `confirmar_importacao`.

**RN-IMP-14 · Descartar.** `status = 'descartada'`. Não altera nenhum lançamento.

**RN-IMP-15 · Análises** (relatório "Análise de extratos", sobre `v_gastos` com `cartao_id`):
- total por mês, por categoria e os 10 estabelecimentos mais frequentes;
- assinaturas (compras de recorrência ou com recorrência sugerida) e custo anual (×12);
- variação mensal por categoria.

Oportunidades de redução, por regras fixas:
1. categoria com alta > 20% sobre a média das 2 competências anteriores;
2. estabelecimento com ≥ 8 transações em uma competência;
3. qualquer encargo ou tarifa > 0;
4. lista de assinaturas ativas com custo anual.

## RN-DSH: Indicadores do dashboard (competência M, por padrão o mês atual)

| Indicador | Fórmula |
|---|---|
| Renda total | Σ líquido de receitas não canceladas na competência M, exibida como recebido + previsto |
| Renda por pessoa | Mesma fórmula, agrupada por `usuario_id` |
| Despesas totais | Σ `v_gastos.valor` com `conta_como_consumo = 1` e competência M, dividido em realizado e previsto |
| Saldo do mês | Renda total − despesas totais (e a versão "realizado": recebidas − gastos realizados) |
| Despesas pendentes | Σ despesas `pendente` com competência ≤ M (inclui atrasadas) |
| Faturas em aberto | Σ saldo devedor das faturas ≥ início do controle com status `fechada`, `parcial` ou `vencida`, mais o total da fatura `aberta` |
| Parcelas futuras | Σ parcelas ativas de compras com n > 1 e competência > M (≥ início do controle) |
| % renda comprometida | `MulRatio(despesas totais, 10000, renda total)` em bp. Renda 0 → `null` ("sem renda no mês") |
| Destinado à economia | Σ contribuições de meta positivas com data em M + Σ `v_gastos` com `conta_como_consumo = 0` na competência M |
| Próximos compromissos (30 dias) | Despesas pendentes por vencimento, faturas não pagas por vencimento, receitas previstas, ocorrências de recorrência ainda não geradas (virtuais). **Parcelas não aparecem individualmente; aparecem pela fatura.** |

**Gráficos:**
- Receitas × despesas das 6 competências até M.
- Renda Wesley × Marília.
- Gastos por categoria raiz.
- Gasto em cartão por competência: 6 meses passados + 6 futuros.
- Orçado × executado (RN-ORC).
- Saldo projetado (RN-PRJ, cenário base).

## RN-PRJ: Projeções

**Classes de valor (sempre separadas na resposta):**
- **Realizado:** recebido ou pago.
- **Previsto:** registro existente ou modelo de recorrência/parcela conhecido.
- **Estimado:** derivado do histórico.

**RN-PRJ-01 · Histórico.**
- Janela H = últimas `familia.meses_media_historica` (padrão 6) competências **fechadas**. Meses sem lançamento contam como 0.
- Se houver menos de 3 meses desde o primeiro lançamento, usar apenas os meses disponíveis.
- Sem histórico → estimativas = 0, com o aviso `HISTORICO_INSUFICIENTE`.

**RN-PRJ-02 · Receitas do mês futuro m, por usuário u.**
- `Fixas(m)` = receitas fixas registradas em m + ocorrências **virtuais** de recorrências fixas ainda não materializadas. Não somar a ocorrência virtual se já existir a materializada para a mesma vaga.
- `Vreg(m)` = variáveis previstas registradas ou de recorrência em m.
- Histórico variável Hu = série mensal de variáveis recebidas por u em H, com `Hmin`, `Hmed` (MediaInteira) e `Hmax`.

| Cenário | Se Vreg(m) > 0 | Se Vreg(m) = 0 |
|---|---|---|
| Conservador | `MulRatio(Vreg, 8, 10)` | `Hmin` |
| Base | `Vreg` | `Hmed` |
| Otimista | `max(Vreg, Hmed)` | `Hmax` |

A parcela de Vreg é classe **previsto**; a parcela vinda de H é classe **estimado**. Receitas atrasadas não entram (RN-REC-04).

**RN-PRJ-03 · Despesas do mês futuro m.**
- `Recorrentes(m)`: despesas e compras de recorrência (materializadas ou virtuais), classe previsto.
- `Comprometido(m)` = parcelas ativas não recorrentes em m + despesas avulsas não recorrentes com competência m, classe previsto.
- `G` = média mensal em H de `v_gastos` não recorrentes, de consumo.
- `G_s`: conservador = `MulRatio(G, 11, 10)`; base = G; otimista = `MulRatio(G, 9, 10)`.
- `Estimado_s(m) = max(0, G_s − Comprometido(m))`. O que já está comprometido "consome" a média e evita dupla contagem.
- `Despesas_s(m) = Recorrentes(m) + Comprometido(m) + Estimado_s(m)`.
- `Aportes(m)` = Σ contribuição mensal planejada de metas `ativa` com prazo NULL ou ≥ m. Linha separada.

**RN-PRJ-04 · Saldo acumulado.**
- `S0` = saldo disponível hoje (RN-CTA-02).
- Mês atual (parcial): `S(m0) = S0` + receitas previstas não atrasadas com data ≥ hoje − despesas pendentes com competência ≤ m0 − saldo devedor das faturas com competência ≤ m0 − `MulRatio(Estimado_s(m0), dias_restantes, dias_do_mês)`.
- Meses seguintes: `S(m) = S(m−1) + Receitas_s(m) − Despesas_s(m) − Aportes(m)`.

**RN-PRJ-05 · Horizontes.**
- 3, 6 e 12 meses = m1..mN.
- **30 dias** = fluxo diário de hoje a hoje + 30, só com itens datados (receitas previstas, despesas pendentes, faturas por vencimento, ocorrências virtuais), saldo corrente a partir de S0 e **sem estimativas**. O cenário conservador aplica 8/10 às variáveis previstas.

**RN-PRJ-06 · Imutabilidade.**
- Projeções não são gravadas como dados.
- O snapshot automático (base, 12 meses) é gravado na primeira consulta de cada mês, com `versao_algoritmo`. Mudar uma fórmula exige incrementar `projecao.VersaoAlgoritmo`.

**Exemplo numérico (caso de teste 11), competência 2027-01.**

Entradas:
- Fixas: Wesley 7.000,00 + Marília 9.000,00 = 16.000,00.
- Marília tem plantões previstos de 3.000,00 (Vreg) e Hmed de 2.500,00.
- Wesley não tem Vreg; histórico variável [0; 1.500; 0; 2.000; 500; 0] → Hmin 0, Hmed 666,67, Hmax 2.000.
- Recorrentes 8.000,00. Comprometido 1.500,00 (parcelas 1.200,00 + boleto 300,00). G = 4.000,00. Sem aportes.

| | Conservador | Base | Otimista |
|---|---|---|---|
| Receitas | 16.000 + 2.400 + 0 = **18.400,00** | 16.000 + 3.000 + 666,67 = **19.666,67** | 16.000 + 3.000 + 2.000 = **21.000,00** |
| Estimado (G_s − 1.500) | 4.400 − 1.500 = 2.900,00 | 2.500,00 | 3.600 − 1.500 = 2.100,00 |
| Despesas | **12.400,00** | **12.000,00** | **11.600,00** |
| Resultado | **6.000,00** | **7.666,67** | **9.400,00** |

## RN-DIV: Divisão familiar (por competência M)

**RN-DIV-01 · Base de cálculo.**
- **D** = Σ `v_gastos` de consumo **compartilhados** na competência M.
- **D_pago** = a mesma soma restrita a `realizado = 1`.
- **P_u** = parte de D_pago com `pago_por = u`.

**RN-DIV-02 · Pesos (em bp, sempre somando 10000).**
- **Igualitária:** 5000/5000.
- **Proporcional:** `Ratear(10000, [R_W, R_M])`, em que R_u é a renda líquida recebida por u:
  - `mes`: na própria competência M;
  - `media_3m`: soma de M−3 a M−1.
  - Se ΣR = 0 na base `media_3m`, tentar `mes`. Se ainda for 0, usar igualitária com o aviso `RENDA_ZERO_DIVISAO_IGUAL`.
- **Personalizada:** `usuarios.divisao_personalizada_bp`. A soma deve ser 10000; caso contrário, erro `PERCENTUAIS_INVALIDOS` ao salvar.

**RN-DIV-03 · Cotas.**
- Planejada: `Q_u = Ratear(D, pesos)`.
- Para comparação com o realizado: `Qp_u = Ratear(D_pago, pesos)`.

**RN-DIV-04 · Ajustes.**
- **Individual pago pelo outro:** I_u = Σ gastos realizados `individual` com pagador u e beneficiário ≠ u. Gera crédito para u e débito igual para o beneficiário.
- **Acertos:** A_u = Σ transferências `acerto_divisao` com origem em conta de u − Σ com destino em conta de u.

**RN-DIV-05 · Saldo.**
- `Saldo_u = P_u − Qp_u + I_u − I_recebido_u + A_u`.
- Invariante: `Saldo_W + Saldo_M = 0`.
- Sugestão de acerto: quem tem saldo negativo transfere |saldo| para o outro.
- O acumulado do período é a soma mês a mês.

**Exemplo (caso de teste 7).**
- Base `mes`: renda de Marília 6.000, de Wesley 4.000 → pesos M = 6000 bp, W = 4000 bp.
- Compartilhado pago de R$ 5.000,00: Marília pagou 4.500,00, Wesley 500,00.
- Cotas: Marília 3.000,00, Wesley 2.000,00.
- Saldos: Marília +1.500,00, Wesley −1.500,00. Sugestão: Wesley transfere R$ 1.500,00 para Marília.
- Depois do acerto registrado, os dois saldos ficam em 0.

**Exemplo de arredondamento:** D = R$ 100,01 na igualitária → `Ratear(10001, [5000, 5000])` → Wesley (menor id) 50,01 e Marília 50,00.

## RN-MET: Metas e reserva

**RN-MET-01 · Acumulado** = Σ contribuições não excluídas, que nunca pode ficar negativo (erro `RETIRADA_MAIOR_QUE_SALDO`). **Progresso** = `min(10000, MulRatio(acumulado, 10000, alvo))` em bp.

**RN-MET-02 · Contribuição com movimentação.**
- Se a meta tem `conta_id` e o usuário marca "movimentar dinheiro", cria uma transferência `aporte_meta` (ou `resgate_meta`) da conta escolhida para a conta da meta, vinculada à contribuição, **na mesma transação**.
- Sem conta, a contribuição é apenas uma reserva lógica.

**RN-MET-03 · Previsão de conclusão.**
- Se a contribuição planejada C > 0: meses = ⌈(alvo − acumulado)/C⌉ e a data prevista é o mês atual + meses.
- Situação `no_prazo` se a data prevista ≤ prazo; caso contrário `atrasada`.
- Atingir o alvo **sugere** concluir; não conclui automaticamente.

**RN-MET-04 · Indicador de reserva.**
- `Reserva` = Σ acumulado das metas `reserva_emergencia` não excluídas.
- `Essencial` = MediaInteira, em H, de `v_gastos` com `essencial = 1` e `conta_como_consumo = 1`.
- Meses cobertos, em décimos: `MulRatio(Reserva, 10, Essencial)`.
- Essencial = 0 → `null`.

**Exemplo:** reserva de R$ 30.000,00 e essencial médio de R$ 6.000,00 → 50 décimos → **5,0 meses**.

## RN-ORC: Orçamentos (planejado × executado)

- Um valor por categoria **raiz** de despesa por competência.
- "Copiar do mês anterior" faz upsert.
- **Executado** = Σ `v_gastos` na competência por `categoria_raiz_id` (todos os não cancelados).
- Uso em bp = executado/planejado. Alertas: ≥ 8000 (atenção) e > 10000 (estourado).

## RN-REL: Relatórios

**Filtros comuns:** competência inicial e final (máximo 24 meses), usuário, natureza, categoria raiz, cartão.

**Exportação CSV:** separador `;`, UTF-8 **com BOM**, vírgula decimal sem símbolo de moeda, datas DD/MM/AAAA, cabeçalhos em português.

| Relatório | Definição |
|---|---|
| Receitas × despesas | Por competência: renda (RN-DSH), gastos de consumo, resultado |
| Por categoria | `v_gastos` agrupado por raiz e subcategoria |
| Individual × compartilhado | `v_gastos` por natureza, pagador e beneficiário |
| Por cartão | `v_gastos` com `cartao_id`, por cartão e competência |
| Parcelamentos ativos | RN-CAR-14 com parcelas restantes e valor restante |
| Evolução patrimonial | Por fim de mês: Σ saldos de todas as contas ativas (RN-CTA-01 na data) − comprometido de todos os cartões (RN-CAR-09 recalculado na data) |
| Despesas recorrentes | Recorrências ativas com custo mensal equivalente (anual ÷ 12) |
| Contas atrasadas | Despesas e receitas com status derivado `atrasada`, mais faturas `vencida` |
| Planejado × realizado | RN-ORC e snapshot de projeção do mês × valores realizados |
| Comparação mensal | Duas competências lado a lado por categoria, com variação absoluta e em bp |

## RN-AUT: Autenticação e acesso

**RN-AUT-01 · Login.**
- `login` sem distinção de maiúsculas + senha.
- Após 5 falhas em 15 min para o mesmo login → bloqueio de 15 min (`LOGIN_BLOQUEADO`, em memória).
- Mensagem de erro genérica, que não revela se o login existe.

**RN-AUT-02 · Sessão.**
- Token aleatório de 32 bytes (`crypto/rand`) no cookie `fin_sessao` (`HttpOnly`, `SameSite=Strict`, `Path=/`).
- O banco guarda só o SHA-256 do token.
- Validade de 30 dias, renovada a cada uso (deslizante).
- Logout revoga a sessão.

**RN-AUT-03 · Proteção de escrita.** Requisições que não são GET exigem o cabeçalho `X-Requested-With: financas` (defesa CSRF em conjunto com `SameSite=Strict`).

**RN-AUT-04 · Senhas.**
- Mínimo de 10 caracteres.
- Trocar a própria senha exige a senha atual.
- Redefinir a senha do cônjuge exige a senha **do próprio** usuário.
- A CLI `reset-senha --login X` funciona com o servidor rodando (usa o mesmo banco).
- Trocar a senha revoga as outras sessões do usuário.

**RN-AUT-05 · Painel.**
- Um usuário gera um token de dispositivo com descrição e validade de 365 dias. A URL `/painel?chave=...` troca o token por uma sessão `painel` e remove a chave da URL.
- A sessão `painel` só acessa GET de dashboard, projeção e metas; o resto devolve 403 `SOMENTE_LEITURA`.
- Pode ser revogada em Configurações → Dispositivos.

**RN-AUT-06 · Permissões.** Os dois usuários têm acesso total aos dados da família. "Individual" é atribuição, não privacidade. Toda escrita registra o autor na auditoria.

---

## Próximos passos

**Para ajustar a especificação**, preciso de três coisas:

1. A saída dos comandos de `AUDITORIA.md` §4, se o projeto Lovable existir.
2. Os bancos dos cartões, com uma linha de exemplo do CSV ou OFX de cada um (valores mascarados).
3. O sistema operacional da máquina de desenvolvimento.

Nada disso bloqueia a próxima entrega.

**Para continuar**, responda **"continuar"** e eu envio a Entrega 2 (`API_CONTRACTS.md` e `TESTING.md`), já usando os códigos de regra e de erro definidos aqui.