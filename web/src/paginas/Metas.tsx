import { useState } from 'react';
import { BookOpen, Car, CheckCircle2, Hammer, Minus, MoreHorizontal, Pause, Pencil, PiggyBank, Plane, Play, Plus, ShieldCheck, Target, Trash2, TrendingUp } from 'lucide-react';
import { enviar, useContas, useContribuicoes, useEu, useMetas, useMutacao, useUsuarios } from '@/api/hooks';
import type { Meta, Reserva, TipoMeta } from '@/api/tipos';
import { Avatar, useNomeUsuario } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selecao, Selo, Valor, Vazio } from '@/componentes/ui';
import { formatarCompetencia, formatarCompetenciaLonga, formatarData, hojeLocal } from '@/lib/datas';
import { formatBP } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';
import { Menu, SeletorConta } from './Despesas';

const tipos: Record<TipoMeta, [string, typeof Target]> = {
  reserva_emergencia: ['Reserva de emergência', ShieldCheck],
  viagem: ['Viagem', Plane],
  reforma: ['Reforma', Hammer],
  compra_bem: ['Compra de bem', Car],
  educacao: ['Educação', BookOpen],
  investimento: ['Investimento', TrendingUp],
  outro: ['Outro', Target],
};

const situacoes = {
  atingida: ['verde', 'Alvo atingido'],
  no_prazo: ['verde', 'No prazo'],
  atrasada: ['vermelho', 'Fora do prazo'],
  sem_prazo: ['cinza', ''],
  sem_previsao: ['cinza', 'Sem aporte mensal definido'],
} as const;

export default function Metas() {
  const { data, isLoading } = useMetas();
  const [form, setForm] = useState<Meta | 'nova' | null>(null);
  const [contrib, setContrib] = useState<{ meta: Meta; tipo: 'aporte' | 'retirada' } | null>(null);
  const [hist, setHist] = useState<Meta | null>(null);
  if (isLoading || !data) return <Carregando />;
  return (
    <>
      <Cabecalho titulo="Metas">
        <Botao onClick={() => setForm('nova')}>
          <Plus className="h-4 w-4" /> Nova meta
        </Botao>
      </Cabecalho>

      <IndicadorReserva r={data.reserva} temMeta={data.itens.some((m) => m.tipo === 'reserva_emergencia')} criar={() => setForm('nova')} />

      {data.itens.length === 0 ? (
        <Cartao>
          <Vazio>Nenhuma meta ainda. Comece pela reserva de emergência.</Vazio>
        </Cartao>
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {data.itens.map((m) => (
            <CartaoMeta
              key={m.id}
              m={m}
              editar={() => setForm(m)}
              aportar={() => setContrib({ meta: m, tipo: 'aporte' })}
              retirar={() => setContrib({ meta: m, tipo: 'retirada' })}
              historico={() => setHist(m)}
            />
          ))}
        </div>
      )}

      <Gaveta aberta={form !== null} aoFechar={() => setForm(null)} titulo={form === 'nova' ? 'Nova meta' : 'Editar meta'}>
        {form !== null && <FormMeta meta={form === 'nova' ? undefined : form} aoConcluir={() => setForm(null)} />}
      </Gaveta>
      <Gaveta aberta={contrib !== null} aoFechar={() => setContrib(null)} titulo={contrib?.tipo === 'retirada' ? 'Retirar da meta' : 'Guardar na meta'}>
        {contrib && <FormContribuicao meta={contrib.meta} tipo={contrib.tipo} aoConcluir={() => setContrib(null)} />}
      </Gaveta>
      <Gaveta aberta={hist !== null} aoFechar={() => setHist(null)} titulo={hist ? `Movimentos · ${hist.nome}` : ''}>
        {hist && <Historico meta={hist} />}
      </Gaveta>
    </>
  );
}

function IndicadorReserva({ r, temMeta, criar }: { r: Reserva; temMeta: boolean; criar: () => void }) {
  const meses = r.meses_cobertos_decimos;
  const cor = meses === null ? 'text-slate-500' : meses >= 60 ? 'text-emerald-600' : meses >= 30 ? 'text-amber-600' : 'text-rose-600';
  return (
    <Cartao className="mb-3">
      <div className="flex flex-wrap items-center gap-4">
        <ShieldCheck className={cn('h-10 w-10', cor)} />
        <div className="min-w-0 flex-1">
          <p className="text-sm text-slate-500">Reserva de emergência</p>
          {meses === null ? (
            <p className="text-lg font-semibold">{r.janela_meses === 0 ? 'Sem histórico de gastos ainda' : 'Sem gastos essenciais no histórico'}</p>
          ) : (
            <p className="text-lg font-semibold">
              Cobre <span className={cor}>{Math.floor(meses / 10)},{meses % 10} meses</span> de gastos essenciais
            </p>
          )}
          <p className="text-xs text-slate-500">
            Guardado <Valor centavos={r.acumulado_centavos} /> · gasto essencial médio <Valor centavos={r.essencial_medio_centavos} />/mês
            {r.janela_de && r.janela_ate && <> ({formatarCompetencia(r.janela_de)} a {formatarCompetencia(r.janela_ate)})</>}. O usual é mirar de 3 a 6 meses.
          </p>
        </div>
        {!temMeta && <Botao variante="secundario" onClick={criar}>Criar reserva</Botao>}
      </div>
    </Cartao>
  );
}

function CartaoMeta({ m, editar, aportar, retirar, historico }: { m: Meta; editar: () => void; aportar: () => void; retirar: () => void; historico: () => void }) {
  const [rotulo, Icone] = tipos[m.tipo];
  const status = useMutacao((s: string) => enviar('POST', `/metas/${m.id}/status`)({ status: s }), 'Meta atualizada');
  const excluir = useMutacao(enviar('DELETE', `/metas/${m.id}`), 'Meta excluída');
  const [cor, txt] = situacoes[m.previsao.situacao];
  const ativa = m.status === 'ativa';
  return (
    <Cartao className={cn('flex flex-col gap-3', m.status !== 'ativa' && 'opacity-70')}>
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 items-center justify-center rounded-lg bg-teal-50 text-teal-700 dark:bg-teal-950 dark:text-teal-400">
            <Icone className="h-5 w-5" />
          </span>
          <div>
            <p className="font-medium">{m.nome}</p>
            <p className="text-xs text-slate-500">
              {rotulo}
              {m.status === 'pausada' && ' · pausada'}
              {m.status === 'concluida' && m.concluida_em && ` · concluída em ${formatarData(m.concluida_em)}`}
            </p>
          </div>
        </div>
        <Menu
          icone={<MoreHorizontal className="h-4 w-4" />}
          itens={[
            { rotulo: 'Ver movimentos', icone: PiggyBank, acao: historico },
            { rotulo: 'Editar', icone: Pencil, acao: editar },
            ativa && { rotulo: 'Pausar', icone: Pause, acao: () => status.mutate('pausada') },
            !ativa && { rotulo: 'Reativar', icone: Play, acao: () => status.mutate('ativa') },
            ativa && { rotulo: 'Concluir', icone: CheckCircle2, acao: () => status.mutate('concluida') },
            { rotulo: 'Excluir', icone: Trash2, perigo: true, acao: () => confirm(`Excluir a meta "${m.nome}"?`) && excluir.mutate(undefined) },
          ]}
        />
      </div>
      <div>
        <div className="mb-1 flex items-baseline justify-between">
          <Valor centavos={m.acumulado_centavos} className="text-xl font-semibold" />
          <span className="text-sm text-slate-500">de <Valor centavos={m.valor_alvo_centavos} /></span>
        </div>
        <div className="h-2.5 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
          <div className="h-full rounded-full bg-teal-600" style={{ width: `${m.progresso_bp / 100}%` }} />
        </div>
        <p className="mt-1 text-xs text-slate-500">{formatBP(m.progresso_bp)}</p>
      </div>
      <div className="space-y-1 text-xs text-slate-600 dark:text-slate-400">
        {m.contribuicao_mensal_planejada_centavos > 0 && (
          <p>
            Plano: <Valor centavos={m.contribuicao_mensal_planejada_centavos} />/mês · este mês: <Valor centavos={m.aportado_no_mes_centavos} />
          </p>
        )}
        <p className="flex flex-wrap items-center gap-1.5">
          {m.previsao.competencia && <>Conclui em {formatarCompetenciaLonga(m.previsao.competencia)}</>}
          {m.prazo && <> · prazo {formatarData(m.prazo)}</>}
          {txt && ativa && <Selo cor={cor}>{txt}</Selo>}
        </p>
        {m.previsao.situacao === 'atingida' && ativa && (
          <button className="font-medium text-teal-700 underline dark:text-teal-400" onClick={() => status.mutate('concluida')}>
            Alvo atingido: marcar como concluída
          </button>
        )}
      </div>
      <div className="mt-auto flex gap-2">
        <Botao className="flex-1" onClick={aportar} disabled={m.status === 'concluida'}>
          <Plus className="h-4 w-4" /> Guardar
        </Botao>
        <Botao variante="secundario" className="flex-1" onClick={retirar} disabled={m.acumulado_centavos <= 0}>
          <Minus className="h-4 w-4" /> Retirar
        </Botao>
      </div>
    </Cartao>
  );
}

function FormMeta({ meta, aoConcluir }: { meta?: Meta; aoConcluir: () => void }) {
  const { data: contas } = useContas();
  const [f, setF] = useState({
    nome: meta?.nome ?? '',
    tipo: meta?.tipo ?? ('reserva_emergencia' as TipoMeta),
    alvo: meta?.valor_alvo_centavos ?? 0,
    prazo: meta?.prazo ?? '',
    mensal: meta?.contribuicao_mensal_planejada_centavos ?? 0,
    conta: meta?.conta_id ?? 0,
  });
  const m = useMutacao(
    (c: unknown) => (meta ? enviar('PUT', `/metas/${meta.id}`)(c) : enviar('POST', '/metas')(c)),
    meta ? 'Meta atualizada' : 'Meta criada',
  );
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate(
          { nome: f.nome || tipos[f.tipo][0], tipo: f.tipo, valor_alvo_centavos: f.alvo, prazo: f.prazo, contribuicao_mensal_planejada_centavos: f.mensal, conta_id: f.conta || null },
          { onSuccess: aoConcluir },
        );
      }}
    >
      <Campo rotulo="Tipo">
        <Selecao value={f.tipo} onChange={(e) => setF({ ...f, tipo: e.target.value as TipoMeta })}>
          {Object.entries(tipos).map(([k, [r]]) => (
            <option key={k} value={k}>{r}</option>
          ))}
        </Selecao>
      </Campo>
      <Campo rotulo="Nome">
        <Entrada value={f.nome} onChange={(e) => setF({ ...f, nome: e.target.value })} placeholder={tipos[f.tipo][0]} />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Quanto juntar">
          <EntradaValor valor={f.alvo} aoMudar={(v) => setF({ ...f, alvo: v })} />
        </Campo>
        <Campo rotulo="Até quando" dica="Opcional">
          <Entrada type="date" value={f.prazo} onChange={(e) => setF({ ...f, prazo: e.target.value })} />
        </Campo>
      </div>
      <Campo rotulo="Quanto guardar por mês" dica="Entra nas projeções como saída planejada e define a previsão de conclusão.">
        <EntradaValor valor={f.mensal} aoMudar={(v) => setF({ ...f, mensal: v })} />
      </Campo>
      <Campo rotulo="Onde o dinheiro fica" dica="Opcional. Com uma conta, cada aporte pode mover o dinheiro de verdade até ela.">
        <SeletorConta valor={f.conta} aoMudar={(v) => setF({ ...f, conta: v })} contas={contas} />
      </Campo>
      {f.tipo === 'reserva_emergencia' && (
        <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
          Dica: crie uma conta do tipo "Reserva" (em Contas) para que esse dinheiro não conte como saldo disponível para gastar.
        </p>
      )}
      <Botao className="w-full" disabled={m.isPending || f.alvo <= 0}>{meta ? 'Salvar' : 'Criar meta'}</Botao>
    </form>
  );
}

function FormContribuicao({ meta, tipo, aoConcluir }: { meta: Meta; tipo: 'aporte' | 'retirada'; aoConcluir: () => void }) {
  const eu = useEu();
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const [valor, setValor] = useState(tipo === 'aporte' ? meta.contribuicao_mensal_planejada_centavos : 0);
  const [data, setData] = useState(hojeLocal());
  const [quem, setQuem] = useState(eu.data?.id ?? 0);
  const [movimentar, setMovimentar] = useState(meta.conta_id !== null);
  const [conta, setConta] = useState(0);
  const contaPadrao = usuarios?.find((u) => u.id === quem)?.conta_padrao_id ?? 0;
  const c = conta || contaPadrao;
  const contaMeta = contas?.find((x) => x.id === meta.conta_id);
  const m = useMutacao(enviar('POST', `/metas/${meta.id}/contribuicoes`), tipo === 'aporte' ? 'Valor guardado' : 'Retirada registrada');
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ tipo, valor_centavos: valor, data, usuario_id: quem, movimentar, conta_id: movimentar ? c : null }, { onSuccess: aoConcluir });
      }}
    >
      <p className="text-sm text-slate-600 dark:text-slate-400">
        {meta.nome} · guardado <Valor centavos={meta.acumulado_centavos} />
      </p>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Valor">
          <EntradaValor valor={valor} aoMudar={setValor} />
        </Campo>
        <Campo rotulo="Data">
          <Entrada type="date" value={data} onChange={(e) => setData(e.target.value)} />
        </Campo>
      </div>
      <Campo rotulo="Quem">
        <Alternador opcoes={(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])} valor={String(quem)} aoMudar={(v) => { setQuem(Number(v)); setConta(0); }} />
      </Campo>
      {contaMeta ? (
        <>
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5 h-4 w-4 accent-teal-600" checked={movimentar} onChange={(e) => setMovimentar(e.target.checked)} />
            <span>
              {tipo === 'aporte' ? `Transferir o dinheiro para ${contaMeta.nome}` : `Devolver o dinheiro de ${contaMeta.nome}`}
              <span className="block text-xs text-slate-500">Sem marcar, fica só como valor separado (reserva lógica).</span>
            </span>
          </label>
          {movimentar && (
            <Campo rotulo={tipo === 'aporte' ? 'Sai da conta' : 'Volta para a conta'}>
              <SeletorConta valor={c} aoMudar={setConta} contas={contas?.filter((x) => x.id !== meta.conta_id)} />
            </Campo>
          )}
        </>
      ) : (
        <p className="text-xs text-slate-500">Esta meta não tem conta própria: o valor fica registrado como separado, sem mover dinheiro.</p>
      )}
      <Botao className="w-full" disabled={m.isPending || valor <= 0 || (movimentar && !c)}>
        {tipo === 'aporte' ? 'Guardar' : 'Retirar'}
      </Botao>
    </form>
  );
}

function Historico({ meta }: { meta: Meta }) {
  const { data, isLoading } = useContribuicoes(meta.id);
  const { data: contas } = useContas();
  const nome = useNomeUsuario();
  const excluir = useMutacao((id: number) => enviar('DELETE', `/contribuicoes-meta/${id}`)(), 'Movimento excluído');
  if (isLoading) return <Carregando />;
  if (!data?.length) return <Vazio>Nenhum movimento ainda.</Vazio>;
  return (
    <ul className="divide-y divide-slate-100 dark:divide-slate-800">
      {data.map((c) => (
        <li key={c.id} className="flex items-center gap-3 py-2.5 text-sm">
          <Avatar id={c.usuario_id} />
          <div className="min-w-0 flex-1">
            <p>{c.valor_centavos > 0 ? 'Guardou' : 'Retirou'} · {formatarData(c.data)}</p>
            <p className="truncate text-xs text-slate-500">
              {nome(c.usuario_id)}
              {c.conta_outra_id ? ` · ${c.valor_centavos > 0 ? 'de' : 'para'} ${contas?.find((x) => x.id === c.conta_outra_id)?.nome ?? ''}` : ' · sem mover dinheiro'}
            </p>
          </div>
          <Valor centavos={c.valor_centavos} sinal className={c.valor_centavos > 0 ? 'text-emerald-600' : 'text-rose-600'} />
          <button className="rounded-md p-1.5 text-slate-400 hover:text-rose-600" onClick={() => confirm('Excluir este movimento? A transferência ligada a ele também é desfeita.') && excluir.mutate(c.id)} aria-label="Excluir">
            <Trash2 className="h-4 w-4" />
          </button>
        </li>
      ))}
    </ul>
  );
}
