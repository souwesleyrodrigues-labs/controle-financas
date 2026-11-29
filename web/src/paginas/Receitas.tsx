import { useState, type FormEvent } from 'react';
import { Check, MoreHorizontal, Pencil, Plus, Repeat, Trash2, Undo2, XCircle } from 'lucide-react';
import { toast } from 'sonner';
import { enviar, useCategorias, useContas, useEu, useMutacao, useReceitas, useUsuarios } from '@/api/hooks';
import type { Receita } from '@/api/tipos';
import { Avatar, SeletorCompetencia, useCompetencia } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selecao, SeloStatus, Valor, Vazio } from '@/componentes/ui';
import { formatarData, hojeLocal } from '@/lib/datas';
import { Menu } from './Despesas';

export default function Receitas() {
  const { comp } = useCompetencia();
  const [usuario, setUsuario] = useState(0);
  const { data, isLoading } = useReceitas({ competencia: comp, usuario_id: usuario });
  const { data: usuarios } = useUsuarios();
  const [form, setForm] = useState<Receita | 'nova' | null>(null);
  const [receber, setReceber] = useState<Receita | null>(null);

  const total = (data ?? []).filter((r) => r.status !== 'cancelada').reduce((s, r) => s + r.valor_liquido_centavos, 0);
  const recebido = (data ?? []).filter((r) => r.status === 'recebida').reduce((s, r) => s + r.valor_liquido_centavos, 0);

  return (
    <>
      <Cabecalho titulo="Receitas">
        <SeletorCompetencia />
        <Selecao className="w-auto" value={usuario} onChange={(e) => setUsuario(Number(e.target.value))}>
          <option value={0}>Todos</option>
          {usuarios?.map((u) => (
            <option key={u.id} value={u.id}>{u.nome}</option>
          ))}
        </Selecao>
        <Botao onClick={() => setForm('nova')}>
          <Plus className="h-4 w-4" /> Nova receita
        </Botao>
      </Cabecalho>

      <div className="mb-3 grid grid-cols-2 gap-3">
        <Cartao>
          <p className="text-sm text-slate-500">Total do mês (líquido)</p>
          <Valor centavos={total} className="text-xl font-semibold text-emerald-600" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Já recebido</p>
          <Valor centavos={recebido} className="text-xl font-semibold" />
        </Cartao>
      </div>

      <Cartao className="p-0">
        {isLoading ? (
          <Carregando />
        ) : !data?.length ? (
          <Vazio>Nenhuma receita neste mês.</Vazio>
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {data.map((r) => (
              <li key={r.id} className="flex items-center gap-3 px-4 py-3">
                <Avatar id={r.usuario_id} />
                <div className="min-w-0 flex-1">
                  <p className={r.status === 'cancelada' ? 'truncate text-slate-400 line-through' : 'truncate font-medium'}>
                    {r.descricao}
                    {r.recorrencia_id && <Repeat className="ml-1.5 inline h-3.5 w-3.5 text-slate-400" aria-label="Recorrente" />}
                  </p>
                  <p className="truncate text-xs text-slate-500">
                    {r.categoria_nome} · {r.tipo_renda === 'fixa' ? 'Fixa' : 'Variável'} ·{' '}
                    {r.data_recebimento ? `recebida ${formatarData(r.data_recebimento)}` : `prevista ${formatarData(r.data_prevista)}`}
                  </p>
                </div>
                <div className="flex flex-col items-end gap-1">
                  <Valor centavos={r.valor_liquido_centavos} className="font-medium text-emerald-600" />
                  <SeloStatus status={r.status_exibido} />
                </div>
                {r.status === 'prevista' && (
                  <Botao variante="secundario" className="hidden h-8 px-2 sm:inline-flex" onClick={() => setReceber(r)}>
                    <Check className="h-4 w-4" /> Receber
                  </Botao>
                )}
                <AcoesReceita r={r} editar={() => setForm(r)} receber={() => setReceber(r)} />
              </li>
            ))}
          </ul>
        )}
      </Cartao>

      <Gaveta aberta={form !== null} aoFechar={() => setForm(null)} titulo={form === 'nova' ? 'Nova receita' : 'Editar receita'}>
        {form !== null && <FormReceita receita={form === 'nova' ? undefined : form} aoConcluir={() => setForm(null)} />}
      </Gaveta>
      <Gaveta aberta={receber !== null} aoFechar={() => setReceber(null)} titulo="Marcar como recebida">
        {receber && <FormReceber r={receber} aoConcluir={() => setReceber(null)} />}
      </Gaveta>
    </>
  );
}

function AcoesReceita({ r, editar, receber }: { r: Receita; editar: () => void; receber: () => void }) {
  const desfazer = useMutacao(enviar('POST', `/receitas/${r.id}/desfazer-recebimento`), 'Recebimento desfeito');
  const cancelar = useMutacao(enviar('POST', `/receitas/${r.id}/cancelar`), 'Receita cancelada');
  const excluir = useMutacao(enviar('DELETE', `/receitas/${r.id}`), 'Receita excluída');
  return (
    <Menu
      icone={<MoreHorizontal className="h-4 w-4" />}
      itens={[
        r.status === 'prevista' && { rotulo: 'Receber', icone: Check, acao: receber },
        r.status !== 'cancelada' && { rotulo: 'Editar', icone: Pencil, acao: editar },
        r.status === 'recebida' && { rotulo: 'Desfazer recebimento', icone: Undo2, acao: () => desfazer.mutate(undefined) },
        r.status !== 'cancelada' && { rotulo: 'Cancelar', icone: XCircle, acao: () => cancelar.mutate(undefined) },
        { rotulo: 'Excluir', icone: Trash2, perigo: true, acao: () => confirm(`Excluir "${r.descricao}"?`) && excluir.mutate(undefined) },
      ]}
    />
  );
}

function FormReceber({ r, aoConcluir }: { r: Receita; aoConcluir: () => void }) {
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const padrao = usuarios?.find((u) => u.id === r.usuario_id)?.conta_padrao_id ?? undefined;
  const [data, setData] = useState(hojeLocal());
  const [conta, setConta] = useState<number | undefined>(r.conta_id ?? padrao);
  const [valor, setValor] = useState(r.valor_liquido_centavos);
  const m = useMutacao(enviar('POST', `/receitas/${r.id}/receber`), 'Receita recebida');
  const contaSel = conta ?? padrao;
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ data_recebimento: data, conta_id: contaSel, valor_liquido_centavos: valor }, { onSuccess: aoConcluir });
      }}
    >
      <p className="text-sm text-slate-600 dark:text-slate-400">{r.descricao}</p>
      <Campo rotulo="Valor líquido recebido" dica="Ajuste se o valor final foi diferente do previsto.">
        <EntradaValor valor={valor} aoMudar={setValor} />
      </Campo>
      <Campo rotulo="Data do recebimento">
        <Entrada type="date" value={data} onChange={(e) => setData(e.target.value)} />
      </Campo>
      <Campo rotulo="Conta">
        <Selecao value={contaSel ?? ''} onChange={(e) => setConta(Number(e.target.value))}>
          <option value="">Escolha…</option>
          {contas?.filter((c) => c.ativa).map((c) => (
            <option key={c.id} value={c.id}>{c.nome}</option>
          ))}
        </Selecao>
      </Campo>
      <Botao className="w-full" disabled={m.isPending || !contaSel}>Confirmar recebimento</Botao>
    </form>
  );
}

export function FormReceita({ receita, aoConcluir }: { receita?: Receita; aoConcluir: () => void }) {
  const eu = useEu();
  const { data: usuarios } = useUsuarios();
  const { data: categorias } = useCategorias('receita');
  const { data: contas } = useContas();
  const [f, setF] = useState({
    descricao: receita?.descricao ?? '',
    valor_liquido_centavos: receita?.valor_liquido_centavos ?? 0,
    valor_bruto_centavos: receita && receita.valor_bruto_centavos !== receita.valor_liquido_centavos ? receita.valor_bruto_centavos : 0,
    usuario_id: receita?.usuario_id ?? eu.data?.id ?? 0,
    categoria_id: receita?.categoria_id ?? 0,
    tipo_renda: receita?.tipo_renda ?? ('fixa' as 'fixa' | 'variavel'),
    data_prevista: receita?.data_prevista ?? hojeLocal(),
    recebida: receita ? receita.status === 'recebida' : false,
    data_recebimento: receita?.data_recebimento ?? hojeLocal(),
    conta_id: receita?.conta_id ?? (0 as number),
    origem: receita?.origem ?? '',
    observacoes: receita?.observacoes ?? '',
    repetir: false,
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));
  const cats = categorias?.filter((c) => c.ativa && (c.usuario_id === null || c.usuario_id === f.usuario_id)) ?? [];
  const contaPadrao = usuarios?.find((u) => u.id === f.usuario_id)?.conta_padrao_id ?? 0;
  const conta = f.conta_id || contaPadrao;

  const m = useMutacao(
    (corpo: unknown) => (receita ? enviar('PUT', `/receitas/${receita.id}`)(corpo) : enviar('POST', '/receitas')(corpo)),
    receita ? 'Receita atualizada' : 'Receita criada',
  );

  const mRec = useMutacao(enviar<{ geradas: number }>('POST', '/recorrencias'));
  const repetir = !receita && f.repetir;

  const salvar = (e: FormEvent) => {
    e.preventDefault();
    if (repetir) {
      mRec.mutate(
        {
          alvo: 'receita', descricao: f.descricao, valor_centavos: f.valor_liquido_centavos, valor_bruto_centavos: f.valor_bruto_centavos,
          frequencia: 'mensal', dia: Number(f.data_prevista.slice(8, 10)), data_inicio: f.data_prevista, categoria_id: f.categoria_id,
          usuario_id: f.usuario_id, tipo_renda: f.tipo_renda, conta_id: f.conta_id || null, origem: f.origem,
        },
        {
          onSuccess: (r) => {
            toast.success(`Recorrência criada · ${r.geradas} lançamento(s) gerado(s)`);
            aoConcluir();
          },
        },
      );
      return;
    }
    m.mutate(
      {
        descricao: f.descricao,
        valor_liquido_centavos: f.valor_liquido_centavos,
        valor_bruto_centavos: f.valor_bruto_centavos,
        usuario_id: f.usuario_id,
        categoria_id: f.categoria_id,
        tipo_renda: f.tipo_renda,
        data_prevista: f.data_prevista,
        status: f.recebida ? 'recebida' : 'prevista',
        data_recebimento: f.recebida ? f.data_recebimento : '',
        conta_id: f.recebida || conta ? conta || null : null,
        origem: f.origem,
        observacoes: f.observacoes,
      },
      { onSuccess: aoConcluir },
    );
  };

  return (
    <form className="space-y-4" onSubmit={salvar}>
      <Campo rotulo="Responsável">
        <Alternador
          opcoes={(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])}
          valor={String(f.usuario_id)}
          aoMudar={(v) => setF((x) => ({ ...x, usuario_id: Number(v), categoria_id: 0, conta_id: 0 }))}
        />
      </Campo>
      <Campo rotulo="Descrição">
        <Entrada value={f.descricao} onChange={(e) => set('descricao', e.target.value)} placeholder="Ex.: Salário, plantão HC" />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Valor líquido">
          <EntradaValor valor={f.valor_liquido_centavos} aoMudar={(v) => set('valor_liquido_centavos', v)} />
        </Campo>
        <Campo rotulo="Valor bruto" dica="Opcional">
          <EntradaValor valor={f.valor_bruto_centavos} aoMudar={(v) => set('valor_bruto_centavos', v)} />
        </Campo>
      </div>
      <Campo rotulo="Categoria">
        <Selecao value={f.categoria_id} onChange={(e) => set('categoria_id', Number(e.target.value))}>
          <option value={0}>Escolha…</option>
          {cats.map((c) => (
            <option key={c.id} value={c.id}>{c.nome}</option>
          ))}
        </Selecao>
      </Campo>
      <Campo rotulo="Tipo de renda" dica={f.tipo_renda === 'variavel' ? 'Renda variável só conta como realizada quando recebida.' : undefined}>
        <Alternador opcoes={[['fixa', 'Fixa'], ['variavel', 'Variável']]} valor={f.tipo_renda} aoMudar={(v) => set('tipo_renda', v)} />
      </Campo>
      <Campo rotulo="Data prevista">
        <Entrada type="date" value={f.data_prevista} onChange={(e) => set('data_prevista', e.target.value)} />
      </Campo>
      {!receita && (
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" className="mt-0.5 h-4 w-4 accent-teal-600" checked={f.repetir} onChange={(e) => set('repetir', e.target.checked)} />
          <span>
            Repetir todo mês
            {f.repetir && (
              <span className="block text-xs text-slate-500">
                Todo dia {Number(f.data_prevista.slice(8, 10))}, como prevista. Marque o recebimento a cada mês.
              </span>
            )}
          </span>
        </label>
      )}
      {!repetir && (
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="h-4 w-4 accent-teal-600" checked={f.recebida} onChange={(e) => set('recebida', e.target.checked)} />
          Já foi recebida
        </label>
      )}
      {f.recebida && !repetir && (
        <div className="grid grid-cols-2 gap-3">
          <Campo rotulo="Recebida em">
            <Entrada type="date" value={f.data_recebimento} onChange={(e) => set('data_recebimento', e.target.value)} />
          </Campo>
          <Campo rotulo="Conta">
            <Selecao value={conta} onChange={(e) => set('conta_id', Number(e.target.value))}>
              <option value={0}>Escolha…</option>
              {contas?.filter((c) => c.ativa).map((c) => (
                <option key={c.id} value={c.id}>{c.nome}</option>
              ))}
            </Selecao>
          </Campo>
        </div>
      )}
      <Campo rotulo="Origem" dica="Opcional: hospital, cliente…">
        <Entrada value={f.origem} onChange={(e) => set('origem', e.target.value)} />
      </Campo>
      <Botao className="w-full" disabled={m.isPending || mRec.isPending}>{receita ? 'Salvar' : repetir ? 'Criar recorrência' : 'Criar receita'}</Botao>
    </form>
  );
}
