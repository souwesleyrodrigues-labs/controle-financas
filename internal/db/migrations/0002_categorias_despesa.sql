-- Categorias raiz de despesa (DATABASE.md §6).
INSERT INTO categorias (nome, tipo, essencial, conta_como_consumo, sistema, ordem, criado_em, atualizado_em)
SELECT nome, 'despesa', essencial, consumo, sistema, ordem,
       strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now')
FROM (
  SELECT 'Moradia' AS nome, 1 AS essencial, 1 AS consumo, 0 AS sistema, 1 AS ordem
  UNION ALL SELECT 'Alimentação', 1, 1, 0, 2
  UNION ALL SELECT 'Supermercado', 1, 1, 0, 3
  UNION ALL SELECT 'Saúde', 1, 1, 0, 4
  UNION ALL SELECT 'Transporte', 1, 1, 0, 5
  UNION ALL SELECT 'Combustível', 1, 1, 0, 6
  UNION ALL SELECT 'Educação', 1, 1, 0, 7
  UNION ALL SELECT 'Contas domésticas', 1, 1, 0, 8
  UNION ALL SELECT 'Despesas com o bebê', 1, 1, 0, 9
  UNION ALL SELECT 'Seguros', 1, 1, 0, 10
  UNION ALL SELECT 'Impostos', 1, 1, 0, 11
  UNION ALL SELECT 'Restaurantes e delivery', 0, 1, 0, 12
  UNION ALL SELECT 'Lazer', 0, 1, 0, 13
  UNION ALL SELECT 'Assinaturas', 0, 1, 0, 14
  UNION ALL SELECT 'Vestuário', 0, 1, 0, 15
  UNION ALL SELECT 'Outros', 0, 1, 0, 16
  UNION ALL SELECT 'Investimentos', 0, 0, 0, 17
  UNION ALL SELECT 'Tarifas e encargos', 0, 1, 1, 18
);
