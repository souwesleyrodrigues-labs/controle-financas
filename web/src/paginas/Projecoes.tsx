import { useState } from 'react';
import { Link } from 'react-router-dom';
import { AlertTriangle, Info } from 'lucide-react';
import { Bar, CartesianGrid, ComposedChart, Legend, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { useProjecoes } from '@/api/hooks';
import type { CenarioProj, CenarioProjecao, Projecao } from '@/api/tipos';
import { Avatar, useNomeUsuario } from '@/componentes/Layout';
import { Alternador, Cabecalho, Carregando, Cartao, Selo, Valor, Vazio } from '@/componentes/ui';
import { usePreferencias } from '@/contexto/Preferencias';
import { formatarCompetencia, formatarCompetenciaLonga, formatarData, formatarDataCurta } from '@/lib/datas';
import { formatBRL } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';

type Horizonte = '30' | '3' | '6' | '12';

const avisos: Record<string, string> = {
  HISTORICO_INSUFICIENTE: 'Ainda não há meses fechados com lançamentos: a projeção usa só o que já está lançado, sem estimativas de gastos do dia a dia.',
  HISTORICO_CURTO: 'Menos de 3 meses de histórico: as estimativas ainda são frágeis.',
};

const cores = { receita: '#059669', despesa: '#e11d48', saldo: '#0D9488' };

export function useEixoMoeda() {
  const { ocultarValores } = usePreferencias();
  return {
    tick: (v: number) => (ocultarValores ? '•••' : formatBRL(v, false).replace(/,\d\d$/, '')),
    tooltip: (v: number) => (ocultarValores ? 'R$ •••••' : formatBRL(v)),
  };
}

export default function Projecoes() {
  const { data: p, isLoading } = useProjecoes();
  const [cenario, setCenario] = useState<CenarioProj>('base');
  const [horizonte, setHorizonte] = useState<Horizonte>('6');
  if (isLoading || !p) return <Carregando />;
  const c = p.cenarios.find((x) => x.cenario === cenario)!;
  const n = horizonte === '30' ? 0 : Number(horizonte);
  const meses = c.meses.slice(0, n);
  const fim = horizonte === '30' ? (c.fluxo_30_dias[c.fluxo_30_dias.length - 1]?.saldo_centavos ?? p.saldo_inicial_centavos) : meses[meses.length - 1].saldo_centavos;
  const menor = horizonte === '30' ? c.menor_saldo_30_dias : menorAte(c, n);

  return (
    <>
      <Cabecalho titulo="Projeções">
        <div className="w-full sm:w-80">
          <Alternador opcoes={[['conservador', 'Conservador'], ['base', 'Base'], ['otimista', 'Otimista']]} valor={cenario} aoMudar={setCenario} />
        </div>
        <div className="w-full sm:w-96">
          <Alternador opcoes={[['30', '30 dias'], ['3', '3 meses'], ['6', '6 meses'], ['12', '12 meses']]} valor={horizonte} aoMudar={setHorizonte} />
        </div>
      </Cabecalho>

      {p.avisos.map((a) => (
        <Cartao key={a} className="mb-3 flex items-center gap-3 border-amber-200 bg-amber-50 text-sm text-amber-900 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          <AlertTriangle className="h-5 w-5 shrink-0 text-amber-600" /> {avisos[a] ?? a}
        </Cartao>
      ))}

      <div className="mb-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Kpi titulo="Saldo disponível hoje" v={p.saldo_inicial_centavos} />
        <Kpi titulo={`Fim de ${formatarCompetenciaLonga(p.competencia_atual).split(' ')[0]}`} v={c.mes_atual.saldo_centavos} />
        <Kpi
          titulo={horizonte === '30' ? 'Daqui a 30 dias' : `Fim de ${formatarCompetencia(meses[meses.length - 1].competencia)}`}
          v={fim}
        />
        <Kpi
          titulo="Menor saldo no período"
          v={menor.valor_centavos}
          detalhe={horizonte === '30' ? formatarData(menor.quando) : formatarCompetencia(menor.quando)}
        />
      </div>

      {horizonte === '30' ? <Fluxo30 c={c} s0={p.saldo_inicial_centavos} /> : <VisaoMensal c={c} n={n} s0={p.saldo_inicial_centavos} />}

      <ComoCalculamos p={p} cenario={cenario} />
    </>
  );
}

function menorAte(c: CenarioProjecao, n: number) {
  let m = { quando: c.mes_atual.competencia, valor_centavos: c.mes_atual.saldo_centavos };
  for (const x of c.meses.slice(0, n)) if (x.saldo_centavos < m.valor_centavos) m = { quando: x.competencia, valor_centavos: x.saldo_centavos };
  return m;
}

function Kpi({ titulo, v, detalhe }: { titulo: string; v: number; detalhe?: string }) {
  return (
    <Cartao>
      <p className="text-sm text-slate-500 first-letter:uppercase">{titulo}</p>
      <Valor centavos={v} className={cn('text-xl font-semibold', v < 0 && 'text-rose-600')} />
      {detalhe && <p className="text-xs text-slate-500">{detalhe}</p>}
    </Cartao>
  );
}

// ---------- meses ----------

function VisaoMensal({ c, n, s0 }: { c: CenarioProjecao; n: number; s0: number }) {
  const eixo = useEixoMoeda();
  const ma = c.mes_atual;
  const dados = [
    { mes: formatarCompetencia(ma.competencia) + '*', saldo: ma.saldo_centavos },
    ...c.meses.slice(0, n).map((m) => ({
      mes: formatarCompetencia(m.competencia),
      recPrev: m.receitas.fixas_centavos + m.receitas.variaveis_previstas_centavos,
      recEst: m.receitas.variaveis_estimadas_centavos,
      desPrev: m.despesas.recorrentes_centavos + m.despesas.comprometido_centavos + m.aportes_centavos,
      desEst: m.despesas.estimado_centavos,
      saldo: m.saldo_centavos,
    })),
  ];
  return (
    <>
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-3">
        <Cartao className="lg:col-span-2">
          <h2 className="mb-3 text-sm font-medium">Entradas, saídas e saldo acumulado</h2>
          <div className="h-72">
            <ResponsiveContainer>
              <ComposedChart data={dados} margin={{ left: 0, right: 8, top: 4 }}>
                <CartesianGrid vertical={false} strokeOpacity={0.15} />
                <XAxis dataKey="mes" tickLine={false} axisLine={false} stroke="#94a3b8" fontSize={12} />
                <YAxis yAxisId="mes" tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={64} stroke="#94a3b8" fontSize={12} />
                <YAxis yAxisId="saldo" orientation="right" tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={64} stroke={cores.saldo} fontSize={12} />
                <Tooltip formatter={(v: number) => eixo.tooltip(v)} cursor={{ fillOpacity: 0.06 }} contentStyle={{ borderRadius: 8, fontSize: 12 }} />
                <Legend wrapperStyle={{ fontSize: 12 }} />
                <ReferenceLine yAxisId="mes" y={0} stroke="#94a3b8" />
                <Bar yAxisId="mes" isAnimationActive={false} dataKey="recPrev" stackId="r" name="Receitas previstas" fill={cores.receita} fillOpacity={0.5} />
                <Bar yAxisId="mes" isAnimationActive={false} dataKey="recEst" stackId="r" name="Receitas estimadas" fill={cores.receita} fillOpacity={0.06} stroke={cores.receita} strokeDasharray="4 3" />
                <Bar yAxisId="mes" isAnimationActive={false} dataKey="desPrev" stackId="d" name="Saídas previstas" fill={cores.despesa} fillOpacity={0.5} />
                <Bar yAxisId="mes" isAnimationActive={false} dataKey="desEst" stackId="d" name="Gastos estimados" fill={cores.despesa} fillOpacity={0.06} stroke={cores.despesa} strokeDasharray="4 3" />
                <Line yAxisId="saldo" isAnimationActive={false} dataKey="saldo" name="Saldo (eixo à direita)" stroke={cores.saldo} strokeWidth={2.5} dot={{ r: 3 }} />
              </ComposedChart>
            </ResponsiveContainer>
          </div>
          <p className="mt-1 text-xs text-slate-500">
            Contorno tracejado: <strong>Estimado — não garantido</strong>. * mês atual, só o que falta acontecer.
          </p>
        </Cartao>

        <Cartao>
          <h2 className="mb-3 text-sm font-medium first-letter:uppercase">O resto de {formatarCompetenciaLonga(ma.competencia)}</h2>
          <Linha rotulo="Saldo disponível hoje" v={s0} />
          <Linha rotulo="Receitas ainda previstas" v={ma.receitas_previstas_centavos} sinal="+" />
          <Linha rotulo="Despesas pendentes" v={ma.despesas_pendentes_centavos} sinal="−" dica="Inclui as atrasadas" />
          <Linha rotulo="Faturas a pagar" v={ma.faturas_a_pagar_centavos} sinal="−" dica="Fechadas ou vencendo neste mês" />
          <Linha rotulo="Gastos do dia a dia" v={ma.estimado_restante_centavos} sinal="−" dica={`Estimado para os ${ma.dias_restantes} dias que faltam`} tracejado />
          <div className="mt-2 flex items-baseline justify-between border-t border-slate-200 pt-3 dark:border-slate-700">
            <span className="text-sm font-medium">Saldo no fim do mês</span>
            <Valor centavos={ma.saldo_centavos} className={cn('text-lg font-semibold', ma.saldo_centavos < 0 && 'text-rose-600')} />
          </div>
        </Cartao>
      </div>

      <Cartao className="mt-3 p-0">
        <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Mês a mês</h2>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[640px] text-sm">
            <thead>
              <tr className="border-b border-slate-100 text-right text-xs text-slate-500 dark:border-slate-800">
                <th className="px-4 py-2 text-left font-normal">Mês</th>
                <th className="px-2 py-2 font-normal">Receitas</th>
                <th className="px-2 py-2 font-normal">Recorrentes</th>
                <th className="px-2 py-2 font-normal">Parcelas e contas</th>
                <th className="px-2 py-2 font-normal">Dia a dia (est.)</th>
                <th className="px-2 py-2 font-normal">Resultado</th>
                <th className="px-4 py-2 font-normal">Saldo</th>
              </tr>
            </thead>
            <tbody>
              {c.meses.slice(0, n).map((m) => (
                <tr key={m.competencia} className="border-b border-slate-50 text-right last:border-0 dark:border-slate-800/50">
                  <td className="px-4 py-2 text-left">{formatarCompetencia(m.competencia)}</td>
                  <td className="px-2 py-2">
                    <Valor centavos={m.receitas.total_centavos} className="text-emerald-600" />
                    {m.receitas.variaveis_estimadas_centavos > 0 && (
                      <span className="block text-xs text-slate-400">
                        <Valor centavos={m.receitas.variaveis_estimadas_centavos} /> est.
                      </span>
                    )}
                  </td>
                  <td className="px-2 py-2"><Valor centavos={m.despesas.recorrentes_centavos} /></td>
                  <td className="px-2 py-2"><Valor centavos={m.despesas.comprometido_centavos} /></td>
                  <td className="px-2 py-2 text-slate-500"><Valor centavos={m.despesas.estimado_centavos} /></td>
                  <td className="px-2 py-2">
                    <Valor centavos={m.resultado_centavos} sinal className={m.resultado_centavos < 0 ? 'text-rose-600' : 'text-emerald-600'} />
                    {m.aportes_centavos > 0 && (
                      <span className="block text-xs text-slate-400">
                        após <Valor centavos={m.aportes_centavos} /> em metas
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-2 font-medium">
                    <Valor centavos={m.saldo_centavos} className={m.saldo_centavos < 0 ? 'text-rose-600' : ''} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Cartao>
    </>
  );
}

function Linha({ rotulo, v, sinal, dica, tracejado }: { rotulo: string; v: number; sinal?: '+' | '−'; dica?: string; tracejado?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-3 py-1.5 text-sm">
      <span className="text-slate-600 dark:text-slate-400">
        {rotulo}
        {dica && <span className="block text-xs text-slate-400">{dica}</span>}
      </span>
      <span className={cn('num', tracejado && 'rounded border border-dashed border-slate-300 px-1 dark:border-slate-600')}>
        {sinal && <span className="text-slate-400">{sinal} </span>}
        <Valor centavos={v} />
      </span>
    </div>
  );
}

// ---------- 30 dias ----------

function Fluxo30({ c, s0 }: { c: CenarioProjecao; s0: number }) {
  const eixo = useEixoMoeda();
  const dados = [{ dia: 'agora', saldo: s0 }, ...c.fluxo_30_dias.map((d) => ({ dia: formatarDataCurta(d.data), saldo: d.saldo_centavos }))];
  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-5">
      <Cartao className="lg:col-span-3">
        <h2 className="mb-3 text-sm font-medium">Saldo dia a dia</h2>
        <div className="h-64">
          <ResponsiveContainer>
            <LineChart data={dados} margin={{ left: 0, right: 8, top: 4 }}>
              <CartesianGrid vertical={false} strokeOpacity={0.15} />
              <XAxis dataKey="dia" tickLine={false} axisLine={false} stroke="#94a3b8" fontSize={11} />
              <YAxis tickFormatter={eixo.tick} tickLine={false} axisLine={false} width={64} stroke="#94a3b8" fontSize={12} />
              <Tooltip formatter={(v: number) => eixo.tooltip(v)} contentStyle={{ borderRadius: 8, fontSize: 12 }} />
              <ReferenceLine y={0} stroke="#e11d48" strokeDasharray="3 3" />
              <Line isAnimationActive={false} type="stepAfter" dataKey="saldo" name="Saldo" stroke={cores.saldo} strokeWidth={2.5} dot={{ r: 3 }} />
            </LineChart>
          </ResponsiveContainer>
        </div>
        <p className="mt-1 text-xs text-slate-500">
          Só o que tem data: receitas previstas, contas, faturas e recorrências. Gastos do dia a dia não entram aqui.
          {c.cenario === 'conservador' && ' No conservador, receitas variáveis contam 80%.'}
        </p>
      </Cartao>
      <Cartao className="p-0 lg:col-span-2">
        <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Próximos 30 dias</h2>
        {c.fluxo_30_dias.length === 0 ? (
          <Vazio>Nada com data nos próximos 30 dias.</Vazio>
        ) : (
          <ul className="max-h-[28rem] divide-y divide-slate-100 overflow-y-auto dark:divide-slate-800">
            {c.fluxo_30_dias.map((d) => (
              <li key={d.data} className="px-4 py-2.5">
                <div className="mb-1 flex items-baseline justify-between text-xs text-slate-500">
                  <span>{formatarData(d.data)}</span>
                  <span>
                    saldo <Valor centavos={d.saldo_centavos} className={d.saldo_centavos < 0 ? 'font-medium text-rose-600' : 'font-medium text-slate-700 dark:text-slate-300'} />
                  </span>
                </div>
                {d.itens.map((it, i) => (
                  <div key={i} className="flex items-center justify-between gap-2 text-sm">
                    <span className="min-w-0 truncate">
                      {it.tipo === 'fatura' ? (
                        <Link className="hover:underline" to={`/cartoes/${it.cartao_id}/faturas/${it.competencia}`}>{it.descricao}</Link>
                      ) : (
                        it.descricao
                      )}
                      {it.atrasado && <span className="ml-1.5"><Selo cor="vermelho">atrasado</Selo></span>}
                      {it.virtual && <span className="ml-1.5"><Selo cor="azul">a lançar</Selo></span>}
                    </span>
                    <Valor centavos={it.valor_centavos} sinal className={it.valor_centavos > 0 ? 'text-emerald-600' : 'text-rose-600'} />
                  </div>
                ))}
              </li>
            ))}
          </ul>
        )}
      </Cartao>
    </div>
  );
}

// ---------- explicação ----------

function ComoCalculamos({ p, cenario }: { p: Projecao; cenario: CenarioProj }) {
  const nome = useNomeUsuario();
  const h = p.historico;
  const ajuste = { conservador: 'gastos +10%, receitas variáveis −20% ou o pior mês', base: 'médias do histórico', otimista: 'gastos −10%, receitas variáveis no melhor mês' }[cenario];
  return (
    <Cartao className="mt-3">
      <h2 className="mb-2 flex items-center gap-2 text-sm font-medium">
        <Info className="h-4 w-4" /> Como calculamos
      </h2>
      <div className="grid gap-4 text-sm text-slate-600 md:grid-cols-2 dark:text-slate-400">
        <div className="space-y-1.5">
          <p>
            <strong className="text-slate-900 dark:text-slate-100">Previsto</strong> é o que já está lançado ou é recorrente: salários fixos, contas, parcelas.
          </p>
          <p>
            <strong className="text-slate-900 dark:text-slate-100">Estimado</strong> vem do histórico
            {h.meses > 0 && h.de && h.ate ? ` (${formatarCompetencia(h.de)} a ${formatarCompetencia(h.ate)}, ${h.meses} meses)` : ''}: gasto médio do dia a dia de{' '}
            <Valor centavos={h.gasto_medio_centavos} className="font-medium text-slate-900 dark:text-slate-100" />/mês, descontado do que já está comprometido no mês.
          </p>
          <p>Cenário {cenario}: {ajuste}.</p>
        </div>
        <div>
          <p className="mb-1.5">Renda variável recebida por mês no histórico:</p>
          {h.renda_variavel_por_usuario.map((u) => (
            <div key={u.usuario_id} className="flex items-center justify-between gap-2 py-1">
              <span className="flex items-center gap-2"><Avatar id={u.usuario_id} /> {nome(u.usuario_id)}</span>
              <span className="text-xs">
                mín <Valor centavos={u.min_centavos} /> · média <Valor centavos={u.media_centavos} /> · máx <Valor centavos={u.max_centavos} />
              </span>
            </div>
          ))}
        </div>
      </div>
    </Cartao>
  );
}
