import { useState, type FormEvent } from 'react';
import { MoreHorizontal, Pause, Pencil, Play, Plus, RefreshCw, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { enviar, useCartoes, useCategorias, useContas, useEu, useMutacao, useRecorrencias, useUsuarios } from '@/api/hooks';
import type { AlvoRecorrencia, Recorrencia } from '@/api/tipos';
import { Avatar } from '@/componentes/Layout';
import { Alternador, Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, EntradaValor, Gaveta, Selecao, Selo, Valor, Vazio } from '@/componentes/ui';
import { formatarData, formatarDataCurta, hojeLocal } from '@/lib/datas';
import { CampoNatureza, formas, Menu, SeletorCategoria, SeletorConta } from './Despesas';

const MESES = ['janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho', 'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro'];

const titulos: Record<AlvoRecorrencia, string> = { receita: 'Receitas', despesa: 'Despesas', compra_cartao: 'No cartão de crédito' };

export function descreverFrequencia(r: Pick<Recorrencia, 'frequencia' | 'dia' | 'mes'>) {
  return r.frequencia === 'mensal' ? `Todo dia ${r.dia}` : `Todo ano, ${r.dia} de ${MESES[(r.mes ?? 1) - 1]}`;
}

export default function Recorrencias() {
  const { data, isLoading } = useRecorrencias();
  const [form, setForm] = useState<Recorrencia | 'nova' | null>(null);
  const [excluir, setExcluir] = useState<Recorrencia | null>(null);
  const gerar = useMutacao(enviar<{ geradas: number }>('POST', '/recorrencias/gerar'));

  return (
    <>
      <Cabecalho titulo="Recorrências">
        <Botao
          variante="secundario"
          disabled={gerar.isPending}
          onClick={() => gerar.mutate(undefined, { onSuccess: (r) => toast.success(r.geradas ? `${r.geradas} lançamento(s) gerado(s)` : 'Tudo em dia') })}
          title="A geração também roda sozinha todo dia às 00:05"
        >
          <RefreshCw className="h-4 w-4" /> Gerar agora
        </Botao>
        <Botao onClick={() => setForm('nova')}>
          <Plus className="h-4 w-4" /> Nova recorrência
        </Botao>
      </Cabecalho>

      {isLoading || !data ? (
        <Carregando />
      ) : (
        <>
          <div className="mb-3 grid grid-cols-2 gap-3">
            <Cartao>
              <p className="text-sm text-slate-500">Renda recorrente / mês</p>
              <Valor centavos={data.renda_mensal_centavos} className="text-xl font-semibold text-emerald-600" />
            </Cartao>
            <Cartao>
              <p className="text-sm text-slate-500">Gastos recorrentes / mês</p>
              <Valor centavos={data.despesa_mensal_centavos} className="text-xl font-semibold text-rose-600" />
            </Cartao>
          </div>
          <p className="mb-4 text-xs text-slate-500">
            Os lançamentos são criados até o fim do mês que vem, como previstos ou pendentes. Anuais contam 1/12 por mês no resumo.
          </p>
          {data.itens.length === 0 ? (
            <Cartao>
              <Vazio>Nenhuma recorrência. Cadastre aluguel, salário, assinaturas…</Vazio>
            </Cartao>
          ) : (
            (['receita', 'despesa', 'compra_cartao'] as AlvoRecorrencia[]).map((alvo) => {
              const itens = data.itens.filter((r) => r.alvo === alvo);
              if (!itens.length) return null;
              return (
                <section key={alvo} className="mb-4">
                  <h2 className="mb-2 text-sm font-medium">{titulos[alvo]}</h2>
                  <Cartao className="p-0">
                    <ul className="divide-y divide-slate-100 dark:divide-slate-800">
                      {itens.map((r) => (
                        <li key={r.id} className={r.ativa && !r.encerrada ? 'flex items-center gap-3 px-4 py-3' : 'flex items-center gap-3 px-4 py-3 opacity-60'}>
                          <Avatar id={r.usuario_id} />
                          <div className="min-w-0 flex-1">
                            <p className="truncate font-medium">
                              {r.descricao} {!r.ativa && <Selo>pausada</Selo>} {r.encerrada && <Selo>encerrada</Selo>}
                            </p>
                            <p className="truncate text-xs text-slate-500">
                              {descreverFrequencia(r)} · {r.categoria_nome}
                              {r.cartao_nome && <> · {r.cartao_nome}</>}
                              {r.proxima_ocorrencia && <> · próxima {formatarDataCurta(r.proxima_ocorrencia)}</>}
                              {r.data_fim && <> · até {formatarData(r.data_fim)}</>}
                            </p>
                          </div>
                          <div className="text-right">
                            <Valor centavos={r.valor_centavos} className={alvo === 'receita' ? 'font-medium text-emerald-600' : 'font-medium text-rose-600'} />
                            {r.frequencia === 'anual' && (
                              <p className="text-xs text-slate-500">
                                <Valor centavos={r.custo_mensal_centavos} />/mês
                              </p>
                            )}
                          </div>
                          <AcoesRecorrencia r={r} editar={() => setForm(r)} excluir={() => setExcluir(r)} />
                        </li>
                      ))}
                    </ul>
                  </Cartao>
                </section>
              );
            })
          )}
        </>
      )}

      <Gaveta aberta={form !== null} aoFechar={() => setForm(null)} titulo={form === 'nova' ? 'Nova recorrência' : 'Editar recorrência'}>
        {form !== null && <FormRecorrencia r={form === 'nova' ? undefined : form} aoConcluir={() => setForm(null)} />}
      </Gaveta>
      <Gaveta aberta={excluir !== null} aoFechar={() => setExcluir(null)} titulo="Excluir recorrência">
        {excluir && <FormExcluir r={excluir} aoConcluir={() => setExcluir(null)} />}
      </Gaveta>
    </>
  );
}

function AcoesRecorrencia({ r, editar, excluir }: { r: Recorrencia; editar: () => void; excluir: () => void }) {
  const ativar = useMutacao(enviar('POST', `/recorrencias/${r.id}/ativa`), r.ativa ? 'Recorrência pausada' : 'Recorrência retomada');
  return (
    <Menu
      icone={<MoreHorizontal className="h-4 w-4" />}
      itens={[
        { rotulo: 'Editar', icone: Pencil, acao: editar },
        { rotulo: r.ativa ? 'Pausar' : 'Retomar', icone: r.ativa ? Pause : Play, acao: () => ativar.mutate({ ativa: !r.ativa }) },
        { rotulo: 'Excluir', icone: Trash2, perigo: true, acao: excluir },
      ]}
    />
  );
}

function FormExcluir({ r, aoConcluir }: { r: Recorrencia; aoConcluir: () => void }) {
  const [cancelar, setCancelar] = useState(true);
  const m = useMutacao(() => enviar('DELETE', `/recorrencias/${r.id}${cancelar ? '?cancelar_futuras=1' : ''}`)(), 'Recorrência excluída');
  return (
    <div className="space-y-4">
      <p className="text-sm">
        Excluir <strong>{r.descricao}</strong>? Os lançamentos já realizados continuam no histórico.
      </p>
      <label className="flex items-start gap-2 text-sm">
        <input type="checkbox" className="mt-0.5 h-4 w-4 accent-teal-600" checked={cancelar} onChange={(e) => setCancelar(e.target.checked)} />
        Cancelar também os lançamentos futuros ainda {r.alvo === 'receita' ? 'previstos' : 'pendentes'} (a partir de hoje)
      </label>
      <Botao variante="perigo" className="w-full" disabled={m.isPending} onClick={() => m.mutate(undefined, { onSuccess: aoConcluir })}>
        Excluir recorrência
      </Botao>
    </div>
  );
}

// ---------- formulário ----------

export function FormRecorrencia({ r, aoConcluir }: { r?: Recorrencia; aoConcluir: () => void }) {
  const eu = useEu();
  const { data: usuarios } = useUsuarios();
  const { data: contas } = useContas();
  const { data: cartoes } = useCartoes();
  const { data: catsReceita } = useCategorias('receita');
  const hoje = hojeLocal();
  const [f, setF] = useState({
    alvo: r?.alvo ?? ('despesa' as AlvoRecorrencia),
    descricao: r?.descricao ?? '',
    valor: r?.valor_centavos ?? 0,
    bruto: r?.valor_bruto_centavos ?? 0,
    frequencia: r?.frequencia ?? ('mensal' as 'mensal' | 'anual'),
    dia: r?.dia ?? Number(hoje.slice(8, 10)),
    mes: r?.mes ?? Number(hoje.slice(5, 7)),
    data_inicio: r?.data_inicio ?? hoje,
    data_fim: r?.data_fim ?? '',
    categoria_id: r?.categoria_id ?? 0,
    usuario_id: r?.usuario_id ?? eu.data?.id ?? 0,
    natureza: r?.natureza ?? ('compartilhada' as 'individual' | 'compartilhada'),
    beneficiario: r?.beneficiario_usuario_id ?? eu.data?.id ?? 0,
    tipo_renda: r?.tipo_renda ?? ('fixa' as 'fixa' | 'variavel'),
    tipo_despesa: r?.tipo_despesa ?? ('fixa' as 'fixa' | 'variavel' | 'eventual'),
    forma: r?.forma_pagamento ?? 'boleto',
    conta_id: r?.conta_id ?? 0,
    cartao_id: r?.cartao_id ?? 0,
    origem: r?.origem ?? '',
    aplicar: true,
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));
  const cartaoSel = f.cartao_id || cartoes?.find((c) => c.ativo)?.id || 0;

  const m = useMutacao((c: unknown) =>
    r ? enviar<{ geradas: number }>('PUT', `/recorrencias/${r.id}`)(c) : enviar<{ geradas: number }>('POST', '/recorrencias')(c),
  );

  const salvar = (e: FormEvent) => {
    e.preventDefault();
    m.mutate(
      {
        alvo: f.alvo, descricao: f.descricao, valor_centavos: f.valor, valor_bruto_centavos: f.alvo === 'receita' ? f.bruto : 0,
        frequencia: f.frequencia, dia: f.dia, mes: f.frequencia === 'anual' ? f.mes : 0, data_inicio: f.data_inicio, data_fim: f.data_fim,
        categoria_id: f.categoria_id, usuario_id: f.usuario_id, natureza: f.natureza,
        beneficiario_usuario_id: f.natureza === 'individual' ? f.beneficiario : null, tipo_renda: f.tipo_renda,
        tipo_despesa: f.tipo_despesa, forma_pagamento: f.forma, conta_id: f.conta_id || null,
        cartao_id: f.alvo === 'compra_cartao' ? cartaoSel : null, origem: f.origem, ativa: r?.ativa ?? true, aplicar_futuras: f.aplicar,
      },
      {
        onSuccess: (res) => {
          toast.success((r ? 'Recorrência atualizada' : 'Recorrência criada') + (res.geradas ? ` · ${res.geradas} lançamento(s) gerado(s)` : ''));
          aoConcluir();
        },
      },
    );
  };

  const pessoas = (usuarios ?? []).map((u) => [String(u.id), u.nome] as [string, string]);

  return (
    <form className="space-y-4" onSubmit={salvar}>
      {!r && (
        <Campo rotulo="Tipo">
          <Alternador
            opcoes={[['despesa', 'Despesa'], ['compra_cartao', 'Cartão'], ['receita', 'Receita']]}
            valor={f.alvo}
            aoMudar={(v) => setF((x) => ({ ...x, alvo: v, categoria_id: 0 }))}
          />
        </Campo>
      )}
      <Campo rotulo="Descrição">
        <Entrada value={f.descricao} onChange={(e) => set('descricao', e.target.value)} placeholder="Ex.: Aluguel, salário, streaming" />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo={f.alvo === 'receita' ? 'Valor líquido' : 'Valor'}>
          <EntradaValor valor={f.valor} aoMudar={(v) => set('valor', v)} />
        </Campo>
        {f.alvo === 'receita' && (
          <Campo rotulo="Valor bruto" dica="Opcional">
            <EntradaValor valor={f.bruto} aoMudar={(v) => set('bruto', v)} />
          </Campo>
        )}
      </div>

      <Campo rotulo="Repete">
        <Alternador opcoes={[['mensal', 'Todo mês'], ['anual', 'Todo ano']]} valor={f.frequencia} aoMudar={(v) => set('frequencia', v)} />
      </Campo>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Dia" dica={f.dia > 28 ? 'Em meses mais curtos, vai para o último dia.' : undefined}>
          <Entrada type="number" min={1} max={31} value={f.dia} onChange={(e) => set('dia', Number(e.target.value))} />
        </Campo>
        {f.frequencia === 'anual' && (
          <Campo rotulo="Mês">
            <Selecao value={f.mes} onChange={(e) => set('mes', Number(e.target.value))}>
              {MESES.map((m, i) => (
                <option key={m} value={i + 1}>{m}</option>
              ))}
            </Selecao>
          </Campo>
        )}
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Campo rotulo="Começa em">
          <Entrada type="date" value={f.data_inicio} onChange={(e) => set('data_inicio', e.target.value)} />
        </Campo>
        <Campo rotulo="Termina em" dica="Opcional">
          <Entrada type="date" value={f.data_fim} onChange={(e) => set('data_fim', e.target.value)} />
        </Campo>
      </div>
      {!r && f.data_inicio < hoje.slice(0, 8) + '01' && (
        <p className="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950/50 dark:text-amber-300">
          O início é de um mês passado: as ocorrências desde lá também serão lançadas, como {f.alvo === 'receita' ? 'previstas' : 'pendentes'}.
        </p>
      )}

      <Campo rotulo={f.alvo === 'receita' ? 'Responsável' : 'Quem paga'}>
        <Alternador opcoes={pessoas} valor={String(f.usuario_id)} aoMudar={(v) => setF((x) => ({ ...x, usuario_id: Number(v), categoria_id: x.alvo === 'receita' ? 0 : x.categoria_id }))} />
      </Campo>
      <Campo rotulo="Categoria">
        {f.alvo === 'receita' ? (
          <Selecao value={f.categoria_id} onChange={(e) => set('categoria_id', Number(e.target.value))}>
            <option value={0}>Escolha…</option>
            {catsReceita?.filter((c) => c.ativa && (c.usuario_id === null || c.usuario_id === f.usuario_id)).map((c) => (
              <option key={c.id} value={c.id}>{c.nome}</option>
            ))}
          </Selecao>
        ) : (
          <SeletorCategoria valor={f.categoria_id} aoMudar={(v) => set('categoria_id', v)} />
        )}
      </Campo>

      {f.alvo === 'receita' && (
        <>
          <Campo rotulo="Tipo de renda">
            <Alternador opcoes={[['fixa', 'Fixa'], ['variavel', 'Variável']]} valor={f.tipo_renda} aoMudar={(v) => set('tipo_renda', v)} />
          </Campo>
          <Campo rotulo="Conta de recebimento" dica="Opcional; pré-seleciona ao receber">
            <SeletorConta valor={f.conta_id} aoMudar={(v) => set('conta_id', v)} contas={contas} />
          </Campo>
          <Campo rotulo="Origem" dica="Opcional">
            <Entrada value={f.origem} onChange={(e) => set('origem', e.target.value)} />
          </Campo>
        </>
      )}
      {f.alvo === 'despesa' && (
        <>
          <Campo rotulo="Tipo">
            <Alternador opcoes={[['fixa', 'Fixa'], ['variavel', 'Variável'], ['eventual', 'Eventual']]} valor={f.tipo_despesa} aoMudar={(v) => set('tipo_despesa', v)} />
          </Campo>
          <div className="grid grid-cols-2 gap-3">
            <Campo rotulo="Forma de pagamento">
              <Selecao value={f.forma} onChange={(e) => set('forma', e.target.value)}>
                {formas.map(([v, r]) => (
                  <option key={v} value={v}>{r}</option>
                ))}
              </Selecao>
            </Campo>
            <Campo rotulo="Conta" dica="Opcional">
              <SeletorConta valor={f.conta_id} aoMudar={(v) => set('conta_id', v)} contas={contas} />
            </Campo>
          </div>
        </>
      )}
      {f.alvo === 'compra_cartao' && (
        <Campo rotulo="Cartão">
          {!cartoes?.length ? (
            <p className="text-sm text-slate-500">Cadastre um cartão primeiro.</p>
          ) : (
            <Selecao value={cartaoSel} onChange={(e) => set('cartao_id', Number(e.target.value))}>
              {cartoes.filter((c) => c.ativo).map((c) => (
                <option key={c.id} value={c.id}>{c.nome}</option>
              ))}
            </Selecao>
          )}
        </Campo>
      )}
      {f.alvo !== 'receita' && (
        <Campo rotulo="Natureza">
          <CampoNatureza natureza={f.natureza} beneficiario={f.beneficiario} aoMudar={(n, b) => setF((x) => ({ ...x, natureza: n, beneficiario: b }))} />
        </Campo>
      )}

      {r && (
        <label className="flex items-start gap-2 rounded-lg bg-slate-50 p-3 text-sm dark:bg-slate-800">
          <input type="checkbox" className="mt-0.5 h-4 w-4 accent-teal-600" checked={f.aplicar} onChange={(e) => set('aplicar', e.target.checked)} />
          <span>
            Aplicar aos lançamentos futuros ainda {f.alvo === 'receita' ? 'previstos' : f.alvo === 'despesa' ? 'pendentes' : 'em faturas abertas'}
            <span className="block text-xs text-slate-500">Sem marcar, a mudança vale só para o que ainda não foi gerado.</span>
          </span>
        </label>
      )}
      <Botao className="w-full" disabled={m.isPending || (f.alvo === 'compra_cartao' && !cartaoSel)}>
        {r ? 'Salvar' : 'Criar recorrência'}
      </Botao>
    </form>
  );
}
