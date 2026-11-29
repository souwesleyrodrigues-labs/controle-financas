import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { api, mensagemErro } from './cliente';
import type {
  Cartao, CartaoDetalhe, Categoria, ConfigDivisao, Conta, Dashboard, DefRelatorio, Despesa, Divisao, Fatura, FaturaDetalhe, Contribuicao, Importacao, ImportacaoDetalhe, LayoutCSV, ListaRecorrencias, Meta, Orcamento, Projecao, Reserva, RegraCategorizacao, Receita, Relatorio, Transferencia, Usuario,
} from './tipos';

function qs(p: Record<string, string | number | undefined>) {
  const s = new URLSearchParams();
  for (const [k, v] of Object.entries(p)) if (v !== undefined && v !== '' && v !== 0) s.set(k, String(v));
  const t = s.toString();
  return t ? '?' + t : '';
}

// ---------- consultas ----------

export const useEu = () =>
  useQuery({ queryKey: ['eu'], queryFn: () => api<Usuario>('/auth/eu'), retry: false, staleTime: Infinity });
export const useUsuarios = () =>
  useQuery({ queryKey: ['usuarios'], queryFn: () => api<Usuario[]>('/usuarios'), staleTime: Infinity });
export const useContas = () => useQuery({ queryKey: ['contas'], queryFn: () => api<Conta[]>('/contas') });
export const useCategorias = (tipo: 'receita' | 'despesa') =>
  useQuery({ queryKey: ['categorias', tipo], queryFn: () => api<Categoria[]>('/categorias?tipo=' + tipo), staleTime: 60_000 });
export const useDashboard = (competencia: string) =>
  useQuery({ queryKey: ['dashboard', competencia], queryFn: () => api<Dashboard>('/dashboard' + qs({ competencia })) });
export const useReceitas = (f: { competencia?: string; usuario_id?: number; status?: string }) =>
  useQuery({ queryKey: ['receitas', f], queryFn: () => api<Receita[]>('/receitas' + qs(f)) });
export const useDespesas = (f: { competencia?: string; status?: string; pago_por_usuario_id?: number }) =>
  useQuery({ queryKey: ['despesas', f], queryFn: () => api<Despesa[]>('/despesas' + qs(f)) });
export const useCartoes = () => useQuery({ queryKey: ['cartoes'], queryFn: () => api<Cartao[]>('/cartoes') });
export const useCartao = (id: number) =>
  useQuery({ queryKey: ['cartoes', id], queryFn: () => api<CartaoDetalhe>('/cartoes/' + id) });
export const useFatura = (cartaoId: number, competencia: string) =>
  useQuery({
    queryKey: ['fatura', cartaoId, competencia],
    queryFn: () => api<FaturaDetalhe>(`/cartoes/${cartaoId}/faturas/${competencia}`),
  });
export const usePrimeiraFatura = (cartaoId: number | undefined, data: string) =>
  useQuery({
    queryKey: ['primeira-fatura', cartaoId, data],
    queryFn: () => api<Fatura>(`/cartoes/${cartaoId}/primeira-fatura?data=${data}`),
    enabled: !!cartaoId && /^\d{4}-\d{2}-\d{2}$/.test(data),
  });
export const useTransferencias = () =>
  useQuery({ queryKey: ['transferencias'], queryFn: () => api<Transferencia[]>('/transferencias') });

export const useRecorrencias = () =>
  useQuery({ queryKey: ['recorrencias'], queryFn: () => api<ListaRecorrencias>('/recorrencias') });

export const useDivisao = (competencia: string) =>
  useQuery({ queryKey: ['divisao', competencia], queryFn: () => api<Divisao>('/divisao' + qs({ competencia })) });
export const useConfigDivisao = () =>
  useQuery({ queryKey: ['divisao-config'], queryFn: () => api<ConfigDivisao>('/divisao/config') });

export const useProjecoes = () =>
  useQuery({ queryKey: ['projecoes'], queryFn: () => api<Projecao>('/projecoes'), staleTime: 60_000 });

export const useImportacoes = () => useQuery({ queryKey: ['importacoes'], queryFn: () => api<Importacao[]>('/importacoes') });
export const useImportacao = (id: number) =>
  useQuery({ queryKey: ['importacoes', id], queryFn: () => api<ImportacaoDetalhe>('/importacoes/' + id) });
export const useLayoutCartao = (cartaoId: number) =>
  useQuery({ queryKey: ['layout', cartaoId], queryFn: () => api<LayoutCSV | null>(`/cartoes/${cartaoId}/layout`), enabled: cartaoId > 0 });
export const useRegras = () =>
  useQuery({ queryKey: ['regras'], queryFn: () => api<RegraCategorizacao[]>('/regras-categorizacao') });

export const useMetas = () => useQuery({ queryKey: ['metas'], queryFn: () => api<{ itens: Meta[]; reserva: Reserva }>('/metas') });
export const useContribuicoes = (metaId: number) =>
  useQuery({ queryKey: ['metas', metaId, 'contribuicoes'], queryFn: () => api<Contribuicao[]>(`/metas/${metaId}/contribuicoes`) });
export const useOrcamento = (competencia: string) =>
  useQuery({ queryKey: ['orcamentos', competencia], queryFn: () => api<Orcamento>('/orcamentos' + qs({ competencia })) });

export const useCatalogoRelatorios = () =>
  useQuery({ queryKey: ['relatorios'], queryFn: () => api<DefRelatorio[]>('/relatorios'), staleTime: Infinity });
export const useRelatorio = (tipo: string, params: string) =>
  useQuery({ queryKey: ['relatorios', tipo, params], queryFn: () => api<Relatorio>(`/relatorios/${tipo}?${params}`) });

// ---------- mutações ----------
// Os dados são interligados (uma compra muda fatura, limite, dashboard...). Num app
// de duas pessoas, invalidar tudo após cada escrita é simples e barato.

export function useMutacao<E, R = unknown>(fn: (e: E) => Promise<R>, sucesso?: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => {
      qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'eu' && q.queryKey[0] !== 'usuarios' });
      if (sucesso) toast.success(sucesso);
    },
    onError: (e) => toast.error(mensagemErro(e)),
  });
}

export const enviar = <R = unknown>(metodo: string, caminho: string) => (corpo?: unknown) =>
  api<R>(caminho, { metodo, corpo: corpo ?? {} });
