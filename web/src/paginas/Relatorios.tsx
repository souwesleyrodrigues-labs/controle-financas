import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  AlertTriangle, ArrowLeftRight, BarChart3, CalendarClock, CreditCard, Download, FileSearch, GitCompare, Layers, PieChart, Repeat, Target, TrendingUp,
} from 'lucide-react';
import { Bar, BarChart, CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { useCartoes, useCatalogoRelatorios, useCategorias, useRelatorio, useUsuarios } from '@/api/hooks';
import type { ColunaRelatorio, DefRelatorio, LinhaRelatorio, Relatorio, SecaoRelatorio } from '@/api/tipos';
import { Cabecalho, Campo, Carregando, Cartao, Entrada, Selecao, Valor, Vazio } from '@/componentes/ui';
import { formatarCompetencia, formatarData, hojeLocal, somarMeses } from '@/lib/datas';
import { formatBP } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';
import { useEixoMoeda } from './Projecoes';

const icones: Record<string, typeof BarChart3> = {
  'receitas-despesas': BarChart3, 'por-categoria': PieChart, 'individual-compartilhado': ArrowLeftRight, 'por-cartao': CreditCard,
  parcelamentos: Layers, 'evolucao-patrimonial': TrendingUp, recorrentes: Repeat, atrasadas: AlertTriangle,
  'planejado-realizado': Target, comparacao: GitCompare, 'analise-extratos': FileSearch,
};

// ---------- catálogo ----------

export default function Relatorios() {
  const { data, isLoading } = useCatalogoRelatorios();
  if (isLoading || !data) return <Carregando />;
  return (
    <>
      <Cabecalho titulo="Relatórios" />
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {data.map((d) => {
          const Icone = icones[d.tipo] ?? CalendarClock;
          return (
            <Link key={d.tipo} to={`/relatorios/${d.tipo}`}>
              <Cartao className="flex h-full items-start gap-3 transition-shadow hover:shadow-md">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-teal-50 text-teal-700 dark:bg-teal-950 dark:text-teal-400">
                  <Icone className="h-5 w-5" />
                </span>
                <div>
                  <p className="font-medium">{d.titulo}</p>
                  <p className="text-sm text-slate-500">{d.descricao}</p>
                </div>
              </Cartao>
            </Link>
          );
        })}
      </div>
      <p className="mt-4 text-xs text-slate-500">Todos os relatórios podem ser baixados em CSV para abrir no Excel ou no Google Planilhas.</p>
    </>
  );
}

// ---------- relatório ----------

export function RelatorioPagina() {
  const tipo = useParams().tipo!;
  const { data: catalogo } = useCatalogoRelatorios();
  const def = catalogo?.find((d) => d.tipo === tipo);
  const [params, setParams] = useSearchParams();
  const mes = hojeLocal().slice(0, 7);
  const valores = {
    de: params.get('de') ?? (def?.filtros.includes('duas_competencias') ? somarMeses(mes, -1) : somarMeses(mes, -5)),
    ate: params.get('ate') ?? mes,
    usuario_id: params.get('usuario_id') ?? '',
    natureza: params.get('natureza') ?? '',
    categoria_id: params.get('categoria_id') ?? '',
    cartao_id: params.get('cartao_id') ?? '',
  };
  const usados = new URLSearchParams();
  for (const [k, v] of Object.entries(valores)) if (v) usados.set(k, v);
  const qs = usados.toString();
  const { data: r, isLoading, error } = useRelatorio(tipo, qs);
  const mudar = (k: string, v: string) => {
    const n = new URLSearchParams(qs);
    if (v) n.set(k, v);
    else n.delete(k);
    setParams(n, { replace: true });
  };

  return (
    <>
      <Link to="/relatorios" className="mb-3 inline-block text-sm text-slate-500 hover:text-slate-900 dark:hover:text-slate-100">← Relatórios</Link>
      <Cabecalho titulo={def?.titulo ?? 'Relatório'}>
        <a
          href={`/api/v1/relatorios/${tipo}?${qs}&formato=csv`}
          download
          className="inline-flex h-10 items-center gap-2 rounded-lg border border-slate-200 bg-white px-4 text-sm font-medium hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-900 dark:hover:bg-slate-800"
        >
          <Download className="h-4 w-4" /> Baixar CSV
        </a>
      </Cabecalho>
      {def && <Filtros def={def} v={valores} mudar={mudar} />}
      {error ? (
        <Cartao className="text-sm text-rose-600">{(error as Error).message}</Cartao>
      ) : isLoading || !r ? (
        <Carregando />
      ) : (
        <Conteudo r={r} />
      )}
    </>
  );
}

function Filtros({ def, v, mudar }: { def: DefRelatorio; v: Record<string, string>; mudar: (k: string, v: string) => void }) {
  const { data: usuarios } = useUsuarios();
  const { data: categorias } = useCategorias('despesa');
  const { data: cartoes } = useCartoes();
  const f = new Set(def.filtros);
  if (f.size === 0) return null;
  return (
    <Cartao className="mb-3 flex flex-wrap items-end gap-3">
      {f.has('periodo') && (
        <>
          <Campo rotulo="De" className="w-40"><Entrada type="month" value={v.de} onChange={(e) => mudar('de', e.target.value)} /></Campo>
          <Campo rotulo="Até" className="w-40"><Entrada type="month" value={v.ate} onChange={(e) => mudar('ate', e.target.value)} /></Campo>
        </>
      )}
      {f.has('competencia') && (
        <Campo rotulo="Mês" className="w-40"><Entrada type="month" value={v.ate} onChange={(e) => mudar('ate', e.target.value)} /></Campo>
      )}
      {f.has('duas_competencias') && (
        <>
          <Campo rotulo="Comparar" className="w-40"><Entrada type="month" value={v.de} onChange={(e) => mudar('de', e.target.value)} /></Campo>
          <Campo rotulo="com" className="w-40"><Entrada type="month" value={v.ate} onChange={(e) => mudar('ate', e.target.value)} /></Campo>
        </>
      )}
      {f.has('usuario') && (
        <Campo rotulo="Pessoa" className="w-36">
          <Selecao value={v.usuario_id} onChange={(e) => mudar('usuario_id', e.target.value)}>
            <option value="">Todos</option>
            {usuarios?.map((u) => <option key={u.id} value={u.id}>{u.nome}</option>)}
          </Selecao>
        </Campo>
      )}
      {f.has('natureza') && (
        <Campo rotulo="Natureza" className="w-40">
          <Selecao value={v.natureza} onChange={(e) => mudar('natureza', e.target.value)}>
            <option value="">Todas</option>
            <option value="compartilhada">Compartilhadas</option>
            <option value="individual">Individuais</option>
          </Selecao>
        </Campo>
      )}
      {f.has('categoria') && (
        <Campo rotulo="Categoria" className="w-48">
          <Selecao value={v.categoria_id} onChange={(e) => mudar('categoria_id', e.target.value)}>
            <option value="">Todas</option>
            {categorias?.filter((c) => c.categoria_pai_id === null).map((c) => <option key={c.id} value={c.id}>{c.nome}</option>)}
          </Selecao>
        </Campo>
      )}
      {f.has('cartao') && (
        <Campo rotulo="Cartão" className="w-40">
          <Selecao value={v.cartao_id} onChange={(e) => mudar('cartao_id', e.target.value)}>
            <option value="">Todos</option>
            {cartoes?.map((c) => <option key={c.id} value={c.id}>{c.nome}</option>)}
          </Selecao>
        </Campo>
      )}
    </Cartao>
  );
}

function Conteudo({ r }: { r: Relatorio }) {
  return (
    <div className="space-y-3">
      <p className="text-sm text-slate-500">{r.periodo}</p>
      {r.grafico && r.secoes[0]?.linhas.length > 0 && <Grafico r={r} />}
      {r.secoes.map((s, i) => <Tabela key={i} s={s} />)}
    </div>
  );
}

function rotuloX(v: unknown) {
  return typeof v === 'string' && /^\d{4}-\d{2}$/.test(v) ? formatarCompetencia(v) : String(v ?? '');
}

function Grafico({ r }: { r: Relatorio }) {
  const g = r.grafico!;
  const eixo = useEixoMoeda();
  const dados = r.secoes[0].linhas.map((l) => ({ ...l, _x: rotuloX(l[g.x]) }));
  const comum = (
    <>
      <CartesianGrid vertical={false} strokeOpacity={0.15} />
      <XAxis dataKey="_x" tickLine={false} axisLine={false} stroke="#94a3b8" fontSize={11} interval={0} angle={dados.length > 8 ? -30 : 0} textAnchor={dados.length > 8 ? 'end' : 'middle'} height={dados.length > 8 ? 60 : 30} />
      <YAxis tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={64} stroke="#94a3b8" fontSize={12} />
      <Tooltip formatter={(v: number) => eixo.tooltip(v)} cursor={{ fillOpacity: 0.06 }} contentStyle={{ borderRadius: 8, fontSize: 12 }} />
      {g.series.length > 1 && <Legend wrapperStyle={{ fontSize: 12 }} />}
    </>
  );
  return (
    <Cartao>
      <div className="h-72">
        <ResponsiveContainer>
          {g.tipo === 'linha' ? (
            <LineChart data={dados} margin={{ left: 0, right: 8, top: 4 }}>
              {comum}
              {g.series.map((s) => <Line key={s.chave} isAnimationActive={false} dataKey={s.chave} name={s.titulo} stroke={s.cor} strokeWidth={2.5} dot={{ r: 3 }} />)}
            </LineChart>
          ) : (
            <BarChart data={dados} margin={{ left: 0, right: 8, top: 4 }}>
              {comum}
              {g.series.map((s) => (
                <Bar key={s.chave} isAnimationActive={false} dataKey={s.chave} name={s.titulo} fill={s.cor} stackId={g.tipo === 'barras_empilhadas' ? 'p' : undefined} radius={g.tipo === 'barras' ? [4, 4, 0, 0] : undefined} />
              ))}
            </BarChart>
          )}
        </ResponsiveContainer>
      </div>
    </Cartao>
  );
}

function Celula({ c, v, total }: { c: ColunaRelatorio; v: LinhaRelatorio[string] | undefined; total?: boolean }) {
  if (v === null || v === undefined || v === '') return <span className="text-slate-300 dark:text-slate-600">—</span>;
  switch (c.tipo) {
    case 'dinheiro':
      return <Valor centavos={Number(v)} className={cn(Number(v) < 0 && 'text-rose-600')} />;
    case 'bp':
      return <span className="num">{formatBP(Number(v))}</span>;
    case 'data':
      return <span className="num">{formatarData(String(v))}</span>;
    case 'competencia':
      return <span className={cn(total && 'font-semibold')}>{rotuloX(v)}</span>;
    case 'inteiro':
      return <span className="num">{v}</span>;
  }
  return <span className={cn(total && 'font-semibold')}>{String(v)}</span>;
}

function Tabela({ s }: { s: SecaoRelatorio }) {
  const direita = (c: ColunaRelatorio) => c.tipo === 'dinheiro' || c.tipo === 'bp' || c.tipo === 'inteiro';
  return (
    <Cartao className="p-0">
      <div className="px-4 pb-2 pt-4">
        <h2 className="text-sm font-medium">{s.titulo}</h2>
        {s.nota && <p className="text-xs text-slate-500">{s.nota}</p>}
      </div>
      {s.linhas.length === 0 ? (
        <Vazio>{s.vazio ?? 'Sem dados.'}</Vazio>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-slate-100 text-xs text-slate-500 dark:border-slate-800">
                {s.colunas.map((c) => (
                  <th key={c.chave} className={cn('whitespace-nowrap px-4 py-2 font-normal', direita(c) ? 'text-right' : 'text-left')}>{c.titulo}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {s.linhas.map((l, i) => (
                <tr key={i} className="border-b border-slate-50 last:border-0 dark:border-slate-800/50">
                  {s.colunas.map((c) => (
                    <td key={c.chave} className={cn('px-4 py-2', direita(c) ? 'whitespace-nowrap text-right' : 'text-left')}>
                      <Celula c={c} v={l[c.chave]} />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
            {s.totais && (
              <tfoot>
                <tr className="border-t border-slate-200 bg-slate-50 font-medium dark:border-slate-700 dark:bg-slate-800/50">
                  {s.colunas.map((c) => (
                    <td key={c.chave} className={cn('px-4 py-2', direita(c) ? 'whitespace-nowrap text-right' : 'text-left')}>
                      {s.totais![c.chave] === undefined ? null : <Celula c={c} v={s.totais![c.chave]} total />}
                    </td>
                  ))}
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      )}
    </Cartao>
  );
}
