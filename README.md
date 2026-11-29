# Finanças da Família: MVP

Sistema financeiro doméstico para Wesley e Marília, rodando num binário único (API Go + SPA React embutida + SQLite) pensado para o Galaxy S10+ com Termux. A especificação completa está em `roteiro.md` e foi separada nos arquivos de `docs/`.

## Escopo do MVP

| Módulo | Situação | Regras cobertas |
|---|---|---|
| Login, sessão, troca de senha, CLI `reset-senha` | ✅ | RN-AUT-01 a 04 |
| Contas com saldo calculado, transferências | ✅ | RN-CTA-01/02, RN-TRF-01 |
| Categorias (seed de despesa + receita por pessoa) | ✅ | DATABASE.md §6 |
| Receitas (prevista/recebida/cancelada, "atrasada" derivada) | ✅ | RN-REC-01 a 04 |
| Despesas fora do cartão, carnê parcelado | ✅ | RN-DES-01 a 06 |
| Cartões, faturas sob demanda, compras parceladas, pagamento, estorno, exclusão | ✅ | RN-CAR-01 a 14 (exceto edição de valor, ver abaixo) |
| Dashboard do mês (KPIs, gráficos, próximos 30 dias) | ✅ | RN-DSH (sem orçamento e projeção) |
| Recorrências (receita, despesa, cartão; mensal e anual), "Repetir todo mês" nos formulários | ✅ | RN-RCR-01 a 03, caso de teste 10 |
| Agenda interna: recorrências às 00:05 e na partida, limpeza de sessões às 04:00 | ✅ | ARCHITECTURE.md §6 |
| Divisão familiar (igualitária, proporcional à renda, percentuais fixos), saldo acumulado e registro de acerto | ✅ | RN-DIV-01 a 05, caso de teste 7 |
| Projeções: 30 dias e 3/6/12 meses, cenários conservador/base/otimista, snapshot mensal automático; saldo projetado no dashboard | ✅ | RN-PRJ-01 a 06, caso de teste 11 |
| Importação de faturas: CSV (Nubank pré-configurado; outros bancos por mapeamento de colunas) e OFX; conciliação, duplicatas, sugestão e aprendizado de categoria, edição em lote | ✅ | RN-IMP-01 a 14, caso de teste 9 |
| Metas (aportes e retiradas, com ou sem mover dinheiro entre contas), previsão de conclusão e indicador de reserva de emergência | ✅ | RN-MET-01 a 04 |
| Orçamento por categoria: planejado × executado, alertas, copiar do mês anterior; cartões no dashboard | ✅ | RN-ORC |
| Relatórios: 10 tipos da RN-REL + análise de extratos (RN-IMP-15), com filtros, gráficos e exportação CSV | ✅ | RN-REL, RN-IMP-15 |
| Backup `age`, painel/TV, lixeira | ⏳ próximas fases | — |

O esquema completo (`0001_inicial.sql`) já está aplicado, extraído literalmente de `docs/DATABASE.md`, então as próximas fases entram sem migração de tabelas.

## Como rodar (desenvolvimento)

Pré-requisitos: Go ≥ 1.22 e Node 22 (instalado em `~/.local/node`; o Makefile já o coloca no PATH).

```bash
make init-dev      # cria dev/config.env e dev/financas.db, pergunta as senhas
make dev-api       # API em http://127.0.0.1:8080
make dev-web       # Vite em http://localhost:5173 (proxy de /api para :8080)
```

Sem `make` instalado (`sudo apt install make`), os comandos equivalentes estão no `Makefile`.

## Build e testes

```bash
make test          # go test ./... (inclui os casos 1, 4, 5, 6, 7, 9, 10, 11 e 12 do roteiro)
make test-web      # vitest (dinheiro e datas sem float nem fuso)
make build         # web + binário local em dist/financas-server
make build-arm64   # binário estático linux/arm64 para o Termux (~12 MB)
```

No aparelho: `./financas-server init` uma vez e depois `./financas-server serve`. A configuração fica em `~/financas/config.env` (ver `docs/ARCHITECTURE.md` §8).

## Simplificações conscientes do MVP

- **SQL no pacote `servico`**: não há pacote `repo` separado; as regras puras continuam isoladas em `internal/dominio`.
- **Edição de compra de cartão**: só os campos sempre editáveis (descrição, categoria, natureza, pagador). Para mudar valor ou parcelas: excluir e lançar de novo (fatura aberta) ou estornar.
- **Formulários** em estado controlado simples, sem React Hook Form/Zod; a validação é toda no backend.
- **Invalidação de cache**: toda mutação invalida todas as consultas (os dados são interligados e o volume é pequeno).
- **Agenda interna**: backup diário, purga da lixeira e snapshot de projeção entram junto com os respectivos módulos.
- **Configuração da divisão não é versionada** (a tabela `familia` tem uma linha só): mudar o modelo recalcula também os meses passados e pode reabrir saldos já acertados.
- **Projeção, itens futuros já pagos**: uma conta de mês futuro paga antecipadamente já saiu do saldo de hoje, então não entra de novo em Recorrentes/Comprometido daquele mês.
- **Projeção, aviso `HISTORICO_CURTO`** (extra ao roteiro): avisa quando a janela tem menos de 3 meses fechados.
- **Snapshot de projeção**: é gravado (base, 12 meses), mas a comparação "projetado × realizado" fica para os relatórios.
- **Importação, layouts**: só o Nubank (`date,title,amount`) vem pré-configurado. Para outros bancos, inclusive o Santander, use OFX quando houver; para CSV, o sistema sugere o mapeamento de colunas e ele fica salvo por cartão.
- **Importação, linhas não lidas** aparecem logo após o envio, mas não ficam gravadas (o arquivo não é armazenado).
- **Orçamento, alertas**: "atenção" (≥ 80%) e "estourou" (> 100%) comparam os centavos exatos; o percentual arredondado é só para exibir.
- **Relatórios, "pessoa"**: nos gastos, o filtro de pessoa considera quem pagou. Evolução patrimonial não projeta meses futuros.
- **Recorrência com início no passado** gera também as ocorrências passadas (como previstas/pendentes); a tela avisa antes de criar.
