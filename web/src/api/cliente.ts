import type { ErroAPI } from './tipos';

export class FalhaAPI extends Error {
  constructor(public status: number, public erro: ErroAPI) {
    super(erro.mensagem);
  }
}

/** Todas as chamadas passam por aqui (ARCHITECTURE.md §7.4). */
export async function api<T>(caminho: string, opcoes: { metodo?: string; corpo?: unknown } = {}): Promise<T> {
  const r = await fetch('/api/v1' + caminho, {
    method: opcoes.metodo ?? 'GET',
    credentials: 'same-origin',
    headers: {
      'X-Requested-With': 'financas',
      ...(opcoes.corpo !== undefined ? { 'Content-Type': 'application/json' } : {}),
    },
    body: opcoes.corpo !== undefined ? JSON.stringify(opcoes.corpo) : undefined,
  });
  if (r.status === 401 && !caminho.startsWith('/auth/')) {
    if (location.pathname !== '/login') location.assign('/login');
  }
  if (r.status === 204) return undefined as T;
  const corpo = await r.json().catch(() => null);
  if (!r.ok) {
    throw new FalhaAPI(r.status, corpo?.erro ?? { codigo: 'ERRO', mensagem: 'Falha de comunicação com o servidor.' });
  }
  return corpo as T;
}

/** Envio de arquivo (multipart). O navegador define o Content-Type com o boundary. */
export async function enviarArquivo<T>(caminho: string, form: FormData): Promise<T> {
  const r = await fetch('/api/v1' + caminho, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'X-Requested-With': 'financas' },
    body: form,
  });
  if (r.status === 401) location.assign('/login');
  const corpo = await r.json().catch(() => null);
  if (!r.ok) throw new FalhaAPI(r.status, corpo?.erro ?? { codigo: 'ERRO', mensagem: 'Falha ao enviar o arquivo.' });
  return corpo as T;
}

export function mensagemErro(e: unknown): string {
  if (e instanceof FalhaAPI) {
    const campos = e.erro.campos ? Object.values(e.erro.campos) : [];
    return campos.length ? campos.join(' ') : e.erro.mensagem;
  }
  return 'Erro inesperado.';
}
