import { Link } from 'react-router-dom';
import { AlertTriangle, CalendarClock, CreditCard, Receipt, TrendingDown, TrendingUp } from 'lucide-react';
import { Bar, BarChart, CartesianGrid, Cell, Legend, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { useDashboard, useMetas, useOrcamento, useProjecoes, useUsuarios } from '@/api/hooks';
import { Avatar, SeletorCompetencia, useCompetencia } from '@/componentes/Layout';
import { Cabecalho, Carregando, Cartao, Selo, Valor, Vazio } from '@/componentes/ui';
import { usePreferencias } from '@/contexto/Preferencias';
import { formatarCompetencia, formatarDataCurta } from '@/lib/datas';
import { formatBP, formatBRL } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';

function Kpi({ titulo, centavos, detalhe, cor, icone: Icone }: { titulo: string; centavos: number; detalhe?: React.ReactNode; cor?: string; icone?: typeof TrendingUp }) {
  return (
    <Cartao className="flex flex-col gap-1">
      <div className="flex items-center justify-between text-sm text-slate-500 dark:text-slate-400">
        {titulo}
        {Icone && <Icone className="h-4 w-4" />}
      </div>
      <Valor centavos={centavos} className={cn('text-2xl font-semibold tracking-tight', cor)} />
      {detalhe && <div className="text-xs text-slate-500 dark:text-slate-400">{detalhe}</div>}
    </Cartao>
  );
}

function useEixo() {
  const { ocultarValores } = usePreferencias();
  return {
    tick: (v: number) => (ocultarValores ? '•••' : formatBRL(v, false).replace(/,\d\d$/, '')),
    tooltip: (v: number) => (ocultarValores ? 'R$ •••••' : formatBRL(v)),
  };
}

const eixoCor = { stroke: '#94a3b8', fontSize: 12 };

export default function Dashboard() {
  const { comp } = useCompetencia();
  const { data: d, isLoading } = useDashboard(comp);
  const { data: usuarios } = useUsuarios();
  const { data: metas } = useMetas();
  const reserva = metas?.reserva.meses_cobertos_decimos;
  const eixo = useEixo();

  if (isLoading || !d) return <Carregando />;

  const serie = d.serie_6m.map((m) => ({ mes: formatarCompetencia(m.competencia), Receitas: m.receitas_centavos, Despesas: m.despesas_centavos }));
  const cartao = d.cartao_por_competencia.map((p) => ({
    mes: formatarCompetencia(p.competencia), valor: p.valor_centavos, futuro: p.competencia > d.competencia, atual: p.competencia === d.competencia,
  }));
  const maxCat = Math.max(1, ...d.gastos_por_categoria.map((g) => g.valor_centavos));

  return (
    <>
      <Cabecalho titulo="Visão geral">
        <SeletorCompetencia />
      </Cabecalho>

      {d.receitas_atrasadas.length > 0 && (
        <Cartao className="mb-4 border-amber-200 bg-amber-50 dark:border-amber-900 dark:bg-amber-950/40">
          <div className="flex items-start gap-3">
            <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-amber-600" />
            <div className="flex-1 text-sm">
              <p className="font-medium text-amber-900 dark:text-amber-200">Receita prevista não recebida</p>
              <ul className="mt-1 space-y-0.5 text-amber-800 dark:text-amber-300">
                {d.receitas_atrasadas.map((r) => (
                  <li key={r.id}>
                    {r.descricao} · {formatarDataCurta(r.data)} · <Valor centavos={r.valor_centavos} />
                  </li>
                ))}
              </ul>
              <Link to="/receitas" className="mt-2 inline-block font-medium text-amber-900 underline dark:text-amber-200">
                Receber, remarcar ou cancelar
              </Link>
            </div>
          </div>
        </Cartao>
      )}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Kpi
          titulo="Renda do mês"
          icone={TrendingUp}
          centavos={d.renda_total_centavos}
          cor="text-emerald-600"
          detalhe={<>Recebido <Valor centavos={d.renda_recebida_centavos} /> · previsto <Valor centavos={d.renda_prevista_centavos} /></>}
        />
        <Kpi
          titulo="Despesas do mês"
          icone={TrendingDown}
          centavos={d.despesas_totais_centavos}
          cor="text-rose-600"
          detalhe={<>Realizado <Valor centavos={d.despesas_realizadas_centavos} /> · previsto <Valor centavos={d.despesas_previstas_centavos} /></>}
        />
        <Kpi
          titulo="Saldo do mês"
          centavos={d.saldo_mes_centavos}
          cor={d.saldo_mes_centavos < 0 ? 'text-rose-600' : undefined}
          detalhe={
            <>
              Realizado <Valor centavos={d.saldo_mes_realizado_centavos} /> ·{' '}
              {d.renda_comprometida_bp === null ? 'sem renda no mês' : `${formatBP(d.renda_comprometida_bp)} da renda comprometida`}
            </>
          }
        />
        <Kpi titulo="Saldo disponível hoje" centavos={d.saldo_disponivel_centavos} detalhe="Soma das contas líquidas" />
      </div>

      <div className="mt-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Kpi titulo="Despesas pendentes" icone={Receipt} centavos={d.despesas_pendentes_centavos} detalhe="Até este mês, incluindo atrasadas" />
        <Kpi titulo="Faturas em aberto" icone={CreditCard} centavos={d.faturas_em_aberto_centavos} detalhe="Fechadas a pagar + fatura atual" />
        <Kpi titulo="Parcelas futuras" centavos={d.parcelas_futuras_centavos} detalhe="Compras parceladas após este mês" />
        <Kpi
          titulo="Destinado à economia"
          centavos={d.destinado_economia_centavos}
          detalhe={reserva != null ? <Link to="/metas" className="hover:underline">Reserva cobre {Math.floor(reserva / 10)},{reserva % 10} meses de essenciais</Link> : 'Investimentos e aportes em metas'}
        />
      </div>

      <div className="mt-3 grid grid-cols-1 gap-3 lg:grid-cols-3">
        <Cartao className="lg:col-span-2">
          <h2 className="mb-3 text-sm font-medium">Receitas × despesas · 6 meses</h2>
          <div className="h-64">
            <ResponsiveContainer>
              <BarChart data={serie} margin={{ left: 0, right: 8, top: 4 }}>
                <CartesianGrid vertical={false} strokeOpacity={0.15} />
                <XAxis dataKey="mes" tickLine={false} axisLine={false} {...eixoCor} />
                <YAxis tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={64} {...eixoCor} />
                <Tooltip formatter={(v: number) => eixo.tooltip(v)} cursor={{ fillOpacity: 0.06 }} contentStyle={{ borderRadius: 8, fontSize: 12 }} />
                <Legend wrapperStyle={{ fontSize: 12 }} />
                <Bar isAnimationActive={false} dataKey="Receitas" fill="#059669" radius={[4, 4, 0, 0]} />
                <Bar isAnimationActive={false} dataKey="Despesas" fill="#e11d48" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Cartao>

        <Cartao>
          <h2 className="mb-3 text-sm font-medium">Renda por pessoa</h2>
          <div className="space-y-3">
            {d.renda_por_pessoa.map((p) => {
              const u = usuarios?.find((x) => x.id === p.usuario_id);
              const total = p.recebido_centavos + p.previsto_centavos;
              const pct = d.renda_total_centavos ? (total / d.renda_total_centavos) * 100 : 0;
              return (
                <div key={p.usuario_id}>
                  <div className="mb-1 flex items-center justify-between text-sm">
                    <span className="flex items-center gap-2">
                      <Avatar id={p.usuario_id} /> {u?.nome}
                    </span>
                    <Valor centavos={total} className="font-medium" />
                  </div>
                  <div className="h-2 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                    <div className="h-full rounded-full" style={{ width: `${pct}%`, background: u?.cor }} />
                  </div>
                  <p className="mt-1 text-xs text-slate-500">
                    Recebido <Valor centavos={p.recebido_centavos} /> · previsto <Valor centavos={p.previsto_centavos} />
                  </p>
                </div>
              );
            })}
          </div>
        </Cartao>
      </div>

      <div className="mt-3 grid grid-cols-1 gap-3 lg:grid-cols-3">
        <Cartao>
          <h2 className="mb-3 text-sm font-medium">Gastos por categoria</h2>
          {d.gastos_por_categoria.length === 0 ? (
            <Vazio>Nenhum gasto neste mês.</Vazio>
          ) : (
            <div className="space-y-2.5">
              {d.gastos_por_categoria.slice(0, 8).map((g) => (
                <div key={g.categoria_id}>
                  <div className="flex justify-between text-sm">
                    <span className="truncate">{g.nome}</span>
                    <Valor centavos={g.valor_centavos} className="text-slate-600 dark:text-slate-300" />
                  </div>
                  <div className="mt-1 h-1.5 rounded-full bg-slate-100 dark:bg-slate-800">
                    <div className="h-full rounded-full bg-rose-500" style={{ width: `${Math.max(0, (g.valor_centavos / maxCat) * 100)}%` }} />
                  </div>
                </div>
              ))}
            </div>
          )}
        </Cartao>

        <Cartao>
          <h2 className="mb-3 text-sm font-medium">Cartões por fatura · 6 meses antes e depois</h2>
          <div className="h-56">
            <ResponsiveContainer>
              <BarChart data={cartao} margin={{ left: 0, right: 4, top: 4 }}>
                <CartesianGrid vertical={false} strokeOpacity={0.15} />
                <XAxis dataKey="mes" tickLine={false} axisLine={false} {...eixoCor} fontSize={10} interval={1} />
                <YAxis tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={56} {...eixoCor} />
                <Tooltip formatter={(v: number) => eixo.tooltip(v)} cursor={{ fillOpacity: 0.06 }} contentStyle={{ borderRadius: 8, fontSize: 12 }} />
                <Bar isAnimationActive={false} dataKey="valor" name="Faturas" radius={[4, 4, 0, 0]}>
                  {cartao.map((c) => (
                    <Cell key={c.mes} fill="#e11d48" fillOpacity={c.futuro ? 0.5 : 1} stroke={c.atual ? '#0f172a' : undefined} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          </div>
          <p className="text-xs text-slate-500">Barras claras: parcelas já previstas em faturas futuras.</p>
        </Cartao>

        <Cartao>
          <h2 className="mb-3 flex items-center gap-2 text-sm font-medium">
            <CalendarClock className="h-4 w-4" /> Próximos 30 dias
          </h2>
          {d.proximos_compromissos.length === 0 ? (
            <Vazio>Nada a vencer.</Vazio>
          ) : (
            <ul className="divide-y divide-slate-100 dark:divide-slate-800">
              {d.proximos_compromissos.slice(0, 10).map((c) => (
                <li key={c.tipo + c.id} className="flex items-center justify-between gap-2 py-2 text-sm">
                  <div className="min-w-0">
                    <p className="truncate">
                      {c.tipo === 'fatura' ? (
                        <Link className="hover:underline" to={`/cartoes/${c.cartao_id}/faturas/${c.competencia}`}>
                          {c.descricao}
                        </Link>
                      ) : (
                        c.descricao
                      )}
                    </p>
                    <p className="text-xs text-slate-500">
                      {formatarDataCurta(c.data)} {c.atrasado && <Selo cor="vermelho">Atrasado</Selo>}
                    </p>
                  </div>
                  <Valor centavos={c.valor_centavos} className={c.tipo === 'receita' ? 'text-emerald-600' : 'text-rose-600'} />
                </li>
              ))}
            </ul>
          )}
        </Cartao>
      </div>

      <div className="mt-3 grid grid-cols-1 gap-3 lg:grid-cols-2">
        <SaldoProjetado />
        <OrcadoExecutado comp={d.competencia} />
      </div>
    </>
  );
}

/** Saldo projetado no cenário base (RN-DSH, RN-PRJ). */
function SaldoProjetado() {
  const { data: p } = useProjecoes();
  const eixo = useEixo();
  if (!p) return null;
  const base = p.cenarios.find((c) => c.cenario === 'base')!;
  const dados = [
    { mes: formatarCompetencia(base.mes_atual.competencia), saldo: base.mes_atual.saldo_centavos },
    ...base.meses.slice(0, 6).map((m) => ({ mes: formatarCompetencia(m.competencia), saldo: m.saldo_centavos })),
  ];
  return (
    <Cartao>
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-sm font-medium">Saldo projetado · cenário base</h2>
        <Link to="/projecoes" className="text-sm text-teal-700 hover:underline dark:text-teal-400">Ver projeções</Link>
      </div>
      <div className="h-48">
        <ResponsiveContainer>
          <LineChart data={dados} margin={{ left: 0, right: 8, top: 4 }}>
            <CartesianGrid vertical={false} strokeOpacity={0.15} />
            <XAxis dataKey="mes" tickLine={false} axisLine={false} {...eixoCor} />
            <YAxis tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={64} {...eixoCor} />
            <Tooltip formatter={(v: number) => eixo.tooltip(v)} contentStyle={{ borderRadius: 8, fontSize: 12 }} />
            <ReferenceLine y={0} stroke="#e11d48" strokeDasharray="3 3" />
            <Line isAnimationActive={false} dataKey="saldo" name="Saldo" stroke="#0D9488" strokeWidth={2.5} strokeDasharray="6 4" dot={{ r: 3 }} />
          </LineChart>
        </ResponsiveContainer>
      </div>
      <p className="text-xs text-slate-500">Inclui gastos estimados pelo histórico. Estimado — não garantido.</p>
    </Cartao>
  );
}


/** Orçado × executado do mês (RN-DSH, RN-ORC). */
function OrcadoExecutado({ comp }: { comp: string }) {
  const { data: o } = useOrcamento(comp);
  if (!o) return null;
  const linhas = o.linhas.filter((l) => l.planejado_centavos !== null).slice(0, 6);
  const cor = { ok: 'bg-teal-600', atencao: 'bg-amber-500', estourado: 'bg-rose-600' };
  return (
    <Cartao>
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-sm font-medium">Orçado × executado</h2>
        <Link to="/orcamentos" className="text-sm text-teal-700 hover:underline dark:text-teal-400">{linhas.length ? 'Ver orçamento' : 'Definir orçamento'}</Link>
      </div>
      {linhas.length === 0 ? (
        <Vazio>Nenhum orçamento para este mês.</Vazio>
      ) : (
        <div className="space-y-2.5">
          {linhas.map((l) => (
            <div key={l.categoria_id}>
              <div className="flex justify-between text-sm">
                <span className="truncate">{l.nome}</span>
                <span className="text-slate-600 dark:text-slate-300">
                  <Valor centavos={l.executado_centavos} /> <span className="text-slate-400">/ <Valor centavos={l.planejado_centavos ?? 0} /></span>
                </span>
              </div>
              <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                <div className={cn('h-full rounded-full', cor[l.alerta])} style={{ width: `${Math.min(100, (l.uso_bp ?? 10000) / 100)}%` }} />
              </div>
            </div>
          ))}
        </div>
      )}
    </Cartao>
  );
}
