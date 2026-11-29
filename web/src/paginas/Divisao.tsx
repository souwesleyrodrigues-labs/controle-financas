import { useState } from 'react';
import { AlertTriangle, ArrowRight, CheckCircle2, Settings2 } from 'lucide-react';
import { enviar, useConfigDivisao, useContas, useDivisao, useMutacao, useUsuarios } from '@/api/hooks';
import type { ConfigDivisao, PessoaDivisao, SugestaoAcerto } from '@/api/tipos';
import { Avatar, SeletorCompetencia, useCompetencia, useNomeUsuario } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selo, Valor, Vazio } from '@/componentes/ui';
import { formatarCompetencia, formatarCompetenciaLonga, formatarData, hojeLocal } from '@/lib/datas';
import { centavosParaEntrada, formatBP, parseBRL } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';
import { SeletorConta } from './Despesas';

const nomesModelo = { igualitaria: 'Igualitária (50/50)', proporcional: 'Proporcional à renda', personalizada: 'Percentuais fixos' };

const avisos: Record<string, string> = {
  RENDA_ZERO_DIVISAO_IGUAL: 'Nenhuma renda recebida na base de cálculo: este mês foi dividido meio a meio.',
  PERCENTUAIS_NAO_DEFINIDOS_DIVISAO_IGUAL: 'Os percentuais fixos não somam 100%: este mês foi dividido meio a meio.',
};

export default function Divisao() {
  const { comp } = useCompetencia();
  const { data: d, isLoading } = useDivisao(comp);
  const nome = useNomeUsuario();
  const [config, setConfig] = useState(false);
  const [acerto, setAcerto] = useState<SugestaoAcerto | null>(null);

  if (isLoading || !d) return <Carregando />;
  const sg = d.sugestao_acumulada;

  return (
    <>
      <Cabecalho titulo="Divisão">
        <SeletorCompetencia />
        <Botao variante="secundario" onClick={() => setConfig(true)}>
          <Settings2 className="h-4 w-4" /> {nomesModelo[d.modelo]}
        </Botao>
      </Cabecalho>

      {d.avisos.map((a) => (
        <Cartao key={a} className="mb-3 flex items-center gap-3 border-amber-200 bg-amber-50 text-sm text-amber-900 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          <AlertTriangle className="h-5 w-5 shrink-0 text-amber-600" /> {avisos[a] ?? a}
        </Cartao>
      ))}

      {/* o que falta acertar: soma de todos os meses (RN-DIV-05) */}
      <Cartao className={cn('mb-3', sg ? 'border-teal-200 dark:border-teal-900' : '')}>
        <div className="flex flex-wrap items-center justify-between gap-4">
          {sg ? (
            <div className="flex items-center gap-3">
              <Avatar id={sg.de_usuario_id} />
              <ArrowRight className="h-4 w-4 text-slate-400" />
              <Avatar id={sg.para_usuario_id} />
              <div>
                <p className="text-sm text-slate-500">Para ficar tudo acertado</p>
                <p className="text-lg font-semibold">
                  {nome(sg.de_usuario_id)} transfere <Valor centavos={sg.valor_centavos} /> para {nome(sg.para_usuario_id)}
                </p>
              </div>
            </div>
          ) : (
            <div className="flex items-center gap-3">
              <CheckCircle2 className="h-8 w-8 text-emerald-600" />
              <div>
                <p className="text-lg font-semibold">Tudo acertado</p>
                <p className="text-sm text-slate-500">Ninguém deve nada a ninguém até {formatarCompetenciaLonga(d.competencia)}.</p>
              </div>
            </div>
          )}
          {sg && <Botao onClick={() => setAcerto(sg)}>Registrar acerto</Botao>}
        </div>
        <p className="mt-3 text-xs text-slate-500">
          Soma dos saldos de {formatarCompetencia(d.acumulado_desde)} até {formatarCompetencia(d.competencia)}. Acertos contam no mês em que a transferência é feita.
        </p>
      </Cartao>

      <div className="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Cartao>
          <p className="text-sm text-slate-500">Gastos compartilhados do mês</p>
          <Valor centavos={d.compartilhado_centavos} className="text-xl font-semibold" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Já pagos (entram na conta)</p>
          <Valor centavos={d.compartilhado_pago_centavos} className="text-xl font-semibold" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Ainda pendentes</p>
          <Valor centavos={d.compartilhado_pendente_centavos} className="text-xl font-semibold text-slate-500" />
          <p className="text-xs text-slate-500">Entram quando forem pagos</p>
        </Cartao>
      </div>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {d.pessoas.map((p) => (
          <CartaoPessoa key={p.usuario_id} p={p} modelo={d.modelo} baseUsada={d.base_usada} />
        ))}
      </div>

      <div className="mt-3 grid grid-cols-1 gap-3 lg:grid-cols-2">
        <Cartao className="p-0">
          <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Últimos meses</h2>
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-slate-100 text-left text-xs text-slate-500 dark:border-slate-800">
                <th className="px-4 py-2 font-normal">Mês</th>
                <th className="px-2 py-2 text-right font-normal">Compartilhado</th>
                {d.pessoas.map((p) => (
                  <th key={p.usuario_id} className="px-4 py-2 text-right font-normal">{nome(p.usuario_id)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {d.historico.map((h) => (
                <tr key={h.competencia} className="border-b border-slate-50 last:border-0 dark:border-slate-800/50">
                  <td className="px-4 py-2">{formatarCompetencia(h.competencia)}</td>
                  <td className="px-2 py-2 text-right"><Valor centavos={h.compartilhado_centavos} className="text-slate-500" /></td>
                  {h.saldos.map((s) => (
                    <td key={s.usuario_id} className="px-4 py-2 text-right">
                      <Valor centavos={s.saldo_centavos} sinal className={corSaldo(s.saldo_centavos)} />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          <p className="px-4 py-3 text-xs text-slate-500">Positivo: tem a receber. Negativo: tem a pagar.</p>
        </Cartao>

        <div className="space-y-3">
          <Cartao className="p-0">
            <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Gastos individuais pagos pelo outro</h2>
            {d.individuais.length === 0 ? (
              <Vazio>Nenhum neste mês.</Vazio>
            ) : (
              <ul className="divide-y divide-slate-100 dark:divide-slate-800">
                {d.individuais.map((g, i) => (
                  <li key={i} className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm">
                    <span className="min-w-0 truncate">
                      {g.descricao}
                      <span className="block text-xs text-slate-500">
                        {nome(g.pago_por_usuario_id)} pagou, é de {nome(g.beneficiario_usuario_id)}
                      </span>
                    </span>
                    <Valor centavos={g.valor_centavos} />
                  </li>
                ))}
              </ul>
            )}
          </Cartao>
          <Cartao className="p-0">
            <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Acertos do mês</h2>
            {d.acertos.length === 0 ? (
              <Vazio>Nenhum acerto registrado.</Vazio>
            ) : (
              <AcertosLista acertos={d.acertos} />
            )}
          </Cartao>
        </div>
      </div>

      <Gaveta aberta={config} aoFechar={() => setConfig(false)} titulo="Como dividir os gastos">
        {config && <FormConfig aoConcluir={() => setConfig(false)} />}
      </Gaveta>
      <Gaveta aberta={acerto !== null} aoFechar={() => setAcerto(null)} titulo="Registrar acerto">
        {acerto && <FormAcerto s={acerto} aoConcluir={() => setAcerto(null)} />}
      </Gaveta>
    </>
  );
}

const corSaldo = (v: number) => (v > 0 ? 'text-emerald-600' : v < 0 ? 'text-rose-600' : 'text-slate-500');

function CartaoPessoa({ p, modelo, baseUsada }: { p: PessoaDivisao; modelo: string; baseUsada: string }) {
  const nome = useNomeUsuario();
  const linha = (rotulo: string, v: number, dica?: React.ReactNode, sinal?: '+' | '−') => (
    <div className="flex items-baseline justify-between gap-3 py-1.5 text-sm">
      <span className="text-slate-600 dark:text-slate-400">
        {rotulo}
        {dica && <span className="block text-xs text-slate-400">{dica}</span>}
      </span>
      <span className="num">
        {sinal && <span className="text-slate-400">{sinal} </span>}
        <Valor centavos={v} />
      </span>
    </div>
  );
  return (
    <Cartao>
      <div className="mb-3 flex items-center justify-between">
        <span className="flex items-center gap-2 font-medium">
          <Avatar id={p.usuario_id} /> {nome(p.usuario_id)}
        </span>
        <Selo cor="azul">{formatBP(p.peso_bp)} dos gastos</Selo>
      </div>
      {modelo === 'proporcional' && baseUsada && (
        <p className="mb-2 text-xs text-slate-500">
          Renda {baseUsada === 'mes' ? 'recebida no mês' : 'dos 3 meses anteriores'}: <Valor centavos={p.renda_base_centavos} />
        </p>
      )}
      <div className="divide-y divide-slate-100 dark:divide-slate-800">
        {linha('Pagou de gastos compartilhados', p.pago_centavos)}
        {linha('Sua parte do que foi pago', p.cota_paga_centavos, <>Parte do total do mês: <Valor centavos={p.cota_centavos} /></>, '−')}
        {p.individual_pago_centavos > 0 && linha('Pagou coisas só do outro', p.individual_pago_centavos, undefined, '+')}
        {p.individual_recebido_centavos > 0 && linha('O outro pagou coisas suas', p.individual_recebido_centavos, undefined, '−')}
        {p.acertos_centavos !== 0 && linha(p.acertos_centavos > 0 ? 'Acertos enviados' : 'Acertos recebidos', Math.abs(p.acertos_centavos), undefined, p.acertos_centavos > 0 ? '+' : '−')}
      </div>
      <div className="mt-2 flex items-baseline justify-between border-t border-slate-200 pt-3 dark:border-slate-700">
        <span className="text-sm font-medium">{p.saldo_centavos > 0 ? 'A receber no mês' : p.saldo_centavos < 0 ? 'A pagar no mês' : 'Saldo do mês'}</span>
        <Valor centavos={Math.abs(p.saldo_centavos)} className={cn('text-lg font-semibold', corSaldo(p.saldo_centavos))} />
      </div>
    </Cartao>
  );
}

function AcertosLista({ acertos }: { acertos: { id: number; conta_origem_id: number; conta_destino_id: number; valor_centavos: number; data: string }[] }) {
  const { data: contas } = useContas();
  const excluir = useMutacao((id: number) => enviar('DELETE', `/transferencias/${id}`)(), 'Acerto removido');
  const conta = (id: number) => contas?.find((c) => c.id === id)?.nome ?? '—';
  return (
    <ul className="divide-y divide-slate-100 dark:divide-slate-800">
      {acertos.map((t) => (
        <li key={t.id} className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm">
          <span className="min-w-0 truncate">
            {conta(t.conta_origem_id)} → {conta(t.conta_destino_id)}
            <span className="block text-xs text-slate-500">{formatarData(t.data)}</span>
          </span>
          <span className="flex items-center gap-2">
            <Valor centavos={t.valor_centavos} />
            <button className="text-xs text-slate-400 hover:text-rose-600" onClick={() => confirm('Remover este acerto?') && excluir.mutate(t.id)}>
              remover
            </button>
          </span>
        </li>
      ))}
    </ul>
  );
}

function FormAcerto({ s, aoConcluir }: { s: SugestaoAcerto; aoConcluir: () => void }) {
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const nome = useNomeUsuario();
  const padrao = (uid: number) => usuarios?.find((u) => u.id === uid)?.conta_padrao_id ?? 0;
  const [origem, setOrigem] = useState(0);
  const [destino, setDestino] = useState(0);
  const [valor, setValor] = useState(s.valor_centavos);
  const [data, setData] = useState(hojeLocal());
  const o = origem || padrao(s.de_usuario_id);
  const d = destino || padrao(s.para_usuario_id);
  const doTitular = (uid: number) => contas?.filter((c) => c.titular_usuario_id === uid);
  const m = useMutacao(enviar('POST', '/transferencias'), 'Acerto registrado');
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ conta_origem_id: o, conta_destino_id: d, valor_centavos: valor, data, tipo: 'acerto_divisao', descricao: 'Acerto da divisão' }, { onSuccess: aoConcluir });
      }}
    >
      <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        Registre depois de fazer o Pix ou a transferência de verdade. O acerto move dinheiro entre as contas, mas não conta como receita nem despesa.
      </p>
      <Campo rotulo={`Sai da conta de ${nome(s.de_usuario_id)}`}>
        <SeletorConta valor={o} aoMudar={setOrigem} contas={doTitular(s.de_usuario_id)} />
      </Campo>
      <Campo rotulo={`Entra na conta de ${nome(s.para_usuario_id)}`}>
        <SeletorConta valor={d} aoMudar={setDestino} contas={doTitular(s.para_usuario_id)} />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Valor" dica={valor !== s.valor_centavos ? 'Acerto parcial: o restante continua pendente.' : undefined}>
          <EntradaValor valor={valor} aoMudar={setValor} />
        </Campo>
        <Campo rotulo="Data">
          <Entrada type="date" value={data} onChange={(e) => setData(e.target.value)} />
        </Campo>
      </div>
      <Botao className="w-full" disabled={m.isPending || !o || !d || valor <= 0}>Registrar acerto</Botao>
    </form>
  );
}

function FormConfig({ aoConcluir }: { aoConcluir: () => void }) {
  const { data: atual } = useConfigDivisao();
  const nome = useNomeUsuario();
  if (!atual) return <Carregando />;
  return <FormConfigCarregado atual={atual} nome={nome} aoConcluir={aoConcluir} />;
}

function FormConfigCarregado({ atual, nome, aoConcluir }: { atual: ConfigDivisao; nome: (id: number) => string; aoConcluir: () => void }) {
  const [modelo, setModelo] = useState(atual.modelo);
  const [base, setBase] = useState(atual.base_renda);
  const [pct, setPct] = useState<Record<number, string>>(() =>
    Object.fromEntries(atual.personalizados.map((p) => [p.usuario_id, p.bp ? centavosParaEntrada(p.bp) : ''])),
  );
  const bps = atual.personalizados.map((p) => ({ usuario_id: p.usuario_id, bp: parseBRL(pct[p.usuario_id] ?? '') ?? 0 }));
  const soma = bps.reduce((t, p) => t + p.bp, 0);
  const m = useMutacao(enviar('PUT', '/divisao/config'), 'Divisão atualizada');
  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ modelo, base_renda: base, personalizados: modelo === 'personalizada' ? bps : [] }, { onSuccess: aoConcluir });
      }}
    >
      <Campo rotulo="Modelo">
        <div className="space-y-2">
          {(Object.keys(nomesModelo) as (keyof typeof nomesModelo)[]).map((k) => (
            <label key={k} className={cn('flex cursor-pointer items-start gap-3 rounded-lg border p-3 text-sm', modelo === k ? 'border-teal-500 bg-teal-50/50 dark:bg-teal-950/30' : 'border-slate-200 dark:border-slate-700')}>
              <input type="radio" className="mt-0.5 accent-teal-600" checked={modelo === k} onChange={() => setModelo(k)} />
              <span>
                <span className="font-medium">{nomesModelo[k]}</span>
                <span className="block text-xs text-slate-500">
                  {k === 'igualitaria' && 'Cada um arca com metade dos gastos compartilhados.'}
                  {k === 'proporcional' && 'Quem ganha mais paga uma fatia maior, na proporção da renda líquida recebida.'}
                  {k === 'personalizada' && 'Vocês definem a porcentagem de cada um.'}
                </span>
              </span>
            </label>
          ))}
        </div>
      </Campo>
      {modelo === 'proporcional' && (
        <Campo rotulo="Renda usada no cálculo" dica="Se não houver renda nos 3 meses anteriores, usa a do próprio mês.">
          <Alternador opcoes={[['media_3m', 'Últimos 3 meses'], ['mes', 'Do próprio mês']]} valor={base} aoMudar={setBase} />
        </Campo>
      )}
      {modelo === 'personalizada' && (
        <div className="space-y-3">
          {atual.personalizados.map((p) => (
            <Campo key={p.usuario_id} rotulo={nome(p.usuario_id)}>
              <div className="relative">
                <Entrada
                  inputMode="decimal"
                  className="num pr-8"
                  value={pct[p.usuario_id] ?? ''}
                  onChange={(e) => setPct({ ...pct, [p.usuario_id]: e.target.value.replace(/[^\d,]/g, '') })}
                />
                <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-slate-400">%</span>
              </div>
            </Campo>
          ))}
          <p className={cn('text-sm', soma === 10000 ? 'text-emerald-600' : 'text-rose-600')}>Soma: {formatBP(soma)}</p>
        </div>
      )}
      <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        A mudança vale para todos os meses, inclusive os anteriores, porque a divisão é sempre recalculada.
      </p>
      <Botao className="w-full" disabled={m.isPending || (modelo === 'personalizada' && soma !== 10000)}>Salvar</Botao>
    </form>
  );
}
