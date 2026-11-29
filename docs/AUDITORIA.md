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
