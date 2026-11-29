import { useEffect, useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes } from 'react';
import { X } from 'lucide-react';
import { cn } from '@/lib/cn';
import { centavosParaEntrada, formatBRL, parseBRL } from '@/lib/dinheiro';
import { usePreferencias } from '@/contexto/Preferencias';

/** Único lugar que exibe dinheiro (ARCHITECTURE.md §7.3). */
export function Valor({ centavos, className, sinal }: { centavos: number; className?: string; sinal?: boolean }) {
  const { ocultarValores } = usePreferencias();
  const txt = ocultarValores ? 'R$ •••••' : (sinal && centavos > 0 ? '+' : '') + formatBRL(centavos);
  return <span className={cn('num whitespace-nowrap', className)}>{txt}</span>;
}

type Variante = 'primario' | 'secundario' | 'fantasma' | 'perigo';

export function Botao({
  variante = 'primario', className, ...p
}: ButtonHTMLAttributes<HTMLButtonElement> & { variante?: Variante }) {
  return (
    <button
      {...p}
      className={cn(
        'inline-flex h-10 items-center justify-center gap-2 rounded-lg px-4 text-sm font-medium transition-colors',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-teal-500 focus-visible:ring-offset-2 dark:focus-visible:ring-offset-slate-900',
        'disabled:pointer-events-none disabled:opacity-50',
        variante === 'primario' && 'bg-slate-900 text-white hover:bg-slate-800 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white',
        variante === 'secundario' && 'border border-slate-200 bg-white hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-900 dark:hover:bg-slate-800',
        variante === 'fantasma' && 'hover:bg-slate-100 dark:hover:bg-slate-800',
        variante === 'perigo' && 'bg-rose-600 text-white hover:bg-rose-700',
        className,
      )}
    />
  );
}

const campoBase =
  'h-10 w-full rounded-lg border border-slate-200 bg-white px-3 text-sm outline-none transition-colors ' +
  'focus:border-teal-500 focus:ring-2 focus:ring-teal-500/20 dark:border-slate-700 dark:bg-slate-900';

export function Entrada({ className, ...p }: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...p} className={cn(campoBase, className)} />;
}

export function Selecao({ className, children, ...p }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select {...p} className={cn(campoBase, 'pr-8', className)}>
      {children}
    </select>
  );
}

/** Entrada monetária: o usuário digita "1.234,56"; o valor é sempre centavos. */
export function EntradaValor({ valor, aoMudar, ...p }: { valor: number; aoMudar: (c: number) => void } & Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'>) {
  const [txt, setTxt] = useState(valor ? centavosParaEntrada(valor) : '');
  useEffect(() => {
    if ((parseBRL(txt) ?? 0) !== valor) setTxt(valor ? centavosParaEntrada(valor) : '');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [valor]);
  return (
    <div className="relative">
      <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-sm text-slate-400">R$</span>
      <Entrada
        {...p}
        inputMode="decimal"
        placeholder="0,00"
        className="num pl-9"
        value={txt}
        onChange={(e) => {
          const t = e.target.value.replace(/[^\d.,]/g, '');
          setTxt(t);
          aoMudar(parseBRL(t) ?? 0);
        }}
        onBlur={() => setTxt(valor ? centavosParaEntrada(valor) : '')}
      />
    </div>
  );
}

export function Campo({ rotulo, children, dica, className }: { rotulo: string; children: ReactNode; dica?: ReactNode; className?: string }) {
  return (
    <label className={cn('block space-y-1.5', className)}>
      <span className="text-sm font-medium text-slate-700 dark:text-slate-300">{rotulo}</span>
      {children}
      {dica && <span className="block text-xs text-slate-500 dark:text-slate-400">{dica}</span>}
    </label>
  );
}

export function Cartao({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <div className={cn('rounded-xl border border-slate-200 bg-white p-4 shadow-sm dark:border-slate-800 dark:bg-slate-900', className)}>
      {children}
    </div>
  );
}

const coresSelo = {
  cinza: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
  verde: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300',
  vermelho: 'bg-rose-50 text-rose-700 dark:bg-rose-950 dark:text-rose-300',
  ambar: 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
  azul: 'bg-sky-50 text-sky-700 dark:bg-sky-950 dark:text-sky-300',
};

export function Selo({ cor = 'cinza', children }: { cor?: keyof typeof coresSelo; children: ReactNode }) {
  return <span className={cn('inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium', coresSelo[cor])}>{children}</span>;
}

const statusSelo: Record<string, [keyof typeof coresSelo, string]> = {
  prevista: ['ambar', 'Prevista'],
  recebida: ['verde', 'Recebida'],
  pendente: ['ambar', 'Pendente'],
  paga: ['verde', 'Paga'],
  cancelada: ['cinza', 'Cancelada'],
  atrasada: ['vermelho', 'Atrasada'],
  aberta: ['azul', 'Aberta'],
  fechada: ['ambar', 'Fechada'],
  parcial: ['ambar', 'Parcial'],
  vencida: ['vermelho', 'Vencida'],
  anterior_ao_controle: ['cinza', 'Antes do controle'],
};

export function SeloStatus({ status }: { status: string }) {
  const [cor, txt] = statusSelo[status] ?? ['cinza', status];
  return <Selo cor={cor}>{txt}</Selo>;
}

/** Painel lateral (drawer) para formulários. */
export function Gaveta({ aberta, aoFechar, titulo, children }: { aberta: boolean; aoFechar: () => void; titulo: string; children: ReactNode }) {
  useEffect(() => {
    if (!aberta) return;
    const f = (e: KeyboardEvent) => e.key === 'Escape' && aoFechar();
    window.addEventListener('keydown', f);
    return () => window.removeEventListener('keydown', f);
  }, [aberta, aoFechar]);
  if (!aberta) return null;
  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="absolute inset-0 bg-slate-950/40 backdrop-blur-[1px]" onClick={aoFechar} />
      <div className="relative flex h-full w-full max-w-md flex-col bg-white shadow-xl dark:bg-slate-900">
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4 dark:border-slate-800">
          <h2 className="text-base font-semibold">{titulo}</h2>
          <button onClick={aoFechar} className="rounded-md p-1 hover:bg-slate-100 dark:hover:bg-slate-800" aria-label="Fechar">
            <X className="h-5 w-5" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-4">{children}</div>
      </div>
    </div>
  );
}

export function Vazio({ children }: { children: ReactNode }) {
  return <p className="py-10 text-center text-sm text-slate-500 dark:text-slate-400">{children}</p>;
}

export function Carregando() {
  return <p className="py-10 text-center text-sm text-slate-400">Carregando…</p>;
}

export function Cabecalho({ titulo, children }: { titulo: string; children?: ReactNode }) {
  return (
    <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
      <h1 className="text-xl font-semibold tracking-tight">{titulo}</h1>
      <div className="flex flex-wrap items-center gap-2">{children}</div>
    </div>
  );
}

/** Grupo de botões alternados (ex.: natureza, tipo de renda). */
export function Alternador<T extends string>({ opcoes, valor, aoMudar }: { opcoes: [T, string][]; valor: T; aoMudar: (v: T) => void }) {
  return (
    <div className="grid auto-cols-fr grid-flow-col gap-1 rounded-lg bg-slate-100 p-1 dark:bg-slate-800">
      {opcoes.map(([v, r]) => (
        <button
          type="button"
          key={v}
          onClick={() => aoMudar(v)}
          className={cn(
            'rounded-md px-2 py-1.5 text-sm font-medium transition-colors',
            valor === v ? 'bg-white shadow-sm dark:bg-slate-950' : 'text-slate-500 hover:text-slate-900 dark:hover:text-slate-100',
          )}
        >
          {r}
        </button>
      ))}
    </div>
  );
}
