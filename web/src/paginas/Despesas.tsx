import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { toast } from 'sonner';
import { Check, CreditCard, MoreHorizontal, Pencil, Plus, Repeat, Trash2, Undo2, XCircle, type LucideIcon } from 'lucide-react';
import {
  enviar, useCartoes, useCategorias, useContas, useDespesas, useEu, useMutacao, usePrimeiraFatura, useUsuarios,
} from '@/api/hooks';
import type { Despesa } from '@/api/tipos';
import { Avatar, SeletorCompetencia, useCompetencia, useNomeUsuario } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selecao, Selo, SeloStatus, Valor, Vazio } from '@/componentes/ui';
import { formatarCompetencia, formatarCompetenciaLonga, formatarData, hojeLocal, somarMeses } from '@/lib/datas';
import { formatBRL } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';

// ---------- menu de ações ----------

type ItemMenu = { rotulo: string; icone: LucideIcon; acao: () => void; perigo?: boolean };

export function Menu({ icone, itens }: { icone: ReactNode; itens: (ItemMenu | false | null | undefined)[] }) {
  const [aberto, setAberto] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!aberto) return;
    const f = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setAberto(false);
    document.addEventListener('mousedown', f);
    return () => document.removeEventListener('mousedown', f);
  }, [aberto]);
  return (
    <div className="relative" ref={ref}>
      <button className="rounded-md p-2 hover:bg-slate-100 dark:hover:bg-slate-800" onClick={() => setAberto((v) => !v)} aria-label="Ações">
        {icone}
      </button>
      {aberto && (
        <div className="absolute right-0 z-30 mt-1 min-w-48 rounded-lg border border-slate-200 bg-white py-1 shadow-lg dark:border-slate-700 dark:bg-slate-900">
          {itens.filter(Boolean).map((i) => {
            const it = i as ItemMenu;
            return (
              <button
                key={it.rotulo}
                className={cn('flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-slate-100 dark:hover:bg-slate-800', it.perigo && 'text-rose-600')}
                onClick={() => {
                  setAberto(false);
                  it.acao();
                }}
              >
                <it.icone className="h-4 w-4" /> {it.rotulo}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

// ---------- página ----------

export const formas: [string, string][] = [
  ['pix', 'Pix'], ['boleto', 'Boleto'], ['debito', 'Débito'], ['debito_automatico', 'Débito automático'],
  ['transferencia', 'Transferência'], ['dinheiro', 'Dinheiro'], ['outro', 'Outro'],
];
const nomeForma = (f: string) => formas.find((x) => x[0] === f)?.[1] ?? f;

export default function Despesas() {
  const { comp } = useCompetencia();
  const [status, setStatus] = useState('');
  const { data, isLoading } = useDespesas({ competencia: comp, status });
  const [form, setForm] = useState<Despesa | 'nova' | null>(null);
  const [pagar, setPagar] = useState<Despesa | null>(null);
  const nome = useNomeUsuario();

  const ativas = (data ?? []).filter((d) => d.status !== 'cancelada');
  const total = ativas.reduce((s, d) => s + d.valor_centavos, 0);
  const pendente = ativas.filter((d) => d.status === 'pendente').reduce((s, d) => s + d.valor_centavos, 0);

  return (
    <>
      <Cabecalho titulo="Despesas">
        <SeletorCompetencia />
        <Selecao className="w-auto" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">Todas</option>
          <option value="pendente">Pendentes</option>
          <option value="paga">Pagas</option>
          <option value="cancelada">Canceladas</option>
        </Selecao>
        <Botao onClick={() => setForm('nova')}>
          <Plus className="h-4 w-4" /> Nova despesa
        </Botao>
      </Cabecalho>

      <div className="mb-3 grid grid-cols-2 gap-3">
        <Cartao>
          <p className="text-sm text-slate-500">Fora do cartão neste mês</p>
          <Valor centavos={total} className="text-xl font-semibold text-rose-600" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">A pagar</p>
          <Valor centavos={pendente} className="text-xl font-semibold" />
        </Cartao>
      </div>
      <p className="mb-3 text-xs text-slate-500">
        Compras no cartão aparecem nas faturas, em <a className="underline" href="/cartoes">Cartões</a>, e entram no total de despesas do mês na visão geral.
      </p>

      <Cartao className="p-0">
        {isLoading ? (
          <Carregando />
        ) : !data?.length ? (
          <Vazio>Nenhuma despesa neste mês.</Vazio>
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {data.map((d) => (
              <li key={d.id} className="flex items-center gap-3 px-4 py-3">
                <Avatar id={d.pago_por_usuario_id} />
                <div className="min-w-0 flex-1">
                  <p className={d.status === 'cancelada' ? 'truncate text-slate-400 line-through' : 'truncate font-medium'}>
                    {d.descricao}
                    {d.parcela_total && <span className="ml-1 text-xs text-slate-500">({d.parcela_numero}/{d.parcela_total})</span>}
                    {d.recorrencia_id && <Repeat className="ml-1.5 inline h-3.5 w-3.5 text-slate-400" aria-label="Recorrente" />}
                  </p>
                  <p className="truncate text-xs text-slate-500">
                    {d.categoria_nome} · {nomeForma(d.forma_pagamento)} ·{' '}
                    {d.data_pagamento ? `paga ${formatarData(d.data_pagamento)}` : d.data_vencimento ? `vence ${formatarData(d.data_vencimento)}` : 'sem vencimento'}
                    {d.natureza === 'individual' && <> · para {nome(d.beneficiario_usuario_id)}</>}
                  </p>
                </div>
                <div className="flex flex-col items-end gap-1">
                  <Valor centavos={d.valor_centavos} className="font-medium text-rose-600" />
                  <SeloStatus status={d.status_exibido} />
                </div>
                {d.status === 'pendente' && (
                  <Botao variante="secundario" className="hidden h-8 px-2 sm:inline-flex" onClick={() => setPagar(d)}>
                    <Check className="h-4 w-4" /> Pagar
                  </Botao>
                )}
                <AcoesDespesa d={d} editar={() => setForm(d)} pagar={() => setPagar(d)} />
              </li>
            ))}
          </ul>
        )}
      </Cartao>

      <Gaveta aberta={form !== null} aoFechar={() => setForm(null)} titulo={form === 'nova' ? 'Nova despesa' : 'Editar despesa'}>
        {form !== null && <FormDespesa despesa={form === 'nova' ? undefined : form} aoConcluir={() => setForm(null)} />}
      </Gaveta>
      <Gaveta aberta={pagar !== null} aoFechar={() => setPagar(null)} titulo="Registrar pagamento">
        {pagar && <FormPagar d={pagar} aoConcluir={() => setPagar(null)} />}
      </Gaveta>
    </>
  );
}

function AcoesDespesa({ d, editar, pagar }: { d: Despesa; editar: () => void; pagar: () => void }) {
  const desfazer = useMutacao(enviar('POST', `/despesas/${d.id}/desfazer-pagamento`), 'Pagamento desfeito');
  const cancelar = useMutacao(enviar('POST', `/despesas/${d.id}/cancelar`), 'Despesa cancelada');
  const excluir = useMutacao(enviar('DELETE', `/despesas/${d.id}`), 'Despesa excluída');
  return (
    <Menu
      icone={<MoreHorizontal className="h-4 w-4" />}
      itens={[
        d.status === 'pendente' && { rotulo: 'Pagar', icone: Check, acao: pagar },
        d.status !== 'cancelada' && { rotulo: 'Editar', icone: Pencil, acao: editar },
        d.status === 'paga' && { rotulo: 'Desfazer pagamento', icone: Undo2, acao: () => desfazer.mutate(undefined) },
        d.status !== 'cancelada' && { rotulo: 'Cancelar', icone: XCircle, acao: () => cancelar.mutate(undefined) },
        { rotulo: 'Excluir', icone: Trash2, perigo: true, acao: () => confirm(`Excluir "${d.descricao}"?`) && excluir.mutate(undefined) },
      ]}
    />
  );
}

function FormPagar({ d, aoConcluir }: { d: Despesa; aoConcluir: () => void }) {
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const padrao = d.conta_id ?? usuarios?.find((u) => u.id === d.pago_por_usuario_id)?.conta_padrao_id ?? 0;
  const [data, setData] = useState(hojeLocal());
  const [conta, setConta] = useState(0);
  const m = useMutacao(enviar('POST', `/despesas/${d.id}/pagar`), 'Pagamento registrado');
  const c = conta || padrao;
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ data_pagamento: data, conta_id: c }, { onSuccess: aoConcluir });
      }}
    >
      <p className="text-sm">
        {d.descricao} · <Valor centavos={d.valor_centavos} className="font-medium" />
      </p>
      <Campo rotulo="Data do pagamento">
        <Entrada type="date" value={data} onChange={(e) => setData(e.target.value)} />
      </Campo>
      <Campo rotulo="Conta">
        <SeletorConta valor={c} aoMudar={setConta} contas={contas} />
      </Campo>
      <Botao className="w-full" disabled={m.isPending || !c}>Confirmar pagamento</Botao>
    </form>
  );
}

export function SeletorConta({ valor, aoMudar, contas }: { valor: number; aoMudar: (v: number) => void; contas?: { id: number; nome: string; ativa: boolean }[] }) {
  return (
    <Selecao value={valor} onChange={(e) => aoMudar(Number(e.target.value))}>
      <option value={0}>Escolha…</option>
      {contas?.filter((c) => c.ativa).map((c) => (
        <option key={c.id} value={c.id}>{c.nome}</option>
      ))}
    </Selecao>
  );
}

export function SeletorCategoria({ valor, aoMudar }: { valor: number; aoMudar: (v: number) => void }) {
  const { data } = useCategorias('despesa');
  const raizes = (data ?? []).filter((c) => c.categoria_pai_id === null && c.ativa);
  return (
    <Selecao value={valor} onChange={(e) => aoMudar(Number(e.target.value))}>
      <option value={0}>Escolha…</option>
      {raizes.map((r) => {
        const filhas = (data ?? []).filter((c) => c.categoria_pai_id === r.id && c.ativa);
        return filhas.length ? (
          <optgroup key={r.id} label={r.nome}>
            <option value={r.id}>{r.nome} (geral)</option>
            {filhas.map((f) => (
              <option key={f.id} value={f.id}>{f.nome}</option>
            ))}
          </optgroup>
        ) : (
          <option key={r.id} value={r.id}>{r.nome}</option>
        );
      })}
    </Selecao>
  );
}

/** Natureza + beneficiário (RN-DES-02). */
export function CampoNatureza({ natureza, beneficiario, aoMudar }: {
  natureza: 'individual' | 'compartilhada'; beneficiario: number; aoMudar: (n: 'individual' | 'compartilhada', b: number) => void;
}) {
  const { data: usuarios } = useUsuarios();
  return (
    <div className="space-y-2">
      <Alternador opcoes={[['compartilhada', 'Compartilhada'], ['individual', 'Individual']]} valor={natureza} aoMudar={(n) => aoMudar(n, beneficiario)} />
      {natureza === 'individual' && (
        <Alternador
          opcoes={(usuarios ?? []).map((u) => [String(u.id), 'Para ' + u.nome] as [string, string])}
          valor={String(beneficiario)}
          aoMudar={(b) => aoMudar(natureza, Number(b))}
        />
      )}
    </div>
  );
}

// ---------- formulário único ----------

export function FormDespesa({ despesa, aoConcluir }: { despesa?: Despesa; aoConcluir: () => void }) {
  const eu = useEu();
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const { data: cartoes } = useCartoes();
  const [f, setF] = useState({
    descricao: despesa?.descricao ?? '',
    valor: despesa?.valor_centavos ?? 0,
    categoria_id: despesa?.categoria_id ?? 0,
    forma: despesa?.forma_pagamento ?? 'pix',
    tipo_despesa: despesa?.tipo_despesa ?? ('variavel' as 'fixa' | 'variavel' | 'eventual'),
    pago_por: despesa?.pago_por_usuario_id ?? eu.data?.id ?? 0,
    natureza: despesa?.natureza ?? ('compartilhada' as 'individual' | 'compartilhada'),
    beneficiario: despesa?.beneficiario_usuario_id ?? eu.data?.id ?? 0,
    data_vencimento: despesa?.data_vencimento ?? hojeLocal(),
    paga: despesa ? despesa.status === 'paga' : true,
    data_pagamento: despesa?.data_pagamento ?? hojeLocal(),
    conta_id: despesa?.conta_id ?? 0,
    parcelas: 1,
    // cartão
    cartao_id: 0,
    data_compra: hojeLocal(),
    primeira_fatura: '',
    repetir: false,
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));
  const noCartao = f.forma === 'cartao_credito';
  const cartaoSel = f.cartao_id || cartoes?.find((c) => c.ativo)?.id || 0;
  const prevista = usePrimeiraFatura(noCartao ? cartaoSel : undefined, f.data_compra);
  const primeira = f.primeira_fatura || prevista.data?.competencia || '';
  const contaPadrao = usuarios?.find((u) => u.id === f.pago_por)?.conta_padrao_id ?? 0;
  const conta = f.conta_id || contaPadrao;

  const mDespesa = useMutacao(
    (c: unknown) => (despesa ? enviar('PUT', `/despesas/${despesa.id}`)(c) : enviar('POST', '/despesas')(c)),
    despesa ? 'Despesa atualizada' : 'Despesa lançada',
  );
  const mCompra = useMutacao(enviar<{ competencia_primeira_fatura: string }>('POST', '/compras-cartao'));
  const mRec = useMutacao(enviar<{ geradas: number }>('POST', '/recorrencias'));
  const repetir = !despesa && f.repetir && f.parcelas <= 1;

  const salvar = (e: FormEvent) => {
    e.preventDefault();
    const natureza = { natureza: f.natureza, beneficiario_usuario_id: f.natureza === 'individual' ? f.beneficiario : null };
    if (repetir) {
      // Vira um modelo de recorrência; o lançamento deste mês é gerado a partir dele.
      const data = noCartao ? f.data_compra : f.data_vencimento;
      mRec.mutate(
        {
          alvo: noCartao ? 'compra_cartao' : 'despesa', descricao: f.descricao, valor_centavos: f.valor, frequencia: 'mensal',
          dia: Number(data.slice(8, 10)), data_inicio: data, categoria_id: f.categoria_id, usuario_id: f.pago_por, ...natureza,
          tipo_despesa: f.tipo_despesa, forma_pagamento: noCartao ? '' : f.forma, conta_id: noCartao ? null : f.conta_id || null,
          cartao_id: noCartao ? cartaoSel : null,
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
    if (noCartao) {
      mCompra.mutate(
        {
          cartao_id: cartaoSel, descricao: f.descricao, valor_total_centavos: f.valor, num_parcelas: f.parcelas,
          data_compra: f.data_compra, competencia_primeira_fatura: primeira, categoria_id: f.categoria_id,
          pago_por_usuario_id: f.pago_por, ...natureza,
        },
        {
          onSuccess: (r) => {
            toast.success(`Compra lançada na fatura de ${formatarCompetencia(r.competencia_primeira_fatura)}`);
            aoConcluir();
          },
        },
      );
      return;
    }
    mDespesa.mutate(
      {
        descricao: f.descricao, valor_centavos: f.valor, categoria_id: f.categoria_id, tipo_despesa: f.tipo_despesa,
        pago_por_usuario_id: f.pago_por, ...natureza, data_vencimento: f.data_vencimento, forma_pagamento: f.forma,
        status: f.paga && f.parcelas <= 1 ? 'paga' : 'pendente', data_pagamento: f.paga ? f.data_pagamento : '',
        conta_id: f.paga || f.conta_id ? conta || null : null, num_parcelas: f.parcelas, competencia: despesa?.competencia,
      },
      { onSuccess: aoConcluir },
    );
  };

  const valorParcela = f.parcelas > 1 && f.valor > 0 ? Math.floor(f.valor / f.parcelas) : 0;

  return (
    <form className="space-y-4" onSubmit={salvar}>
      <Campo rotulo="Descrição">
        <Entrada value={f.descricao} onChange={(e) => set('descricao', e.target.value)} placeholder="Ex.: Mercado, conta de luz" />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo={f.parcelas > 1 ? 'Valor total' : 'Valor'}>
          <EntradaValor valor={f.valor} aoMudar={(v) => set('valor', v)} />
        </Campo>
        <Campo rotulo="Forma de pagamento">
          <Selecao value={f.forma} disabled={!!despesa} onChange={(e) => set('forma', e.target.value)}>
            {!despesa && <option value="cartao_credito">Cartão de crédito</option>}
            {formas.map(([v, r]) => (
              <option key={v} value={v}>{r}</option>
            ))}
          </Selecao>
        </Campo>
      </div>
      <Campo rotulo="Categoria">
        <SeletorCategoria valor={f.categoria_id} aoMudar={(v) => set('categoria_id', v)} />
      </Campo>

      {noCartao ? (
        <div className="space-y-4 rounded-xl border border-slate-200 p-3 dark:border-slate-800">
          <p className="flex items-center gap-2 text-sm font-medium">
            <CreditCard className="h-4 w-4" /> Compra no cartão
          </p>
          {!cartoes?.length ? (
            <p className="text-sm text-slate-500">Cadastre um cartão primeiro, em Cartões.</p>
          ) : (
            <>
              <Campo rotulo="Cartão">
                <Selecao value={cartaoSel} onChange={(e) => setF((x) => ({ ...x, cartao_id: Number(e.target.value), primeira_fatura: '' }))}>
                  {cartoes.filter((c) => c.ativo).map((c) => (
                    <option key={c.id} value={c.id}>{c.nome}{c.final_numero ? ` ••${c.final_numero}` : ''}</option>
                  ))}
                </Selecao>
              </Campo>
              <div className="grid grid-cols-2 gap-3">
                <Campo rotulo="Data da compra">
                  <Entrada type="date" value={f.data_compra} onChange={(e) => setF((x) => ({ ...x, data_compra: e.target.value, primeira_fatura: '' }))} />
                </Campo>
                <Campo rotulo="Parcelas">
                  <Selecao value={f.parcelas} onChange={(e) => set('parcelas', Number(e.target.value))}>
                    {Array.from({ length: 24 }, (_, i) => i + 1).map((n) => (
                      <option key={n} value={n}>{n === 1 ? 'À vista' : `${n}x`}</option>
                    ))}
                  </Selecao>
                </Campo>
              </div>
              {primeira && (
                <Campo
                  rotulo="Primeira fatura"
                  dica={
                    f.parcelas > 1 && f.valor > 0
                      ? `${f.parcelas}x de ${formatBRL(valorParcela)}${f.valor % f.parcelas ? ` (1ª: ${formatBRL(valorParcela + (f.valor - valorParcela * f.parcelas))})` : ''}, até ${formatarCompetencia(somarMeses(primeira, f.parcelas - 1))}`
                      : prevista.data ? `Fecha em ${formatarData(prevista.data.data_fechamento)}, vence em ${formatarData(prevista.data.data_vencimento)}` : undefined
                  }
                >
                  <Selecao value={primeira} onChange={(e) => set('primeira_fatura', e.target.value)}>
                    {[-1, 0, 1, 2].map((n) => {
                      const c = somarMeses(prevista.data?.competencia ?? primeira, n);
                      return (
                        <option key={c} value={c} className="first-letter:uppercase">
                          {formatarCompetenciaLonga(c)}{n === 0 ? ' (calculada)' : ''}
                        </option>
                      );
                    })}
                  </Selecao>
                </Campo>
              )}
            </>
          )}
        </div>
      ) : (
        <>
          <Campo rotulo="Tipo">
            <Alternador opcoes={[['fixa', 'Fixa'], ['variavel', 'Variável'], ['eventual', 'Eventual']]} valor={f.tipo_despesa} aoMudar={(v) => set('tipo_despesa', v)} />
          </Campo>
          <div className="grid grid-cols-2 gap-3">
            <Campo rotulo={f.parcelas > 1 ? '1º vencimento' : 'Vencimento'}>
              <Entrada type="date" value={f.data_vencimento} onChange={(e) => set('data_vencimento', e.target.value)} />
            </Campo>
            {!despesa && (
              <Campo rotulo="Parcelas (carnê)">
                <Selecao value={f.parcelas} onChange={(e) => set('parcelas', Number(e.target.value))}>
                  {Array.from({ length: 24 }, (_, i) => i + 1).map((n) => (
                    <option key={n} value={n}>{n === 1 ? 'Única' : `${n}x`}</option>
                  ))}
                </Selecao>
              </Campo>
            )}
          </div>
          {f.parcelas <= 1 && !repetir && (
            <>
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" className="h-4 w-4 accent-teal-600" checked={f.paga} onChange={(e) => set('paga', e.target.checked)} />
                Já foi paga
              </label>
              {f.paga && (
                <div className="grid grid-cols-2 gap-3">
                  <Campo rotulo="Paga em">
                    <Entrada type="date" value={f.data_pagamento} onChange={(e) => set('data_pagamento', e.target.value)} />
                  </Campo>
                  <Campo rotulo="Conta">
                    <SeletorConta valor={conta} aoMudar={(v) => set('conta_id', v)} contas={contas} />
                  </Campo>
                </div>
              )}
            </>
          )}
          {f.parcelas > 1 && f.valor > 0 && (
            <Selo cor="azul">{f.parcelas} parcelas de {formatBRL(valorParcela)}, todas pendentes</Selo>
          )}
        </>
      )}

      {!despesa && f.parcelas <= 1 && (
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" className="mt-0.5 h-4 w-4 accent-teal-600" checked={f.repetir} onChange={(e) => set('repetir', e.target.checked)} />
          <span>
            Repetir todo mês
            {f.repetir && (
              <span className="block text-xs text-slate-500">
                Todo dia {Number((noCartao ? f.data_compra : f.data_vencimento).slice(8, 10))}. Os lançamentos entram como pendentes; ajuste em Recorrências.
              </span>
            )}
          </span>
        </label>
      )}
      <Campo rotulo="Quem paga">
        <Alternador
          opcoes={(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])}
          valor={String(f.pago_por)}
          aoMudar={(v) => setF((x) => ({ ...x, pago_por: Number(v), conta_id: 0 }))}
        />
      </Campo>
      <Campo rotulo="Natureza">
        <CampoNatureza natureza={f.natureza} beneficiario={f.beneficiario} aoMudar={(n, b) => setF((x) => ({ ...x, natureza: n, beneficiario: b }))} />
      </Campo>
      <Botao className="w-full" disabled={mDespesa.isPending || mCompra.isPending || mRec.isPending || (noCartao && !cartaoSel)}>
        {despesa ? 'Salvar' : repetir ? 'Criar recorrência' : noCartao ? 'Lançar compra' : 'Lançar despesa'}
      </Botao>
    </form>
  );
}
