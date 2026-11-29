// Espelho dos DTOs do backend (snake_case, dinheiro em centavos).

export interface ErroAPI {
  codigo: string;
  mensagem: string;
  campos?: Record<string, string>;
}

export interface Usuario {
  id: number;
  nome: string;
  login: string;
  cor: string;
  conta_padrao_id: number | null;
}

export interface Conta {
  id: number;
  nome: string;
  tipo: 'corrente' | 'poupanca' | 'carteira' | 'investimento' | 'reserva';
  instituicao: string | null;
  titular_usuario_id: number | null;
  saldo_inicial_centavos: number;
  data_saldo_inicial: string;
  liquida: boolean;
  ativa: boolean;
  saldo_atual_centavos: number;
}

export interface Categoria {
  id: number;
  nome: string;
  tipo: 'receita' | 'despesa';
  categoria_pai_id: number | null;
  usuario_id: number | null;
  essencial: boolean;
  conta_como_consumo: boolean;
  sistema: boolean;
  ativa: boolean;
}

export interface Receita {
  id: number;
  descricao: string;
  valor_bruto_centavos: number;
  valor_liquido_centavos: number;
  usuario_id: number;
  categoria_id: number;
  categoria_nome: string;
  origem: string | null;
  tipo_renda: 'fixa' | 'variavel';
  data_prevista: string;
  data_recebimento: string | null;
  competencia: string;
  status: 'prevista' | 'recebida' | 'cancelada';
  status_exibido: 'prevista' | 'recebida' | 'cancelada' | 'atrasada';
  conta_id: number | null;
  observacoes: string | null;
  recorrencia_id: number | null;
}

export interface Despesa {
  id: number;
  descricao: string;
  valor_centavos: number;
  categoria_id: number;
  categoria_nome: string;
  tipo_despesa: 'fixa' | 'variavel' | 'eventual';
  pago_por_usuario_id: number;
  natureza: 'individual' | 'compartilhada';
  beneficiario_usuario_id: number | null;
  data_compra: string | null;
  competencia: string;
  data_vencimento: string | null;
  data_pagamento: string | null;
  forma_pagamento: string;
  conta_id: number | null;
  status: 'pendente' | 'paga' | 'cancelada';
  status_exibido: 'pendente' | 'paga' | 'cancelada' | 'atrasada';
  grupo_parcelamento: string | null;
  parcela_numero: number | null;
  parcela_total: number | null;
  observacoes: string | null;
  recorrencia_id: number | null;
}

export type StatusFatura = 'anterior_ao_controle' | 'aberta' | 'paga' | 'parcial' | 'fechada' | 'vencida';

export interface Fatura {
  id: number | null;
  cartao_id: number;
  competencia: string;
  data_fechamento: string;
  data_vencimento: string;
  total_centavos: number;
  pago_centavos: number;
  saldo_devedor_centavos: number;
  credito_centavos: number;
  status: StatusFatura;
}

export interface Cartao {
  id: number;
  nome: string;
  instituicao: string;
  bandeira: string | null;
  final_numero: string | null;
  titular_usuario_id: number;
  limite_centavos: number;
  dia_fechamento: number;
  dia_vencimento: number;
  cor: string;
  conta_pagamento_padrao_id: number | null;
  competencia_inicio_controle: string;
  ativo: boolean;
  comprometido_centavos: number;
  limite_disponivel_centavos: number;
  fatura_atual: Fatura;
}

export interface PontoCompetencia {
  competencia: string;
  valor_centavos: number;
}

export interface CartaoDetalhe extends Cartao {
  faturas: Fatura[];
  parcelamentos_ativos: {
    compra_id: number;
    descricao: string;
    num_parcelas: number;
    valor_total_centavos: number;
    parcelas_restantes: number;
    valor_restante_centavos: number;
    ultima_competencia: string;
  }[];
  comprometimento_12m: PontoCompetencia[];
}

export interface ParcelaFatura {
  id: number;
  compra_id: number;
  tipo: 'compra' | 'estorno' | 'encargo' | 'tarifa';
  descricao: string;
  data_compra: string;
  numero: number;
  num_parcelas: number;
  valor_centavos: number;
  categoria_id: number;
  categoria_nome: string;
  natureza: 'individual' | 'compartilhada';
  pago_por_usuario_id: number;
  beneficiario_usuario_id: number | null;
  estornada: boolean;
  recorrente: boolean;
}

export interface FaturaDetalhe extends Fatura {
  cartao_nome: string;
  parcelas: ParcelaFatura[];
  pagamentos: {
    id: number;
    conta_id: number;
    pago_por_usuario_id: number;
    valor_centavos: number;
    data_pagamento: string;
    observacoes: string | null;
  }[];
}

export interface Transferencia {
  id: number;
  conta_origem_id: number;
  conta_destino_id: number;
  valor_centavos: number;
  data: string;
  tipo: 'movimentacao' | 'acerto_divisao' | 'aporte_meta' | 'resgate_meta';
  descricao: string | null;
}

export interface Compromisso {
  tipo: 'despesa' | 'fatura' | 'receita';
  id: number;
  descricao: string;
  data: string;
  valor_centavos: number;
  atrasado: boolean;
  cartao_id?: number;
  competencia?: string;
}

export interface Dashboard {
  competencia: string;
  hoje: string;
  renda_recebida_centavos: number;
  renda_prevista_centavos: number;
  renda_total_centavos: number;
  renda_por_pessoa: { usuario_id: number; recebido_centavos: number; previsto_centavos: number }[];
  despesas_realizadas_centavos: number;
  despesas_previstas_centavos: number;
  despesas_totais_centavos: number;
  saldo_mes_centavos: number;
  saldo_mes_realizado_centavos: number;
  despesas_pendentes_centavos: number;
  faturas_em_aberto_centavos: number;
  parcelas_futuras_centavos: number;
  renda_comprometida_bp: number | null;
  destinado_economia_centavos: number;
  saldo_disponivel_centavos: number;
  receitas_atrasadas: Compromisso[];
  proximos_compromissos: Compromisso[];
  serie_6m: { competencia: string; receitas_centavos: number; despesas_centavos: number }[];
  gastos_por_categoria: { categoria_id: number; nome: string; valor_centavos: number }[];
  cartao_por_competencia: PontoCompetencia[];
}

export type AlvoRecorrencia = 'receita' | 'despesa' | 'compra_cartao';

export interface Recorrencia {
  id: number;
  alvo: AlvoRecorrencia;
  descricao: string;
  valor_centavos: number;
  valor_bruto_centavos: number | null;
  frequencia: 'mensal' | 'anual';
  dia: number;
  mes: number | null;
  data_inicio: string;
  data_fim: string | null;
  categoria_id: number;
  categoria_nome: string;
  usuario_id: number;
  natureza: 'individual' | 'compartilhada' | null;
  beneficiario_usuario_id: number | null;
  tipo_renda: 'fixa' | 'variavel' | null;
  tipo_despesa: 'fixa' | 'variavel' | 'eventual' | null;
  forma_pagamento: string | null;
  conta_id: number | null;
  cartao_id: number | null;
  cartao_nome: string | null;
  origem: string | null;
  ativa: boolean;
  encerrada: boolean;
  observacoes: string | null;
  custo_mensal_centavos: number;
  proxima_ocorrencia: string | null;
  ocorrencias_geradas: number;
}

export interface ListaRecorrencias {
  itens: Recorrencia[];
  renda_mensal_centavos: number;
  despesa_mensal_centavos: number;
}

export type ModeloDivisao = 'igualitaria' | 'proporcional' | 'personalizada';

export interface ConfigDivisao {
  modelo: ModeloDivisao;
  base_renda: 'mes' | 'media_3m';
  personalizados: { usuario_id: number; bp: number }[];
}

export interface PessoaDivisao {
  usuario_id: number;
  renda_base_centavos: number;
  peso_bp: number;
  cota_centavos: number;
  cota_paga_centavos: number;
  pago_centavos: number;
  individual_pago_centavos: number;
  individual_recebido_centavos: number;
  acertos_centavos: number;
  saldo_centavos: number;
}

export interface SugestaoAcerto {
  de_usuario_id: number;
  para_usuario_id: number;
  valor_centavos: number;
}

export interface SaldoPessoa {
  usuario_id: number;
  saldo_centavos: number;
}

export interface Divisao {
  competencia: string;
  modelo: ModeloDivisao;
  base_renda: 'mes' | 'media_3m';
  base_usada: '' | 'mes' | 'media_3m';
  avisos: string[];
  pessoas: PessoaDivisao[];
  compartilhado_centavos: number;
  compartilhado_pago_centavos: number;
  compartilhado_pendente_centavos: number;
  sugestao: SugestaoAcerto | null;
  acumulado_desde: string;
  acumulado: SaldoPessoa[];
  sugestao_acumulada: SugestaoAcerto | null;
  historico: { competencia: string; compartilhado_centavos: number; saldos: SaldoPessoa[] }[];
  individuais: { descricao: string; origem: string; valor_centavos: number; pago_por_usuario_id: number; beneficiario_usuario_id: number }[];
  acertos: Transferencia[];
}

export type CenarioProj = 'conservador' | 'base' | 'otimista';

export interface ReceitasProj {
  fixas_centavos: number;
  variaveis_previstas_centavos: number;
  variaveis_estimadas_centavos: number;
  total_centavos: number;
}

export interface MesProj {
  competencia: string;
  receitas: ReceitasProj;
  receitas_por_usuario: (ReceitasProj & { usuario_id: number })[];
  despesas: { recorrentes_centavos: number; comprometido_centavos: number; estimado_centavos: number; total_centavos: number };
  aportes_centavos: number;
  resultado_centavos: number;
  saldo_centavos: number;
}

export interface ItemFluxo {
  tipo: 'receita' | 'despesa' | 'fatura';
  descricao: string;
  valor_centavos: number;
  virtual: boolean;
  atrasado: boolean;
  cartao_id?: number;
  competencia?: string;
}

export interface CenarioProjecao {
  cenario: CenarioProj;
  mes_atual: {
    competencia: string;
    receitas_previstas_centavos: number;
    despesas_pendentes_centavos: number;
    faturas_a_pagar_centavos: number;
    estimado_restante_centavos: number;
    dias_restantes: number;
    saldo_centavos: number;
  };
  meses: MesProj[];
  fluxo_30_dias: { data: string; itens: ItemFluxo[]; saldo_centavos: number }[];
  menor_saldo_30_dias: { quando: string; valor_centavos: number };
  menor_saldo_meses: { quando: string; valor_centavos: number };
}

export interface Projecao {
  hoje: string;
  competencia_atual: string;
  versao_algoritmo: number;
  avisos: string[];
  saldo_inicial_centavos: number;
  historico: {
    de: string | null;
    ate: string | null;
    meses: number;
    gasto_medio_centavos: number;
    renda_variavel_por_usuario: { usuario_id: number; min_centavos: number; media_centavos: number; max_centavos: number }[];
  };
  cenarios: CenarioProjecao[];
}

export interface LayoutCSV {
  delimitador: ',' | ';' | 'tab';
  codificacao: 'utf-8' | 'iso-8859-1';
  linhas_ignorar_inicio: number;
  tem_cabecalho: boolean;
  coluna_data: number;
  coluna_descricao: number;
  coluna_valor: number;
  formato_data: 'DD/MM/AAAA' | 'AAAA-MM-DD' | 'DD/MM/AA';
  separador_decimal: ',' | '.';
  sinal_compra: 'positivo' | 'negativo';
}

export interface ErroLinha {
  linha: number;
  motivo: string;
}

export interface PreviaArquivo {
  formato: 'csv' | 'ofx';
  linhas: string[] | null;
  layout_sugerido: LayoutCSV;
  modelo: string;
  colunas: string[] | null;
  linhas_lidas: number;
  erros: ErroLinha[] | null;
}

export interface Importacao {
  id: number;
  cartao_id: number;
  cartao_nome: string;
  competencia_fatura: string;
  formato: 'csv' | 'ofx';
  nome_arquivo: string;
  status: 'em_revisao' | 'confirmada' | 'descartada';
  total_linhas: number;
  total_novas: number;
  total_duplicadas: number;
  total_conciliadas: number;
  total_ignoradas: number;
  criado_por: number;
  criado_em: string;
  confirmado_em: string | null;
}

export interface TransacaoImportada {
  id: number;
  linha: number;
  data: string;
  descricao_original: string;
  estabelecimento: string;
  valor_centavos: number;
  tipo_detectado: 'compra' | 'parcela' | 'estorno' | 'pagamento' | 'encargo' | 'saldo_anterior';
  parcela_numero: number | null;
  parcela_total: number | null;
  recorrente_sugerido: boolean;
  categoria_sugerida_id: number | null;
  situacao: 'nova' | 'duplicada' | 'conciliavel' | 'ignoravel';
  decisao: 'importar' | 'conciliar' | 'ignorar';
  compra_conciliada_id: number | null;
  compra_conciliada_descricao: string | null;
  categoria_final_id: number | null;
  natureza_final: 'individual' | 'compartilhada' | null;
  beneficiario_final_id: number | null;
  pago_por_final_id: number | null;
  compra_gerada_id: number | null;
  efetivada: boolean;
}

export interface ImportacaoDetalhe extends Importacao {
  transacoes: TransacaoImportada[];
  resumo: { importar_qtd: number; importar_centavos: number; conciliar_qtd: number; ignorar_qtd: number; total_arquivo_centavos: number };
  linhas_com_erro: ErroLinha[];
}

export interface RegraCategorizacao {
  id: number;
  padrao: string;
  categoria_id: number;
  categoria_nome: string;
  origem: 'usuario' | 'aprendida';
  vezes_aplicada: number;
}

export type TipoMeta = 'reserva_emergencia' | 'viagem' | 'reforma' | 'compra_bem' | 'educacao' | 'investimento' | 'outro';

export interface Meta {
  id: number;
  nome: string;
  tipo: TipoMeta;
  valor_alvo_centavos: number;
  prazo: string | null;
  contribuicao_mensal_planejada_centavos: number;
  conta_id: number | null;
  status: 'ativa' | 'pausada' | 'concluida';
  concluida_em: string | null;
  observacoes: string | null;
  acumulado_centavos: number;
  progresso_bp: number;
  previsao: { situacao: 'atingida' | 'no_prazo' | 'atrasada' | 'sem_prazo' | 'sem_previsao'; meses: number | null; competencia: string | null };
  aportado_no_mes_centavos: number;
}

export interface Reserva {
  acumulado_centavos: number;
  essencial_medio_centavos: number;
  meses_cobertos_decimos: number | null;
  janela_de: string | null;
  janela_ate: string | null;
  janela_meses: number;
}

export interface Contribuicao {
  id: number;
  meta_id: number;
  usuario_id: number;
  valor_centavos: number;
  data: string;
  transferencia_id: number | null;
  conta_outra_id: number | null;
  observacoes: string | null;
}

export interface LinhaOrcamento {
  categoria_id: number;
  nome: string;
  essencial: boolean;
  planejado_centavos: number | null;
  executado_centavos: number;
  media_3m_centavos: number;
  uso_bp: number | null;
  alerta: 'ok' | 'atencao' | 'estourado';
}

export interface Orcamento {
  competencia: string;
  linhas: LinhaOrcamento[];
  planejado_centavos: number;
  executado_orcado_centavos: number;
  executado_fora_centavos: number;
  disponivel_centavos: number;
  uso_bp: number | null;
  alerta: 'ok' | 'atencao' | 'estourado';
  tem_orcamento_anterior: boolean;
}

export type FiltroRelatorio = 'periodo' | 'competencia' | 'duas_competencias' | 'usuario' | 'natureza' | 'categoria' | 'cartao';

export interface DefRelatorio {
  tipo: string;
  titulo: string;
  descricao: string;
  filtros: FiltroRelatorio[];
}

export interface ColunaRelatorio {
  chave: string;
  titulo: string;
  tipo: 'texto' | 'dinheiro' | 'data' | 'competencia' | 'bp' | 'inteiro';
}

export type LinhaRelatorio = Record<string, string | number | null>;

export interface SecaoRelatorio {
  titulo: string;
  nota?: string;
  colunas: ColunaRelatorio[];
  linhas: LinhaRelatorio[];
  totais?: LinhaRelatorio;
  vazio?: string;
}

export interface Relatorio {
  tipo: string;
  titulo: string;
  descricao: string;
  periodo: string;
  secoes: SecaoRelatorio[];
  grafico?: { tipo: 'barras' | 'barras_empilhadas' | 'linha'; x: string; series: { chave: string; titulo: string; cor: string }[] };
}
