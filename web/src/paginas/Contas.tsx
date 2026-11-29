import { useState, type FormEvent } from 'react';
import { ArrowRight, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react';
import { enviar, useContas, useMutacao, useTransferencias, useUsuarios } from '@/api/hooks';
import type { Conta } from '@/api/tipos';
import { Avatar, useNomeUsuario } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selecao, Selo, Valor, Vazio } from '@/componentes/ui';
import { formatarData, hojeLocal } from '@/lib/datas';
import { Menu, SeletorConta } from './Despesas';

const tipos: [Conta['tipo'], string][] = [
  ['corrente', 'Conta corrente'], ['poupanca', 'Poupança'], ['carteira', 'Carteira'], ['investimento', 'Investimento'], ['reserva', 'Reserva'],
];

export default function Contas() {
  const { data, isLoading } = useContas();
  const { data: transf } = useTransferencias();
  const nome = useNomeUsuario();
  const [form, setForm] = useState<Conta | 'nova' | null>(null);
  const [transferir, setTransferir] = useState(false);
  const excluirT = useMutacao((id: number) => enviar('DELETE', `/transferencias/${id}`)(), 'Transferência removida');
  const nomeConta = (id: number) => data?.find((c) => c.id === id)?.nome ?? '—';

  return (
    <>
      <Cabecalho titulo="Contas">
        <Botao variante="secundario" onClick={() => setTransferir(true)}>
          <ArrowRight className="h-4 w-4" /> Transferir
        </Botao>
        <Botao onClick={() => setForm('nova')}>
          <Plus className="h-4 w-4" /> Nova conta
        </Botao>
      </Cabecalho>

      <Cartao className="p-0">
        {isLoading ? (
          <Carregando />
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {data?.map((c) => (
              <li key={c.id} className="flex items-center gap-3 px-4 py-3">
                {c.titular_usuario_id ? <Avatar id={c.titular_usuario_id} /> : <span className="h-6 w-6 rounded-full bg-slate-200 dark:bg-slate-700" title="Conjunta" />}
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">
                    {c.nome} {!c.ativa && <Selo>inativa</Selo>} {!c.liquida && <Selo cor="azul">não líquida</Selo>}
                  </p>
                  <p className="text-xs text-slate-500">
                    {tipos.find((t) => t[0] === c.tipo)?.[1]} · {c.titular_usuario_id ? nome(c.titular_usuario_id) : 'Conjunta'}
                  </p>
                </div>
                <Valor centavos={c.saldo_atual_centavos} className={c.saldo_atual_centavos < 0 ? 'font-medium text-rose-600' : 'font-medium'} />
                <AcoesConta c={c} editar={() => setForm(c)} />
              </li>
            ))}
          </ul>
        )}
      </Cartao>
      <p className="mt-2 text-xs text-slate-500">
        Saldo = saldo inicial + recebimentos e transferências de entrada − despesas pagas, faturas pagas e transferências de saída, até hoje.
      </p>

      <h2 className="mb-2 mt-6 text-sm font-medium">Transferências</h2>
      <Cartao className="p-0">
        {!transf?.length ? (
          <Vazio>Nenhuma transferência.</Vazio>
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {transf.map((t) => (
              <li key={t.id} className="flex items-center gap-3 px-4 py-3 text-sm">
                <div className="min-w-0 flex-1">
                  <p className="truncate">
                    {nomeConta(t.conta_origem_id)} → {nomeConta(t.conta_destino_id)}
                    {t.tipo === 'acerto_divisao' && <span className="ml-2"><Selo cor="azul">acerto</Selo></span>}
                  </p>
                  <p className="text-xs text-slate-500">{formatarData(t.data)}{t.descricao && ` · ${t.descricao}`}</p>
                </div>
                <Valor centavos={t.valor_centavos} className="font-medium" />
                <button className="rounded-md p-2 text-slate-400 hover:bg-slate-100 hover:text-rose-600 dark:hover:bg-slate-800" onClick={() => confirm('Remover esta transferência?') && excluirT.mutate(t.id)} aria-label="Remover">
                  <Trash2 className="h-4 w-4" />
                </button>
              </li>
            ))}
          </ul>
        )}
      </Cartao>

      <TrocarSenha />

      <Gaveta aberta={form !== null} aoFechar={() => setForm(null)} titulo={form === 'nova' ? 'Nova conta' : 'Editar conta'}>
        {form !== null && <FormConta conta={form === 'nova' ? undefined : form} aoConcluir={() => setForm(null)} />}
      </Gaveta>
      <Gaveta aberta={transferir} aoFechar={() => setTransferir(false)} titulo="Nova transferência">
        {transferir && <FormTransferencia aoConcluir={() => setTransferir(false)} />}
      </Gaveta>
    </>
  );
}

function AcoesConta({ c, editar }: { c: Conta; editar: () => void }) {
  const excluir = useMutacao(enviar('DELETE', `/contas/${c.id}`), 'Conta excluída');
  return (
    <Menu
      icone={<MoreHorizontal className="h-4 w-4" />}
      itens={[
        { rotulo: 'Editar', icone: Pencil, acao: editar },
        { rotulo: 'Excluir', icone: Trash2, perigo: true, acao: () => confirm(`Excluir "${c.nome}"? Prefira desativar se ela tem movimentos.`) && excluir.mutate(undefined) },
      ]}
    />
  );
}

function FormConta({ conta, aoConcluir }: { conta?: Conta; aoConcluir: () => void }) {
  const { data: usuarios } = useUsuarios();
  const [f, setF] = useState({
    nome: conta?.nome ?? '',
    tipo: conta?.tipo ?? ('corrente' as Conta['tipo']),
    instituicao: conta?.instituicao ?? '',
    titular_usuario_id: conta?.titular_usuario_id ?? 0,
    saldo_inicial_centavos: conta?.saldo_inicial_centavos ?? 0,
    data_saldo_inicial: conta?.data_saldo_inicial ?? hojeLocal(),
    liquida: conta?.liquida ?? true,
    ativa: conta?.ativa ?? true,
  });
  const m = useMutacao(
    (c: unknown) => (conta ? enviar('PUT', `/contas/${conta.id}`)(c) : enviar('POST', '/contas')(c)),
    conta ? 'Conta atualizada' : 'Conta criada',
  );
  const salvar = (e: FormEvent) => {
    e.preventDefault();
    m.mutate({ ...f, titular_usuario_id: f.titular_usuario_id || null }, { onSuccess: aoConcluir });
  };
  return (
    <form className="space-y-4" onSubmit={salvar}>
      <Campo rotulo="Nome">
        <Entrada value={f.nome} onChange={(e) => setF({ ...f, nome: e.target.value })} />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Tipo">
          <Selecao value={f.tipo} onChange={(e) => { const t = e.target.value as Conta['tipo']; setF({ ...f, tipo: t, liquida: t !== 'investimento' && t !== 'reserva' }); }}>
            {tipos.map(([v, r]) => (
              <option key={v} value={v}>{r}</option>
            ))}
          </Selecao>
        </Campo>
        <Campo rotulo="Instituição">
          <Entrada value={f.instituicao} onChange={(e) => setF({ ...f, instituicao: e.target.value })} placeholder="Opcional" />
        </Campo>
      </div>
      <Campo rotulo="Titular">
        <Alternador
          opcoes={[['0', 'Conjunta'], ...(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])]}
          valor={String(f.titular_usuario_id)}
          aoMudar={(v) => setF({ ...f, titular_usuario_id: Number(v) })}
        />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Saldo inicial">
          <EntradaValor valor={f.saldo_inicial_centavos} aoMudar={(v) => setF({ ...f, saldo_inicial_centavos: v })} />
        </Campo>
        <Campo rotulo="No início do dia">
          <Entrada type="date" value={f.data_saldo_inicial} onChange={(e) => setF({ ...f, data_saldo_inicial: e.target.value })} />
        </Campo>
      </div>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" className="h-4 w-4 accent-teal-600" checked={f.liquida} onChange={(e) => setF({ ...f, liquida: e.target.checked })} />
        Entra no saldo disponível
      </label>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" className="h-4 w-4 accent-teal-600" checked={f.ativa} onChange={(e) => setF({ ...f, ativa: e.target.checked })} />
        Ativa
      </label>
      <Botao className="w-full" disabled={m.isPending}>{conta ? 'Salvar' : 'Criar conta'}</Botao>
    </form>
  );
}

function FormTransferencia({ aoConcluir }: { aoConcluir: () => void }) {
  const { data: contas } = useContas();
  const [f, setF] = useState({ origem: 0, destino: 0, valor: 0, data: hojeLocal(), tipo: 'movimentacao' as 'movimentacao' | 'acerto_divisao', descricao: '' });
  const m = useMutacao(enviar('POST', '/transferencias'), 'Transferência registrada');
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate(
          { conta_origem_id: f.origem, conta_destino_id: f.destino, valor_centavos: f.valor, data: f.data, tipo: f.tipo, descricao: f.descricao },
          { onSuccess: aoConcluir },
        );
      }}
    >
      <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        Transferências só movem dinheiro entre contas: não contam como receita nem despesa.
      </p>
      <Campo rotulo="De">
        <SeletorConta valor={f.origem} aoMudar={(v) => setF({ ...f, origem: v })} contas={contas} />
      </Campo>
      <Campo rotulo="Para">
        <SeletorConta valor={f.destino} aoMudar={(v) => setF({ ...f, destino: v })} contas={contas} />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Valor">
          <EntradaValor valor={f.valor} aoMudar={(v) => setF({ ...f, valor: v })} />
        </Campo>
        <Campo rotulo="Data">
          <Entrada type="date" value={f.data} onChange={(e) => setF({ ...f, data: e.target.value })} />
        </Campo>
      </div>
      <Campo rotulo="Tipo" dica={f.tipo === 'acerto_divisao' ? 'Acerto da divisão de gastos entre Wesley e Marília.' : undefined}>
        <Alternador opcoes={[['movimentacao', 'Movimentação'], ['acerto_divisao', 'Acerto de divisão']]} valor={f.tipo} aoMudar={(v) => setF({ ...f, tipo: v })} />
      </Campo>
      <Campo rotulo="Descrição">
        <Entrada value={f.descricao} onChange={(e) => setF({ ...f, descricao: e.target.value })} placeholder="Opcional" />
      </Campo>
      <Botao className="w-full" disabled={m.isPending || !f.origem || !f.destino || f.valor <= 0}>Transferir</Botao>
    </form>
  );
}

function TrocarSenha() {
  const [atual, setAtual] = useState('');
  const [nova, setNova] = useState('');
  const m = useMutacao(enviar('POST', '/auth/senha'), 'Senha alterada. As outras sessões foram encerradas.');
  return (
    <>
      <h2 className="mb-2 mt-6 text-sm font-medium">Minha senha</h2>
      <Cartao>
        <form
          className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            m.mutate({ atual, nova }, { onSuccess: () => { setAtual(''); setNova(''); } });
          }}
        >
          <Campo rotulo="Senha atual">
            <Entrada type="password" autoComplete="current-password" value={atual} onChange={(e) => setAtual(e.target.value)} />
          </Campo>
          <Campo rotulo="Nova senha (mín. 10)">
            <Entrada type="password" autoComplete="new-password" value={nova} onChange={(e) => setNova(e.target.value)} />
          </Campo>
          <Botao disabled={m.isPending || !atual || nova.length < 10}>Alterar</Botao>
        </form>
      </Cartao>
    </>
  );
}
