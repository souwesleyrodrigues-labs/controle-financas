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
