import { useState, type FormEvent } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft, ChevronRight, MoreHorizontal, Pencil, Plus, Repeat, RotateCcw, Trash2, Upload, Wallet } from 'lucide-react';
import { enviar, useCartao, useCartoes, useContas, useEu, useFatura, useMutacao, useUsuarios } from '@/api/hooks';
import type { Cartao as TCartao, ParcelaFatura } from '@/api/tipos';
import { Avatar, useNomeUsuario } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selo, SeloStatus, Valor, Vazio } from '@/componentes/ui';
import { formatarCompetencia, formatarCompetenciaLonga, formatarData, hojeLocal, somarMeses } from '@/lib/datas';
import { cn } from '@/lib/cn';
import { Menu, SeletorCategoria, SeletorConta, CampoNatureza } from './Despesas';

function BarraLimite({ c }: { c: TCartao }) {
  const pct = c.limite_centavos > 0 ? Math.min(100, (c.comprometido_centavos / c.limite_centavos) * 100) : 0;
  return (
    <div className="h-2 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
      <div className={cn('h-full rounded-full', pct > 90 ? 'bg-rose-500' : 'bg-teal-600')} style={{ width: `${pct}%` }} />
    </div>
  );
}

// ---------- lista ----------

export default function Cartoes() {
  const { data, isLoading } = useCartoes();
  const [form, setForm] = useState<TCartao | 'novo' | null>(null);
  return (
    <>
      <Cabecalho titulo="Cartões">
        <Botao onClick={() => setForm('novo')}>
          <Plus className="h-4 w-4" /> Novo cartão
        </Botao>
      </Cabecalho>
      {isLoading ? (
        <Carregando />
      ) : !data?.length ? (
        <Cartao>
          <Vazio>Nenhum cartão cadastrado.</Vazio>
        </Cartao>
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          {data.map((c) => (
            <Link key={c.id} to={`/cartoes/${c.id}`}>
              <Cartao className="space-y-3 transition-shadow hover:shadow-md">
                <div className="flex items-start justify-between">
                  <div className="flex items-center gap-3">
                    <span className="h-8 w-12 rounded-md" style={{ background: c.cor }} />
                    <div>
                      <p className="font-medium">{c.nome}</p>
                      <p className="text-xs text-slate-500">
                        {c.instituicao}{c.final_numero && ` ••${c.final_numero}`} · fecha dia {c.dia_fechamento}, vence dia {c.dia_vencimento}
                      </p>
                    </div>
                  </div>
                  <Avatar id={c.titular_usuario_id} />
                </div>
                <div className="flex items-end justify-between">
                  <div>
                    <p className="text-xs first-letter:uppercase text-slate-500">Fatura de {formatarCompetenciaLonga(c.fatura_atual.competencia)}</p>
                    <Valor centavos={c.fatura_atual.total_centavos} className="text-xl font-semibold" />
                  </div>
                  <SeloStatus status={c.fatura_atual.status} />
                </div>
                <BarraLimite c={c} />
                <p className="flex justify-between text-xs text-slate-500">
                  <span>Disponível <Valor centavos={c.limite_disponivel_centavos} className={c.limite_disponivel_centavos < 0 ? 'text-rose-600' : ''} /></span>
                  <span>Limite <Valor centavos={c.limite_centavos} /></span>
                </p>
              </Cartao>
            </Link>
          ))}
        </div>
      )}
      <Gaveta aberta={form !== null} aoFechar={() => setForm(null)} titulo={form === 'novo' ? 'Novo cartão' : 'Editar cartão'}>
        {form !== null && <FormCartao cartao={form === 'novo' ? undefined : form} aoConcluir={() => setForm(null)} />}
      </Gaveta>
    </>
  );
}

function FormCartao({ cartao, aoConcluir }: { cartao?: TCartao; aoConcluir: () => void }) {
  const eu = useEu();
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const [f, setF] = useState({
    nome: cartao?.nome ?? '',
    instituicao: cartao?.instituicao ?? '',
    bandeira: cartao?.bandeira ?? '',
    final_numero: cartao?.final_numero ?? '',
    titular_usuario_id: cartao?.titular_usuario_id ?? eu.data?.id ?? 0,
    limite_centavos: cartao?.limite_centavos ?? 0,
    dia_fechamento: cartao?.dia_fechamento ?? 5,
    dia_vencimento: cartao?.dia_vencimento ?? 12,
    cor: cartao?.cor ?? '#334155',
    conta_pagamento_padrao_id: cartao?.conta_pagamento_padrao_id ?? 0,
    competencia_inicio_controle: cartao?.competencia_inicio_controle ?? '',
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));
  const m = useMutacao(
    (c: unknown) => (cartao ? enviar('PUT', `/cartoes/${cartao.id}`)(c) : enviar('POST', '/cartoes')(c)),
    cartao ? 'Cartão atualizado' : 'Cartão cadastrado',
  );
  const salvar = (e: FormEvent) => {
    e.preventDefault();
    m.mutate({ ...f, conta_pagamento_padrao_id: f.conta_pagamento_padrao_id || null }, { onSuccess: aoConcluir });
  };
  const cores = ['#334155', '#7C3AED', '#0D9488', '#DC2626', '#EA580C', '#2563EB', '#DB2777', '#111827'];
  return (
    <form className="space-y-4" onSubmit={salvar}>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Nome">
          <Entrada value={f.nome} onChange={(e) => set('nome', e.target.value)} placeholder="Ex.: Nubank Wesley" />
        </Campo>
        <Campo rotulo="Instituição">
          <Entrada value={f.instituicao} onChange={(e) => set('instituicao', e.target.value)} />
        </Campo>
        <Campo rotulo="Bandeira">
          <Entrada value={f.bandeira} onChange={(e) => set('bandeira', e.target.value)} placeholder="Opcional" />
        </Campo>
        <Campo rotulo="Final" dica="Só os 4 últimos dígitos">
          <Entrada value={f.final_numero} maxLength={4} inputMode="numeric" onChange={(e) => set('final_numero', e.target.value.replace(/\D/g, ''))} />
        </Campo>
      </div>
      <Campo rotulo="Titular">
        <Alternador
          opcoes={(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])}
          valor={String(f.titular_usuario_id)}
          aoMudar={(v) => set('titular_usuario_id', Number(v))}
        />
      </Campo>
      <Campo rotulo="Limite">
        <EntradaValor valor={f.limite_centavos} aoMudar={(v) => set('limite_centavos', v)} />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Dia do fechamento">
          <Entrada type="number" min={1} max={31} value={f.dia_fechamento} onChange={(e) => set('dia_fechamento', Number(e.target.value))} />
        </Campo>
        <Campo rotulo="Dia do vencimento">
          <Entrada type="number" min={1} max={31} value={f.dia_vencimento} onChange={(e) => set('dia_vencimento', Number(e.target.value))} />
        </Campo>
      </div>
      <Campo rotulo="Conta que paga a fatura" dica="Opcional; pré-seleciona ao pagar">
        <SeletorConta valor={f.conta_pagamento_padrao_id} aoMudar={(v) => set('conta_pagamento_padrao_id', v)} contas={contas} />
      </Campo>
      <Campo
        rotulo="Início do controle"
        dica="Faturas anteriores contam como já pagas. Deixe em branco para usar a fatura aberta hoje."
      >
        <Entrada type="month" value={f.competencia_inicio_controle} onChange={(e) => set('competencia_inicio_controle', e.target.value)} />
      </Campo>
      <Campo rotulo="Cor">
        <div className="flex gap-2">
          {cores.map((c) => (
            <button
              type="button"
              key={c}
              onClick={() => set('cor', c)}
              className={cn('h-8 w-8 rounded-full ring-offset-2 dark:ring-offset-slate-900', f.cor === c && 'ring-2 ring-teal-500')}
              style={{ background: c }}
              aria-label={c}
            />
          ))}
        </div>
      </Campo>
      <Botao className="w-full" disabled={m.isPending}>{cartao ? 'Salvar' : 'Cadastrar cartão'}</Botao>
    </form>
  );
}

// ---------- detalhe ----------

export function CartaoDetalhe() {
  const id = Number(useParams().id);
  const { data: c, isLoading } = useCartao(id);
  const [editar, setEditar] = useState(false);
  const excluir = useMutacao(enviar('DELETE', `/cartoes/${id}`), 'Cartão excluído');
  if (isLoading || !c) return <Carregando />;
  const mes = hojeLocal().slice(0, 7);
  const futuras = c.faturas.filter((f) => f.competencia > c.fatura_atual.competencia).sort((a, b) => a.competencia.localeCompare(b.competencia));
  const anteriores = c.faturas.filter((f) => f.competencia < c.fatura_atual.competencia);
  const maxComp = Math.max(1, ...c.comprometimento_12m.map((p) => p.valor_centavos));

  return (
    <>
      <Link to="/cartoes" className="mb-3 inline-flex items-center gap-1 text-sm text-slate-500 hover:text-slate-900 dark:hover:text-slate-100">
        <ArrowLeft className="h-4 w-4" /> Cartões
      </Link>
      <Cabecalho titulo={c.nome}>
        <Link to={`/importacoes/nova?cartao=${id}`}>
          <Botao variante="secundario">
            <Upload className="h-4 w-4" /> Importar fatura
          </Botao>
        </Link>
        <Botao variante="secundario" onClick={() => setEditar(true)}>
          <Pencil className="h-4 w-4" /> Editar
        </Botao>
        <Menu
          icone={<MoreHorizontal className="h-4 w-4" />}
          itens={[{ rotulo: 'Excluir cartão', icone: Trash2, perigo: true, acao: () => confirm('Excluir este cartão?') && excluir.mutate(undefined, { onSuccess: () => history.back() }) }]}
        />
      </Cabecalho>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <Link to={`/cartoes/${id}/faturas/${c.fatura_atual.competencia}`} className="md:col-span-1">
          <Cartao className="h-full space-y-2 transition-shadow hover:shadow-md">
            <div className="flex items-center justify-between">
              <p className="text-sm first-letter:uppercase text-slate-500">Fatura atual · {formatarCompetenciaLonga(c.fatura_atual.competencia)}</p>
              <SeloStatus status={c.fatura_atual.status} />
            </div>
            <Valor centavos={c.fatura_atual.total_centavos} className="text-2xl font-semibold" />
            <p className="text-xs text-slate-500">
              Fecha {formatarData(c.fatura_atual.data_fechamento)} · vence {formatarData(c.fatura_atual.data_vencimento)}
            </p>
          </Cartao>
        </Link>
        <Cartao className="space-y-2">
          <p className="text-sm text-slate-500">Limite disponível</p>
          <Valor centavos={c.limite_disponivel_centavos} className={cn('text-2xl font-semibold', c.limite_disponivel_centavos < 0 && 'text-rose-600')} />
          <BarraLimite c={c} />
          <p className="text-xs text-slate-500">
            Comprometido <Valor centavos={c.comprometido_centavos} /> de <Valor centavos={c.limite_centavos} />
          </p>
        </Cartao>
        <Cartao>
          <p className="mb-2 text-sm text-slate-500">Comprometimento · 12 meses</p>
          <div className="flex h-20 items-end gap-1">
            {c.comprometimento_12m.map((p) => (
              <div key={p.competencia} className="flex flex-1 flex-col items-center gap-1" title={`${formatarCompetencia(p.competencia)}`}>
                <div
                  className={cn('w-full rounded-t', p.competencia === mes ? 'bg-rose-600' : 'bg-rose-600/50')}
                  style={{ height: `${Math.max(2, (p.valor_centavos / maxComp) * 64)}px` }}
                />
                <span className="text-[9px] text-slate-400">{formatarCompetencia(p.competencia).slice(0, 3)}</span>
              </div>
            ))}
          </div>
        </Cartao>
      </div>

      <div className="mt-3 grid grid-cols-1 gap-3 lg:grid-cols-2">
        <Cartao className="p-0">
          <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Faturas</h2>
          <ListaFaturas cartaoId={id} faturas={[...futuras.reverse(), ...c.faturas.filter((f) => f.competencia === c.fatura_atual.competencia), ...anteriores]} />
        </Cartao>
        <Cartao className="p-0">
          <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Parcelamentos ativos</h2>
          {c.parcelamentos_ativos.length === 0 ? (
            <Vazio>Nenhum parcelamento em andamento.</Vazio>
          ) : (
            <ul className="divide-y divide-slate-100 dark:divide-slate-800">
              {c.parcelamentos_ativos.map((p) => (
                <li key={p.compra_id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
                  <div className="min-w-0">
                    <p className="truncate font-medium">{p.descricao}</p>
                    <p className="text-xs text-slate-500">
                      {p.parcelas_restantes} de {p.num_parcelas} restantes · até {formatarCompetencia(p.ultima_competencia)}
                    </p>
                  </div>
                  <div className="text-right">
                    <Valor centavos={p.valor_restante_centavos} className="font-medium" />
                    <p className="text-xs text-slate-500">de <Valor centavos={p.valor_total_centavos} /></p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Cartao>
      </div>

      <Gaveta aberta={editar} aoFechar={() => setEditar(false)} titulo="Editar cartão">
        {editar && <FormCartao cartao={c} aoConcluir={() => setEditar(false)} />}
      </Gaveta>
    </>
  );
}

function ListaFaturas({ cartaoId, faturas }: { cartaoId: number; faturas: TCartao['fatura_atual'][] }) {
  if (!faturas.length) return <Vazio>Nenhuma fatura com lançamentos.</Vazio>;
  return (
    <ul className="divide-y divide-slate-100 dark:divide-slate-800">
      {faturas.map((f) => (
        <li key={f.competencia}>
          <Link to={`/cartoes/${cartaoId}/faturas/${f.competencia}`} className="flex items-center gap-3 px-4 py-3 text-sm hover:bg-slate-50 dark:hover:bg-slate-800/50">
            <div className="flex-1">
              <p className="font-medium first-letter:uppercase">{formatarCompetenciaLonga(f.competencia)}</p>
              <p className="text-xs text-slate-500">Vence {formatarData(f.data_vencimento)}</p>
            </div>
            <div className="text-right">
              <Valor centavos={f.total_centavos} className="font-medium" />
              <div>
                <SeloStatus status={f.status} />
              </div>
            </div>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </Link>
        </li>
      ))}
    </ul>
  );
}

// ---------- fatura ----------

export function FaturaPagina() {
  const p = useParams();
  const cartaoId = Number(p.id);
  const comp = p.competencia!;
  const { data: f, isLoading } = useFatura(cartaoId, comp);
  const { data: cartoes } = useCartoes();
  const { data: contas } = useContas();
  const nome = useNomeUsuario();
  const [pagar, setPagar] = useState(false);
  const [editar, setEditar] = useState<ParcelaFatura | null>(null);
  const [estornar, setEstornar] = useState<ParcelaFatura | null>(null);
  const excluirPg = useMutacao((id: number) => enviar('DELETE', `/pagamentos-fatura/${id}`)(), 'Pagamento removido');

  if (isLoading || !f) return <Carregando />;
  const cartao = cartoes?.find((c) => c.id === cartaoId);
  const podePagar = f.id !== null && f.status !== 'anterior_ao_controle';

  return (
    <>
      <Link to={`/cartoes/${cartaoId}`} className="mb-3 inline-flex items-center gap-1 text-sm text-slate-500 hover:text-slate-900 dark:hover:text-slate-100">
        <ArrowLeft className="h-4 w-4" /> {f.cartao_nome}
      </Link>
      <Cabecalho titulo={`Fatura de ${formatarCompetenciaLonga(comp)}`}>
        <Link to={`/cartoes/${cartaoId}/faturas/${somarMeses(comp, -1)}`}><Botao variante="secundario">‹ {formatarCompetencia(somarMeses(comp, -1))}</Botao></Link>
        <Link to={`/cartoes/${cartaoId}/faturas/${somarMeses(comp, 1)}`}><Botao variante="secundario">{formatarCompetencia(somarMeses(comp, 1))} ›</Botao></Link>
        {podePagar && (
          <Botao onClick={() => setPagar(true)}>
            <Wallet className="h-4 w-4" /> Pagar fatura
          </Botao>
        )}
      </Cabecalho>

      <div className="mb-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Cartao>
          <p className="text-sm text-slate-500">Total</p>
          <Valor centavos={f.total_centavos} className="text-xl font-semibold" />
          <div className="mt-1"><SeloStatus status={f.status} /></div>
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Pago</p>
          <Valor centavos={f.pago_centavos} className="text-xl font-semibold text-emerald-600" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">{f.credito_centavos > 0 ? 'Crédito' : 'Saldo devedor'}</p>
          <Valor centavos={f.credito_centavos > 0 ? f.credito_centavos : f.saldo_devedor_centavos} className="text-xl font-semibold" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Datas</p>
          <p className="text-sm">Fecha {formatarData(f.data_fechamento)}</p>
          <p className="text-sm">Vence {formatarData(f.data_vencimento)}</p>
        </Cartao>
      </div>

      <Cartao className="p-0">
        <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Lançamentos</h2>
        {f.parcelas.length === 0 ? (
          <Vazio>Nenhum lançamento nesta fatura.</Vazio>
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {f.parcelas.map((p) => (
              <li key={p.id} className="flex items-center gap-3 px-4 py-3">
                <Avatar id={p.pago_por_usuario_id} />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">
                    {p.descricao}
                    {p.num_parcelas > 1 && <span className="ml-1 text-xs font-normal text-slate-500">{p.numero}/{p.num_parcelas}</span>}
                  </p>
                  <p className="truncate text-xs text-slate-500">
                    {formatarData(p.data_compra)} · {p.categoria_nome}
                    {p.natureza === 'individual' && <> · para {nome(p.beneficiario_usuario_id)}</>}
                    {p.tipo !== 'compra' && <> · <Selo cor={p.tipo === 'estorno' ? 'verde' : 'ambar'}>{p.tipo}</Selo></>}
                    {p.estornada && <> · <Selo>estornada</Selo></>}
                    {p.recorrente && <Repeat className="ml-1.5 inline h-3.5 w-3.5 text-slate-400" aria-label="Recorrente" />}
                  </p>
                </div>
                <Valor centavos={p.valor_centavos} className={cn('text-sm font-medium', p.valor_centavos < 0 && 'text-emerald-600')} />
                <AcoesParcela p={p} editar={() => setEditar(p)} estornar={() => setEstornar(p)} />
              </li>
            ))}
          </ul>
        )}
      </Cartao>

      {f.pagamentos.length > 0 && (
        <Cartao className="mt-3 p-0">
          <h2 className="px-4 pb-2 pt-4 text-sm font-medium">Pagamentos</h2>
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {f.pagamentos.map((pg) => (
              <li key={pg.id} className="flex items-center gap-3 px-4 py-3 text-sm">
                <Avatar id={pg.pago_por_usuario_id} />
                <div className="flex-1">
                  <p>{formatarData(pg.data_pagamento)}</p>
                  <p className="text-xs text-slate-500">{contas?.find((c) => c.id === pg.conta_id)?.nome}</p>
                </div>
                <Valor centavos={pg.valor_centavos} className="font-medium text-emerald-600" />
                <button className="rounded-md p-2 text-slate-400 hover:bg-slate-100 hover:text-rose-600 dark:hover:bg-slate-800" onClick={() => confirm('Remover este pagamento?') && excluirPg.mutate(pg.id)} aria-label="Remover">
                  <Trash2 className="h-4 w-4" />
                </button>
              </li>
            ))}
          </ul>
        </Cartao>
      )}

      <Gaveta aberta={pagar} aoFechar={() => setPagar(false)} titulo="Pagar fatura">
        {pagar && f.id !== null && (
          <FormPagarFatura faturaId={f.id} sugerido={f.saldo_devedor_centavos} contaPadrao={cartao?.conta_pagamento_padrao_id ?? 0} aoConcluir={() => setPagar(false)} />
        )}
      </Gaveta>
      <Gaveta aberta={editar !== null} aoFechar={() => setEditar(null)} titulo="Editar compra">
        {editar && <FormEditarCompra p={editar} aoConcluir={() => setEditar(null)} />}
      </Gaveta>
      <Gaveta aberta={estornar !== null} aoFechar={() => setEstornar(null)} titulo="Estornar compra">
        {estornar && <FormEstorno p={estornar} aoConcluir={() => setEstornar(null)} />}
      </Gaveta>
    </>
  );
}

function AcoesParcela({ p, editar, estornar }: { p: ParcelaFatura; editar: () => void; estornar: () => void }) {
  const excluir = useMutacao(enviar<{ parcelas_removidas: number }>('DELETE', `/compras-cartao/${p.compra_id}`), 'Compra excluída');
  return (
    <Menu
      icone={<MoreHorizontal className="h-4 w-4" />}
      itens={[
        { rotulo: 'Editar', icone: Pencil, acao: editar },
        p.tipo === 'compra' && !p.estornada && { rotulo: 'Estornar (devolução)', icone: RotateCcw, acao: estornar },
        {
          rotulo: 'Excluir (lançamento errado)',
          icone: Trash2,
          perigo: true,
          acao: () =>
            confirm(p.num_parcelas > 1 ? `Excluir a compra inteira? ${p.num_parcelas} parcelas serão removidas.` : `Excluir "${p.descricao}"?`) &&
            excluir.mutate(undefined),
        },
      ]}
    />
  );
}

function FormPagarFatura({ faturaId, sugerido, contaPadrao, aoConcluir }: { faturaId: number; sugerido: number; contaPadrao: number; aoConcluir: () => void }) {
  const eu = useEu();
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const [valor, setValor] = useState(sugerido);
  const [data, setData] = useState(hojeLocal());
  const [pagoPor, setPagoPor] = useState(eu.data?.id ?? 0);
  const [conta, setConta] = useState(0);
  const c = conta || contaPadrao || usuarios?.find((u) => u.id === pagoPor)?.conta_padrao_id || 0;
  const m = useMutacao(enviar<{ avisos: string[] }>('POST', '/pagamentos-fatura'), 'Pagamento registrado');
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ fatura_id: faturaId, valor_centavos: valor, data_pagamento: data, conta_id: c, pago_por_usuario_id: pagoPor }, { onSuccess: aoConcluir });
      }}
    >
      <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        Pagar a fatura tira o dinheiro da conta, mas não conta como despesa: os gastos já entraram pelas compras.
      </p>
      <Campo rotulo="Valor" dica={valor > sugerido && sugerido > 0 ? 'Valor acima do saldo devedor: o excedente vira crédito.' : undefined}>
        <EntradaValor valor={valor} aoMudar={setValor} />
      </Campo>
      <Campo rotulo="Data do pagamento">
        <Entrada type="date" value={data} onChange={(e) => setData(e.target.value)} />
      </Campo>
      <Campo rotulo="Quem pagou">
        <Alternador opcoes={(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])} valor={String(pagoPor)} aoMudar={(v) => setPagoPor(Number(v))} />
      </Campo>
      <Campo rotulo="Conta">
        <SeletorConta valor={c} aoMudar={setConta} contas={contas} />
      </Campo>
      <Botao className="w-full" disabled={m.isPending || !c || valor <= 0}>Confirmar pagamento</Botao>
    </form>
  );
}

function FormEditarCompra({ p, aoConcluir }: { p: ParcelaFatura; aoConcluir: () => void }) {
  const { data: usuarios } = useUsuarios();
  const [f, setF] = useState({
    descricao: p.descricao, categoria_id: p.categoria_id, pago_por_usuario_id: p.pago_por_usuario_id,
    natureza: p.natureza, beneficiario: p.beneficiario_usuario_id ?? p.pago_por_usuario_id,
  });
  const m = useMutacao(enviar('PUT', `/compras-cartao/${p.compra_id}`), 'Compra atualizada');
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate(
          { descricao: f.descricao, categoria_id: f.categoria_id, pago_por_usuario_id: f.pago_por_usuario_id, natureza: f.natureza,
            beneficiario_usuario_id: f.natureza === 'individual' ? f.beneficiario : null },
          { onSuccess: aoConcluir },
        );
      }}
    >
      <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        Valor, parcelas e data não mudam aqui. Para corrigir, exclua e lance de novo (fatura ainda aberta) ou use o estorno.
      </p>
      <Campo rotulo="Descrição">
        <Entrada value={f.descricao} onChange={(e) => setF({ ...f, descricao: e.target.value })} />
      </Campo>
      <Campo rotulo="Categoria">
        <SeletorCategoria valor={f.categoria_id} aoMudar={(v) => setF({ ...f, categoria_id: v })} />
      </Campo>
      <Campo rotulo="Quem arca">
        <Alternador opcoes={(usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string])} valor={String(f.pago_por_usuario_id)} aoMudar={(v) => setF({ ...f, pago_por_usuario_id: Number(v) })} />
      </Campo>
      <Campo rotulo="Natureza">
        <CampoNatureza natureza={f.natureza} beneficiario={f.beneficiario} aoMudar={(n, b) => setF({ ...f, natureza: n, beneficiario: b })} />
      </Campo>
      <Botao className="w-full" disabled={m.isPending}>Salvar</Botao>
    </form>
  );
}

function FormEstorno({ p, aoConcluir }: { p: ParcelaFatura; aoConcluir: () => void }) {
  const [data, setData] = useState(hojeLocal());
  const m = useMutacao(enviar<{ parcelas_canceladas: number; valor_estornado_centavos: number; competencia_estorno: string }>('POST', `/compras-cartao/${p.compra_id}/estornar`));
  const [res, setRes] = useState<{ parcelas_canceladas: number; valor_estornado_centavos: number; competencia_estorno: string } | null>(null);
  if (res) {
    return (
      <div className="space-y-4 text-sm">
        <p>Estorno registrado.</p>
        <ul className="list-disc space-y-1 pl-5">
          <li>{res.parcelas_canceladas} parcela(s) futuras canceladas.</li>
          {res.valor_estornado_centavos > 0 && (
            <li>
              Crédito de <Valor centavos={res.valor_estornado_centavos} /> na fatura de {formatarCompetenciaLonga(res.competencia_estorno)}.
            </li>
          )}
        </ul>
        <Botao className="w-full" onClick={aoConcluir}>Fechar</Botao>
      </div>
    );
  }
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate({ data }, { onSuccess: (r) => setRes(r) });
      }}
    >
      <p className="text-sm">{p.descricao}</p>
      <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        Use para devolução real. Parcelas em faturas ainda abertas na data do estorno são canceladas; o que já foi cobrado volta como crédito na fatura da data do estorno.
      </p>
      <Campo rotulo="Data do estorno">
        <Entrada type="date" value={data} onChange={(e) => setData(e.target.value)} />
      </Campo>
      <Botao className="w-full" disabled={m.isPending}>Estornar</Botao>
    </form>
  );
}
