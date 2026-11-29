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
