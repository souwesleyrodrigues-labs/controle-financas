import { createContext, useContext, useState, type ReactNode } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import {
  FileBarChart,
  ArrowDownCircle, ArrowUpCircle, ChevronLeft, ChevronRight, CreditCard, Eye, EyeOff, Home, LineChart, LogOut, Menu, Moon, PiggyBank, Plus, Repeat, Scale, Sun, Target, Upload, Wallet,
} from 'lucide-react';
import { useQueryClient } from '@tanstack/react-query';
import { cn } from '@/lib/cn';
import { competenciaDe, formatarCompetenciaLonga, hojeLocal, somarMeses } from '@/lib/datas';
import { api } from '@/api/cliente';
import { useEu, useUsuarios } from '@/api/hooks';
import { usePreferencias } from '@/contexto/Preferencias';
import { FormDespesa } from '@/paginas/Despesas';
import { Gaveta } from './ui';

// ---------- competência selecionada (compartilhada entre páginas) ----------

const CompCtx = createContext<{ comp: string; setComp: (c: string) => void }>({ comp: '', setComp: () => {} });
export const useCompetencia = () => useContext(CompCtx);

export function SeletorCompetencia() {
  const { comp, setComp } = useCompetencia();
  const atual = competenciaDe(hojeLocal());
  return (
    <div className="flex items-center gap-1 rounded-lg border border-slate-200 bg-white p-1 dark:border-slate-700 dark:bg-slate-900">
      <button className="rounded-md p-1.5 hover:bg-slate-100 dark:hover:bg-slate-800" onClick={() => setComp(somarMeses(comp, -1))} aria-label="Mês anterior">
        <ChevronLeft className="h-4 w-4" />
      </button>
      <button
        className="min-w-36 px-2 text-sm font-medium first-letter:uppercase"
        onClick={() => setComp(atual)}
        title="Voltar para o mês atual"
      >
        {formatarCompetenciaLonga(comp)}
      </button>
      <button className="rounded-md p-1.5 hover:bg-slate-100 dark:hover:bg-slate-800" onClick={() => setComp(somarMeses(comp, 1))} aria-label="Próximo mês">
        <ChevronRight className="h-4 w-4" />
      </button>
    </div>
  );
}

/** Nome do usuário pelo id (para listas). */
export function useNomeUsuario() {
  const { data } = useUsuarios();
  return (id: number | null | undefined) => data?.find((u) => u.id === id)?.nome ?? '—';
}

export function Avatar({ id }: { id: number }) {
  const { data } = useUsuarios();
  const u = data?.find((x) => x.id === id);
  if (!u) return null;
  return (
    <span
      title={u.nome}
      className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold text-white"
      style={{ background: u.cor }}
    >
      {u.nome[0]}
    </span>
  );
}

// ---------- layout ----------

const itens = [
  { para: '/', rotulo: 'Início', icone: Home },
  { para: '/receitas', rotulo: 'Receitas', icone: ArrowUpCircle },
  { para: '/despesas', rotulo: 'Despesas', icone: ArrowDownCircle },
  { para: '/cartoes', rotulo: 'Cartões', icone: CreditCard },
  { para: '/orcamentos', rotulo: 'Orçamento', icone: PiggyBank },
  { para: '/metas', rotulo: 'Metas', icone: Target },
  { para: '/importacoes', rotulo: 'Importar', icone: Upload },
  { para: '/projecoes', rotulo: 'Projeções', icone: LineChart },
  { para: '/relatorios', rotulo: 'Relatórios', icone: FileBarChart },
  { para: '/divisao', rotulo: 'Divisão', icone: Scale },
  { para: '/configuracoes/recorrencias', rotulo: 'Recorrências', icone: Repeat },
  { para: '/configuracoes/contas', rotulo: 'Contas', icone: Wallet },
];

function ItemNav({ para, rotulo, icone: Icone, compacto }: (typeof itens)[number] & { compacto?: boolean }) {
  return (
    <NavLink
      to={para}
      end={para === '/'}
      title={rotulo}
      className={({ isActive }) =>
        cn(
          'flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
          isActive ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900' : 'text-slate-600 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800',
          compacto && 'justify-center xl:justify-start',
        )
      }
    >
      <Icone className="h-5 w-5 shrink-0" />
      <span className={cn(compacto && 'hidden xl:inline')}>{rotulo}</span>
    </NavLink>
  );
}

function Acoes({ vertical }: { vertical?: boolean }) {
  const { escuro, alternarTema, ocultarValores, alternarOcultar } = usePreferencias();
  const qc = useQueryClient();
  const nav = useNavigate();
  const sair = async () => {
    await api('/auth/logout', { metodo: 'POST', corpo: {} }).catch(() => {});
    qc.clear();
    nav('/login');
  };
  const cls = 'flex items-center gap-3 rounded-lg px-3 py-2 text-sm text-slate-600 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800';
  const txt = cn(vertical && 'hidden xl:inline');
  return (
    <>
      <button className={cls} onClick={alternarOcultar} title="Ocultar valores">
        {ocultarValores ? <EyeOff className="h-5 w-5" /> : <Eye className="h-5 w-5" />}
        <span className={txt}>{ocultarValores ? 'Mostrar valores' : 'Ocultar valores'}</span>
      </button>
      <button className={cls} onClick={alternarTema} title="Tema">
        {escuro ? <Sun className="h-5 w-5" /> : <Moon className="h-5 w-5" />}
        <span className={txt}>{escuro ? 'Tema claro' : 'Tema escuro'}</span>
      </button>
      <button className={cls} onClick={sair} title="Sair">
        <LogOut className="h-5 w-5" />
        <span className={txt}>Sair</span>
      </button>
    </>
  );
}

export function Layout({ children }: { children?: ReactNode }) {
  const [comp, setComp] = useState(competenciaDe(hojeLocal()));
  const [rapido, setRapido] = useState(false);
  const [mais, setMais] = useState(false);
  const eu = useEu();

  return (
    <CompCtx.Provider value={{ comp, setComp }}>
      <div className="min-h-screen md:flex">
        {/* barra lateral: recolhida no tablet, expandida a partir de 1280 px */}
        <aside className="sticky top-0 hidden h-screen w-16 shrink-0 flex-col border-r border-slate-200 bg-white p-2 md:flex xl:w-60 xl:p-3 dark:border-slate-800 dark:bg-slate-900">
          <div className="mb-4 flex items-center gap-2 px-2 py-2">
            <img src="/icone.svg" className="h-8 w-8" alt="" />
            <span className="hidden font-semibold xl:inline">Finanças</span>
          </div>
          <nav className="flex flex-1 flex-col gap-1">
            {itens.map((i) => (
              <ItemNav key={i.para} {...i} compacto />
            ))}
          </nav>
          <div className="flex flex-col gap-1 border-t border-slate-200 pt-2 dark:border-slate-800">
            {eu.data && <p className="hidden px-3 pb-1 text-xs text-slate-500 xl:block">Conectado como {eu.data.nome}</p>}
            <Acoes vertical />
          </div>
        </aside>

        <main className="mx-auto w-full max-w-6xl flex-1 px-4 pb-24 pt-5 md:px-6 md:pb-8">{children ?? <Outlet />}</main>

        {/* navegação inferior no celular */}
        <nav className="fixed inset-x-0 bottom-0 z-40 grid grid-cols-5 border-t border-slate-200 bg-white/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden dark:border-slate-800 dark:bg-slate-900/95">
          {[itens[0], itens[2]].map((i) => (
            <NavInferior key={i.para} {...i} />
          ))}
          <button onClick={() => setRapido(true)} className="flex items-center justify-center" aria-label="Novo lançamento">
            <span className="flex h-11 w-11 items-center justify-center rounded-full bg-teal-600 text-white shadow-lg">
              <Plus className="h-6 w-6" />
            </span>
          </button>
          <NavInferior {...itens[3]} />
          <button onClick={() => setMais(true)} className="flex flex-col items-center gap-0.5 py-2 text-[11px] text-slate-500">
            <Menu className="h-5 w-5" />
            Mais
          </button>
        </nav>
      </div>

      <Gaveta aberta={rapido} aoFechar={() => setRapido(false)} titulo="Nova despesa">
        <FormDespesa aoConcluir={() => setRapido(false)} />
      </Gaveta>
      <Gaveta aberta={mais} aoFechar={() => setMais(false)} titulo="Menu">
        <div className="flex flex-col gap-1" onClick={() => setMais(false)}>
          {itens.map((i) => (
            <ItemNav key={i.para} {...i} />
          ))}
          <div className="my-2 border-t border-slate-200 dark:border-slate-800" />
          <Acoes />
        </div>
      </Gaveta>
    </CompCtx.Provider>
  );
}

function NavInferior({ para, rotulo, icone: Icone }: (typeof itens)[number]) {
  return (
    <NavLink
      to={para}
      end={para === '/'}
      className={({ isActive }) =>
        cn('flex flex-col items-center gap-0.5 py-2 text-[11px]', isActive ? 'text-teal-700 dark:text-teal-400' : 'text-slate-500')
      }
    >
      <Icone className="h-5 w-5" />
      {rotulo}
    </NavLink>
  );
}
