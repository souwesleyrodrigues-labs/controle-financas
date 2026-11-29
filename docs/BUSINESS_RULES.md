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
