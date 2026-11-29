import { useEffect, useMemo, useState } from 'react';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { AlertTriangle, ArrowLeftRight, CheckCircle2, FileUp, Plus, Repeat, Trash2, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { enviarArquivo, FalhaAPI, mensagemErro } from '@/api/cliente';
import { enviar, useCartoes, useCategorias, useImportacao, useImportacoes, useLayoutCartao, useMutacao, useRegras, useUsuarios } from '@/api/hooks';
import type { ErroLinha, ImportacaoDetalhe, LayoutCSV, PreviaArquivo, TransacaoImportada } from '@/api/tipos';
import { useNomeUsuario } from '@/componentes/Layout';
import { Botao, Cabecalho, Campo, Carregando, Cartao, Entrada, Selecao, Selo, Valor, Vazio } from '@/componentes/ui';
import { formatarCompetencia, formatarCompetenciaLonga, formatarData, hojeLocal, somarMeses } from '@/lib/datas';
import { cn } from '@/lib/cn';
import { Menu, SeletorCategoria } from './Despesas';
import { useQueryClient } from '@tanstack/react-query';

const nomeStatus = { em_revisao: ['ambar', 'Em revisão'], confirmada: ['verde', 'Confirmada'], descartada: ['cinza', 'Descartada'] } as const;

// ---------- histórico e regras ----------

export default function Importacoes() {
  const { data, isLoading } = useImportacoes();
  return (
    <>
      <Cabecalho titulo="Importar faturas">
        <Link to="/importacoes/nova">
          <Botao>
            <Upload className="h-4 w-4" /> Importar arquivo
          </Botao>
        </Link>
      </Cabecalho>
      <Cartao className="p-0">
        {isLoading ? (
          <Carregando />
        ) : !data?.length ? (
          <Vazio>Nenhuma importação ainda. Exporte a fatura do app do banco (CSV ou OFX) e envie aqui.</Vazio>
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {data.map((i) => (
              <li key={i.id}>
                <Link to={`/importacoes/${i.id}`} className="flex items-center gap-3 px-4 py-3 hover:bg-slate-50 dark:hover:bg-slate-800/50">
                  <FileUp className="h-5 w-5 shrink-0 text-slate-400" />
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">
                      {i.cartao_nome} · fatura de {formatarCompetencia(i.competencia_fatura)}
                    </p>
                    <p className="truncate text-xs text-slate-500">
                      {i.nome_arquivo} · {i.total_linhas} linhas · {i.total_novas} novas · {i.total_conciliadas} já lançadas · {i.total_ignoradas} ignoradas
                    </p>
                  </div>
                  <Selo cor={nomeStatus[i.status][0]}>{nomeStatus[i.status][1]}</Selo>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </Cartao>
      <Regras />
    </>
  );
}

function Regras() {
  const { data } = useRegras();
  const [padrao, setPadrao] = useState('');
  const [cat, setCat] = useState(0);
  const criar = useMutacao(enviar('POST', '/regras-categorizacao'), 'Regra salva');
  const excluir = useMutacao((id: number) => enviar('DELETE', `/regras-categorizacao/${id}`)(), 'Regra removida');
  return (
    <>
      <h2 className="mb-1 mt-6 text-sm font-medium">Regras de categorização</h2>
      <p className="mb-2 text-xs text-slate-500">
        Quando a descrição contém o texto, a categoria é sugerida na importação. As regras "aprendidas" surgem quando vocês corrigem uma categoria ao confirmar.
      </p>
      <Cartao className="p-0">
        <form
          className="flex flex-wrap items-end gap-2 border-b border-slate-100 p-3 dark:border-slate-800"
          onSubmit={(e) => {
            e.preventDefault();
            criar.mutate({ padrao, categoria_id: cat }, { onSuccess: () => setPadrao('') });
          }}
        >
          <Campo rotulo="Quando contém" className="min-w-40 flex-1">
            <Entrada value={padrao} onChange={(e) => setPadrao(e.target.value)} placeholder="Ex.: UBER, DROGASIL" />
          </Campo>
          <Campo rotulo="Categoria" className="min-w-40 flex-1">
            <SeletorCategoria valor={cat} aoMudar={setCat} />
          </Campo>
          <Botao disabled={criar.isPending || padrao.trim().length < 3 || !cat}>
            <Plus className="h-4 w-4" /> Adicionar
          </Botao>
        </form>
        {!data?.length ? (
          <Vazio>Nenhuma regra ainda.</Vazio>
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {data.map((r) => (
              <li key={r.id} className="flex items-center gap-3 px-4 py-2 text-sm">
                <span className="min-w-0 flex-1 truncate font-mono text-xs">{r.padrao}</span>
                <span className="text-slate-600 dark:text-slate-300">{r.categoria_nome}</span>
                <Selo cor={r.origem === 'usuario' ? 'azul' : 'cinza'}>{r.origem === 'usuario' ? 'manual' : `aprendida · ${r.vezes_aplicada}×`}</Selo>
                <button className="rounded-md p-1.5 text-slate-400 hover:text-rose-600" onClick={() => excluir.mutate(r.id)} aria-label="Remover regra">
                  <Trash2 className="h-4 w-4" />
                </button>
              </li>
            ))}
          </ul>
        )}
      </Cartao>
    </>
  );
}

// ---------- envio ----------

function separar(linha: string, d: LayoutCSV['delimitador']) {
  const sep = d === 'tab' ? '\t' : d;
  const out: string[] = [];
  let atual = '';
  let aspas = false;
  for (const ch of linha) {
    if (ch === '"') aspas = !aspas;
    else if (ch === sep && !aspas) {
      out.push(atual);
      atual = '';
    } else atual += ch;
  }
  out.push(atual);
  return out.map((c) => c.trim());
}

export function NovaImportacao() {
  const [params] = useSearchParams();
  const nav = useNavigate();
  const qc = useQueryClient();
  const { data: cartoes } = useCartoes();
  const [cartaoId, setCartaoId] = useState(Number(params.get('cartao')) || 0);
  const cid = cartaoId || cartoes?.find((c) => c.ativo)?.id || 0;
  const { data: salvo, isFetched } = useLayoutCartao(cid);
  const [arquivo, setArquivo] = useState<File | null>(null);
  const [previa, setPrevia] = useState<PreviaArquivo | null>(null);
  const [layout, setLayout] = useState<LayoutCSV | null>(null);
  const [editar, setEditar] = useState(false);
  const [competencia, setCompetencia] = useState('');
  const [enviando, setEnviando] = useState(false);
  const [duplicada, setDuplicada] = useState<string | null>(null);

  useEffect(() => {
    setEditar(false);
  }, [cid]);

  const escolher = async (f: File | null) => {
    setArquivo(f);
    setPrevia(null);
    setDuplicada(null);
    if (!f) return;
    const fd = new FormData();
    fd.append('arquivo', f);
    try {
      const p = await enviarArquivo<PreviaArquivo>('/importacoes/previa', fd);
      setPrevia(p);
      setLayout(p.layout_sugerido);
    } catch (e) {
      toast.error(mensagemErro(e));
    }
  };

  const csv = previa?.formato === 'csv';
  const mapear = csv && (editar || (isFetched && !salvo));
  const l = mapear ? layout : salvo ?? layout;

  const enviarTudo = async () => {
    if (!arquivo || !cid) return;
    setEnviando(true);
    try {
      if (mapear && layout) await enviar('PUT', `/cartoes/${cid}/layout`)(layout);
      const fd = new FormData();
      fd.append('arquivo', arquivo);
      fd.append('cartao_id', String(cid));
      if (competencia) fd.append('competencia', competencia);
      const d = await enviarArquivo<ImportacaoDetalhe>('/importacoes', fd);
      qc.invalidateQueries({ queryKey: ['importacoes'] });
      qc.invalidateQueries({ queryKey: ['layout', cid] });
      nav(`/importacoes/${d.id}`, { state: { erros: d.linhas_com_erro } });
    } catch (e) {
      if (e instanceof FalhaAPI && e.erro.codigo === 'IMPORTACAO_DUPLICADA') setDuplicada(e.erro.campos?.importacao_id ?? '');
      else toast.error(mensagemErro(e));
    } finally {
      setEnviando(false);
    }
  };

  const hoje = hojeLocal().slice(0, 7);
  const colunas = useMemo(() => {
    if (!previa?.linhas || !l) return [];
    const ref = previa.linhas[Math.min(previa.linhas.length - 1, l.linhas_ignorar_inicio + (l.tem_cabecalho ? 1 : 0))] ?? '';
    const cab = l.tem_cabecalho ? separar(previa.linhas[l.linhas_ignorar_inicio] ?? '', l.delimitador) : [];
    return separar(ref, l.delimitador).map((v, i) => `${i + 1}. ${cab[i] ? cab[i] + ' — ' : ''}${v.slice(0, 28)}`);
  }, [previa, l]);

  return (
    <>
      <Link to="/importacoes" className="mb-3 inline-block text-sm text-slate-500 hover:text-slate-900 dark:hover:text-slate-100">← Importações</Link>
      <Cabecalho titulo="Importar fatura" />
      <div className="grid gap-3 lg:grid-cols-3">
        <Cartao className="space-y-4">
          <Campo rotulo="Cartão">
            <Selecao value={cid} onChange={(e) => setCartaoId(Number(e.target.value))}>
              {cartoes?.filter((c) => c.ativo).map((c) => (
                <option key={c.id} value={c.id}>{c.nome}</option>
              ))}
            </Selecao>
          </Campo>
          <Campo rotulo="Arquivo da fatura" dica="CSV ou OFX exportado pelo app ou site do banco, até 5 MB.">
            <input
              type="file"
              accept=".csv,.ofx,.txt,text/csv"
              onChange={(e) => escolher(e.target.files?.[0] ?? null)}
              className="block w-full text-sm file:mr-3 file:rounded-lg file:border-0 file:bg-slate-900 file:px-3 file:py-2 file:text-sm file:text-white dark:file:bg-slate-100 dark:file:text-slate-900"
            />
          </Campo>
          <Campo rotulo="Fatura" dica="Um arquivo = uma fatura. Na dúvida, deixe automático (pela data mais recente do arquivo).">
            <Selecao value={competencia} onChange={(e) => setCompetencia(e.target.value)}>
              <option value="">Automática</option>
              {[-3, -2, -1, 0, 1, 2].map((n) => {
                const c = somarMeses(hoje, n);
                return <option key={c} value={c}>{formatarCompetenciaLonga(c)}</option>;
              })}
            </Selecao>
          </Campo>
          {previa && (
            <p className="rounded-lg bg-slate-50 p-3 text-sm dark:bg-slate-800">
              {previa.formato === 'ofx' ? 'Arquivo OFX' : previa.modelo === 'nubank' ? 'CSV do Nubank reconhecido' : 'Arquivo CSV'} ·{' '}
              {previa.linhas_lidas} transações reconhecidas
              {previa.erros && previa.erros.length > 0 && <> · {previa.erros.length} linhas não lidas</>}
            </p>
          )}
          {duplicada !== null && (
            <p className="rounded-lg bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-950/50 dark:text-amber-200">
              Este arquivo já foi importado e confirmado.{' '}
              {duplicada && <Link className="font-medium underline" to={`/importacoes/${duplicada}`}>Ver a importação</Link>}
            </p>
          )}
          <Botao className="w-full" disabled={!arquivo || !previa || !cid || enviando} onClick={enviarTudo}>
            {enviando ? 'Lendo…' : 'Enviar e revisar'}
          </Botao>
        </Cartao>

        {csv && l && (
          <Cartao className="space-y-4 lg:col-span-2">
            {!mapear ? (
              <div className="flex items-center justify-between gap-3 text-sm">
                <span>Usando as colunas já configuradas para este cartão.</span>
                <Botao variante="secundario" onClick={() => { setLayout(salvo ?? previa!.layout_sugerido); setEditar(true); }}>Ajustar colunas</Botao>
              </div>
            ) : (
              <>
                <div>
                  <h2 className="text-sm font-medium">Como ler este CSV</h2>
                  <p className="text-xs text-slate-500">
                    {previa!.modelo === 'nubank'
                      ? 'Formato do Nubank reconhecido; confira e siga.'
                      : 'Sugerimos as colunas abaixo a partir do arquivo. Confira com as primeiras linhas; isso fica salvo para as próximas importações deste cartão.'}
                  </p>
                </div>
                <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
                  <Campo rotulo="Coluna da data">
                    <Selecao value={l.coluna_data} onChange={(e) => setLayout({ ...l, coluna_data: Number(e.target.value) })}>
                      {colunas.map((c, i) => <option key={i} value={i}>{c}</option>)}
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Coluna da descrição">
                    <Selecao value={l.coluna_descricao} onChange={(e) => setLayout({ ...l, coluna_descricao: Number(e.target.value) })}>
                      {colunas.map((c, i) => <option key={i} value={i}>{c}</option>)}
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Coluna do valor">
                    <Selecao value={l.coluna_valor} onChange={(e) => setLayout({ ...l, coluna_valor: Number(e.target.value) })}>
                      {colunas.map((c, i) => <option key={i} value={i}>{c}</option>)}
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Separador">
                    <Selecao value={l.delimitador} onChange={(e) => setLayout({ ...l, delimitador: e.target.value as LayoutCSV['delimitador'] })}>
                      <option value=",">Vírgula ( , )</option>
                      <option value=";">Ponto e vírgula ( ; )</option>
                      <option value="tab">Tabulação</option>
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Formato da data">
                    <Selecao value={l.formato_data} onChange={(e) => setLayout({ ...l, formato_data: e.target.value as LayoutCSV['formato_data'] })}>
                      <option value="DD/MM/AAAA">31/12/2026</option>
                      <option value="DD/MM/AA">31/12/26</option>
                      <option value="AAAA-MM-DD">2026-12-31</option>
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Centavos separados por">
                    <Selecao value={l.separador_decimal} onChange={(e) => setLayout({ ...l, separador_decimal: e.target.value as ',' | '.' })}>
                      <option value=",">vírgula (1.234,56)</option>
                      <option value=".">ponto (1234.56)</option>
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Compras aparecem">
                    <Selecao value={l.sinal_compra} onChange={(e) => setLayout({ ...l, sinal_compra: e.target.value as 'positivo' | 'negativo' })}>
                      <option value="positivo">positivas (120,00)</option>
                      <option value="negativo">negativas (−120,00)</option>
                    </Selecao>
                  </Campo>
                  <Campo rotulo="Linhas antes do cabeçalho">
                    <Entrada type="number" min={0} value={l.linhas_ignorar_inicio} onChange={(e) => setLayout({ ...l, linhas_ignorar_inicio: Number(e.target.value) })} />
                  </Campo>
                  <Campo rotulo="Acentos">
                    <Selecao value={l.codificacao} onChange={(e) => setLayout({ ...l, codificacao: e.target.value as LayoutCSV['codificacao'] })}>
                      <option value="utf-8">UTF-8</option>
                      <option value="iso-8859-1">ISO-8859-1 (Windows)</option>
                    </Selecao>
                  </Campo>
                </div>
                <label className="flex items-center gap-2 text-sm">
                  <input type="checkbox" className="h-4 w-4 accent-teal-600" checked={l.tem_cabecalho} onChange={(e) => setLayout({ ...l, tem_cabecalho: e.target.checked })} />
                  A primeira linha (depois das ignoradas) é o cabeçalho
                </label>
              </>
            )}
            <div>
              <p className="mb-1 text-xs text-slate-500">Primeiras linhas do arquivo</p>
              <div className="max-h-64 overflow-auto rounded-lg border border-slate-200 bg-slate-50 font-mono text-xs dark:border-slate-700 dark:bg-slate-950">
                {previa!.linhas?.map((ln, i) => {
                  const ignorada = i < l.linhas_ignorar_inicio;
                  const cab = l.tem_cabecalho && i === l.linhas_ignorar_inicio;
                  return (
                    <div key={i} className={cn('whitespace-pre px-2 py-0.5', ignorada && 'text-slate-400 line-through', cab && 'font-semibold text-teal-700 dark:text-teal-400')}>
                      {ln}
                    </div>
                  );
                })}
              </div>
            </div>
          </Cartao>
        )}
      </div>
    </>
  );
}

// ---------- revisão ----------

const tipos: Record<TransacaoImportada['tipo_detectado'], [string, 'cinza' | 'verde' | 'ambar' | 'azul' | 'vermelho']> = {
  compra: ['compra', 'cinza'],
  parcela: ['parcela', 'azul'],
  estorno: ['estorno', 'verde'],
  pagamento: ['pagamento', 'cinza'],
  encargo: ['encargo', 'ambar'],
  saldo_anterior: ['saldo anterior', 'cinza'],
};

type Filtro = 'todas' | 'importar' | 'conciliar' | 'ignorar';

export function RevisaoImportacao() {
  const id = Number(useParams().id);
  const nav = useNavigate();
  const erros = (useLocation().state as { erros?: ErroLinha[] } | null)?.erros ?? [];
  const { data: d, isLoading } = useImportacao(id);
  const [filtro, setFiltro] = useState<Filtro>('todas');
  const [sel, setSel] = useState<Set<number>>(new Set());
  const editar = useMutacao(enviar('PUT', `/importacoes/${id}/transacoes`));
  const trocar = useMutacao(enviar('PUT', `/importacoes/${id}/fatura`), 'Fatura trocada e linhas reanalisadas');
  const confirmar = useMutacao(enviar<ImportacaoDetalhe>('POST', `/importacoes/${id}/confirmar`));
  const descartar = useMutacao(enviar('POST', `/importacoes/${id}/descartar`), 'Importação descartada');

  if (isLoading || !d) return <Carregando />;
  const aberta = d.status === 'em_revisao';
  const linhas = d.transacoes.filter((t) => filtro === 'todas' || t.decisao === filtro);
  const aplicar = (campos: Record<string, unknown>, ids = [...sel]) => editar.mutate({ ids, ...campos }, { onSuccess: () => toast.success('Atualizado') });

  return (
    <>
      <Link to="/importacoes" className="mb-3 inline-block text-sm text-slate-500 hover:text-slate-900 dark:hover:text-slate-100">← Importações</Link>
      <Cabecalho titulo={`${d.cartao_nome} · fatura de ${formatarCompetencia(d.competencia_fatura)}`}>
        <Selo cor={nomeStatus[d.status][0]}>{nomeStatus[d.status][1]}</Selo>
        {aberta && (
          <>
            <Selecao
              className="w-auto"
              value={d.competencia_fatura}
              onChange={(e) => confirm('Trocar a fatura refaz a análise e desfaz as edições. Continuar?') && trocar.mutate({ competencia: e.target.value })}
              title="Trocar a fatura"
            >
              {[-3, -2, -1, 0, 1, 2, 3].map((n) => {
                const c = somarMeses(d.competencia_fatura, n);
                return <option key={c} value={c}>Fatura de {formatarCompetencia(c)}</option>;
              })}
            </Selecao>
            <Botao variante="secundario" onClick={() => confirm('Descartar esta importação? Nada será lançado.') && descartar.mutate(undefined, { onSuccess: () => nav('/importacoes') })}>
              Descartar
            </Botao>
            <Botao
              disabled={confirmar.isPending}
              onClick={() => confirmar.mutate(undefined, { onSuccess: (r) => toast.success(`Importação confirmada: ${r.total_novas} lançamentos criados, ${r.total_conciliadas} conciliados`) })}
            >
              <CheckCircle2 className="h-4 w-4" /> Confirmar
            </Botao>
          </>
        )}
      </Cabecalho>

      {erros.length > 0 && (
        <Cartao className="mb-3 border-amber-200 bg-amber-50 text-sm text-amber-900 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          <p className="flex items-center gap-2 font-medium"><AlertTriangle className="h-4 w-4" /> {erros.length} linha(s) do arquivo não foram lidas</p>
          <ul className="mt-1 text-xs">
            {erros.slice(0, 8).map((e) => <li key={e.linha}>Linha {e.linha}: {e.motivo}</li>)}
          </ul>
        </Cartao>
      )}

      <div className="mb-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Cartao>
          <p className="text-sm text-slate-500">{aberta ? 'Vão virar lançamentos' : 'Lançamentos criados'}</p>
          <p className="text-xl font-semibold">{d.resumo.importar_qtd}</p>
          <Valor centavos={d.resumo.importar_centavos} className="text-xs text-slate-500" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Já lançados (conciliar)</p>
          <p className="text-xl font-semibold">{d.resumo.conciliar_qtd}</p>
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Ignorados</p>
          <p className="text-xl font-semibold">{d.resumo.ignorar_qtd}</p>
          <p className="text-xs text-slate-500">pagamentos e repetidos</p>
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Total do arquivo</p>
          <Valor centavos={d.resumo.total_arquivo_centavos} className="text-xl font-semibold" />
          <p className="text-xs text-slate-500">confira com a fatura do banco</p>
        </Cartao>
      </div>

      <div className="mb-2 flex flex-wrap items-center gap-2">
        {(['todas', 'importar', 'conciliar', 'ignorar'] as Filtro[]).map((f) => (
          <button
            key={f}
            onClick={() => setFiltro(f)}
            className={cn('rounded-full px-3 py-1 text-sm', filtro === f ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900' : 'bg-slate-100 dark:bg-slate-800')}
          >
            {{ todas: 'Todas', importar: 'A lançar', conciliar: 'Já lançadas', ignorar: 'Ignoradas' }[f]}
          </button>
        ))}
      </div>

      {aberta && sel.size > 0 && <Lote n={sel.size} aplicar={(c) => aplicar(c)} limpar={() => setSel(new Set())} />}

      <Cartao className="p-0">
        <ul className="divide-y divide-slate-100 dark:divide-slate-800">
          {linhas.map((t) => (
            <LinhaRevisao
              key={t.id}
              t={t}
              aberta={aberta}
              marcada={sel.has(t.id)}
              marcar={(v) => setSel((s) => { const n = new Set(s); if (v) n.add(t.id); else n.delete(t.id); return n; })}
              aplicar={(c) => aplicar(c, [t.id])}
            />
          ))}
        </ul>
        {linhas.length === 0 && <Vazio>Nada neste filtro.</Vazio>}
      </Cartao>
    </>
  );
}

function Lote({ n, aplicar, limpar }: { n: number; aplicar: (c: Record<string, unknown>) => void; limpar: () => void }) {
  const { data: usuarios } = useUsuarios();
  const [cat, setCat] = useState(0);
  return (
    <Cartao className="sticky top-2 z-20 mb-2 flex flex-wrap items-end gap-2 border-teal-300 dark:border-teal-800">
      <p className="w-full text-sm font-medium">{n} selecionada(s)</p>
      <div className="min-w-48 flex-1">
        <SeletorCategoria valor={cat} aoMudar={(v) => { setCat(v); if (v) aplicar({ categoria_final_id: v }); }} />
      </div>
      <Menu
        icone={<span className="rounded-lg border border-slate-200 px-3 py-2 text-sm dark:border-slate-700">Natureza / quem paga</span>}
        itens={[
          { rotulo: 'Compartilhada', icone: ArrowLeftRight, acao: () => aplicar({ natureza_final: 'compartilhada' }) },
          ...(usuarios ?? []).map((u) => ({ rotulo: `Individual de ${u.nome}`, icone: ArrowLeftRight, acao: () => aplicar({ natureza_final: 'individual', beneficiario_final_id: u.id }) })),
          ...(usuarios ?? []).map((u) => ({ rotulo: `Quem paga: ${u.nome}`, icone: ArrowLeftRight, acao: () => aplicar({ pago_por_final_id: u.id }) })),
        ]}
      />
      <Botao variante="secundario" onClick={() => aplicar({ decisao: 'ignorar' })}>Ignorar</Botao>
      <Botao variante="secundario" onClick={() => aplicar({ decisao: 'importar' })}>Lançar</Botao>
      <Botao variante="fantasma" onClick={limpar}>Limpar seleção</Botao>
    </Cartao>
  );
}

function LinhaRevisao({ t, aberta, marcada, marcar, aplicar }: {
  t: TransacaoImportada; aberta: boolean; marcada: boolean; marcar: (v: boolean) => void; aplicar: (c: Record<string, unknown>) => void;
}) {
  const nome = useNomeUsuario();
  const [rotulo, cor] = tipos[t.tipo_detectado];
  const editarParcela = () => {
    const atual = t.parcela_numero ? `${t.parcela_numero}/${t.parcela_total}` : '';
    const v = prompt('Parcela no formato 2/6 (deixe vazio se não for parcelada):', atual);
    if (v === null) return;
    const m = v.trim().match(/^(\d{1,2})\s*\/\s*(\d{1,2})$/);
    if (v.trim() === '') aplicar({ parcela_numero: 0, parcela_total: 0 });
    else if (m) aplicar({ parcela_numero: Number(m[1]), parcela_total: Number(m[2]) });
    else toast.error('Use o formato 2/6.');
  };
  return (
    <li className={cn('flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3', t.decisao === 'ignorar' && 'opacity-60')}>
      {aberta && <input type="checkbox" className="h-4 w-4 accent-teal-600" checked={marcada} onChange={(e) => marcar(e.target.checked)} />}
      <div className="min-w-0 flex-1 basis-56">
        <p className="truncate text-sm font-medium">{t.descricao_original}</p>
        <p className="flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
          {formatarData(t.data)}
          <Selo cor={cor}>{t.tipo_detectado === 'parcela' ? `parcela ${t.parcela_numero}/${t.parcela_total}` : rotulo}</Selo>
          {aberta && (t.tipo_detectado === 'compra' || t.tipo_detectado === 'parcela' || t.tipo_detectado === 'encargo') && (
            <button className="underline decoration-dotted" onClick={editarParcela}>{t.tipo_detectado === 'parcela' ? 'corrigir' : 'é parcela?'}</button>
          )}
          {t.recorrente_sugerido && <Selo cor="azul"><Repeat className="mr-1 h-3 w-3" />parece assinatura</Selo>}
          {t.situacao === 'duplicada' && <Selo>já importada</Selo>}
          {t.natureza_final === 'individual' && <Selo cor="azul">de {nome(t.beneficiario_final_id)}</Selo>}
          {t.efetivada && <Selo cor="verde">lançada</Selo>}
        </p>
        {t.decisao === 'conciliar' && t.compra_conciliada_descricao && (
          <p className="mt-0.5 text-xs text-teal-700 dark:text-teal-400">↔ já lançado: {t.compra_conciliada_descricao}</p>
        )}
      </div>
      <Valor centavos={t.valor_centavos} className={cn('w-28 text-right text-sm font-medium', t.valor_centavos < 0 && 'text-emerald-600')} />
      {aberta ? (
        <div className="flex w-full flex-wrap gap-2 sm:w-auto">
          <Selecao className="h-9 w-36" value={t.decisao} onChange={(e) => aplicar({ decisao: e.target.value })}>
            <option value="importar" disabled={t.tipo_detectado === 'pagamento' || t.tipo_detectado === 'saldo_anterior'}>Lançar</option>
            <option value="conciliar" disabled={!t.compra_conciliada_id}>Já lançada</option>
            <option value="ignorar">Ignorar</option>
          </Selecao>
          {t.decisao === 'importar' && (
            <div className="w-48">
              <SeletorCategoriaCompacto valor={t.categoria_final_id ?? 0} semSugestao={t.categoria_sugerida_id === null} aoMudar={(v) => aplicar({ categoria_final_id: v })} />
            </div>
          )}
        </div>
      ) : null}
    </li>
  );
}

function SeletorCategoriaCompacto({ valor, aoMudar, semSugestao }: { valor: number; aoMudar: (v: number) => void; semSugestao: boolean }) {
  const { data: cats } = useCategorias('despesa');
  const outros = cats?.find((c) => c.nome === 'Outros' && c.categoria_pai_id === null)?.id;
  semSugestao = semSugestao && valor === outros; // só destaca o que ainda está em "Outros"
  return (
    <div className={cn('[&_select]:h-9', semSugestao && '[&_select]:border-amber-400')} title={semSugestao ? 'Sem sugestão: confira a categoria' : undefined}>
      <SeletorCategoria valor={valor} aoMudar={aoMudar} />
    </div>
  );
}
