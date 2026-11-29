import { useEffect, useState } from 'react';
import { Check, Copy, X } from 'lucide-react';
import { toast } from 'sonner';
import { enviar, useMutacao, useOrcamento } from '@/api/hooks';
import type { LinhaOrcamento } from '@/api/tipos';
import { SeletorCompetencia, useCompetencia } from '@/componentes/Layout';
import { Botao, Cabecalho, Carregando, Cartao, EntradaValor, Selo, Valor } from '@/componentes/ui';
import { formatBP } from '@/lib/dinheiro';
import { cn } from '@/lib/cn';

const corAlerta = { ok: 'bg-teal-600', atencao: 'bg-amber-500', estourado: 'bg-rose-600' };

export default function Orcamentos() {
  const { comp } = useCompetencia();
  const { data: o, isLoading } = useOrcamento(comp);
  const copiar = useMutacao(enviar<{ copiadas: number }>('POST', '/orcamentos/copiar'));
  if (isLoading || !o) return <Carregando />;
  const orcadas = o.linhas.filter((l) => l.planejado_centavos !== null);
  const outras = o.linhas.filter((l) => l.planejado_centavos === null);

  return (
    <>
      <Cabecalho titulo="Orçamento">
        <SeletorCompetencia />
        <Botao
          variante="secundario"
          disabled={!o.tem_orcamento_anterior || copiar.isPending}
          title={o.tem_orcamento_anterior ? '' : 'O mês anterior não tem orçamento'}
          onClick={() => copiar.mutate({ competencia: comp }, { onSuccess: (r) => toast.success(`${r.copiadas} categorias copiadas`) })}
        >
          <Copy className="h-4 w-4" /> Copiar do mês anterior
        </Botao>
      </Cabecalho>

      <div className="mb-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Cartao>
          <p className="text-sm text-slate-500">Planejado</p>
          <Valor centavos={o.planejado_centavos} className="text-xl font-semibold" />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Gasto nas categorias planejadas</p>
          <Valor centavos={o.executado_orcado_centavos} className="text-xl font-semibold" />
          {o.uso_bp !== null && <p className="text-xs text-slate-500">{formatBP(o.uso_bp)} do planejado</p>}
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Disponível</p>
          <Valor centavos={o.disponivel_centavos} className={cn('text-xl font-semibold', o.disponivel_centavos < 0 && 'text-rose-600')} />
        </Cartao>
        <Cartao>
          <p className="text-sm text-slate-500">Fora do orçamento</p>
          <Valor centavos={o.executado_fora_centavos} className="text-xl font-semibold text-slate-500" />
          <p className="text-xs text-slate-500">categorias sem valor planejado</p>
        </Cartao>
      </div>
      <p className="mb-3 text-xs text-slate-500">
        O gasto inclui o que já foi pago e o que está lançado para o mês (contas pendentes e faturas). Defina um valor por categoria; a média dos últimos 3 meses aparece como referência.
      </p>

      <Cartao className="p-0">
        <ul className="divide-y divide-slate-100 dark:divide-slate-800">
          {[...orcadas, ...outras].map((l) => (
            <LinhaCategoria key={`${comp}-${l.categoria_id}`} l={l} comp={comp} />
          ))}
        </ul>
      </Cartao>
    </>
  );
}

function LinhaCategoria({ l, comp }: { l: LinhaOrcamento; comp: string }) {
  const [valor, setValor] = useState(l.planejado_centavos ?? 0);
  useEffect(() => setValor(l.planejado_centavos ?? 0), [l.planejado_centavos]);
  const salvar = useMutacao(enviar('PUT', '/orcamentos'), 'Orçamento salvo');
  const mudou = valor !== (l.planejado_centavos ?? 0) || (l.planejado_centavos === null && valor > 0);
  const pct = l.uso_bp === null ? (l.executado_centavos > 0 && l.planejado_centavos !== null ? 100 : 0) : Math.min(100, l.uso_bp / 100);
  const gravar = (v: number | null) => salvar.mutate({ competencia: comp, itens: [{ categoria_id: l.categoria_id, valor_planejado_centavos: v }] });
  return (
    <li className="grid grid-cols-1 items-center gap-x-4 gap-y-2 px-4 py-3 md:grid-cols-[1fr_14rem_1fr]">
      <div className="min-w-0">
        <p className="flex items-center gap-2 font-medium">
          {l.nome}
          {l.essencial && <span className="h-1.5 w-1.5 rounded-full bg-sky-500" title="Essencial" />}
          {l.alerta === 'atencao' && <Selo cor="ambar">atenção</Selo>}
          {l.alerta === 'estourado' && l.planejado_centavos !== null && <Selo cor="vermelho">estourou</Selo>}
        </p>
        <p className="text-xs text-slate-500">
          Média 3 meses <Valor centavos={l.media_3m_centavos} />
        </p>
      </div>
      <form
        className="flex items-center gap-1"
        onSubmit={(e) => {
          e.preventDefault();
          gravar(valor);
        }}
      >
        <div className="flex-1">
          <EntradaValor valor={valor} aoMudar={setValor} aria-label={`Planejado para ${l.nome}`} />
        </div>
        {mudou && (
          <button className="rounded-md bg-teal-600 p-2 text-white" aria-label="Salvar" disabled={salvar.isPending}>
            <Check className="h-4 w-4" />
          </button>
        )}
        {!mudou && l.planejado_centavos !== null && (
          <button type="button" className="rounded-md p-2 text-slate-400 hover:text-rose-600" aria-label="Remover orçamento" onClick={() => gravar(null)}>
            <X className="h-4 w-4" />
          </button>
        )}
      </form>
      <div>
        <div className="mb-1 flex items-baseline justify-between text-sm">
          <span>
            <Valor centavos={l.executado_centavos} className="font-medium" />
            {l.planejado_centavos !== null && <span className="text-slate-500"> de <Valor centavos={l.planejado_centavos} /></span>}
          </span>
          {l.uso_bp !== null && <span className="text-xs text-slate-500">{formatBP(l.uso_bp)}</span>}
        </div>
        <div className="h-2 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
          {l.planejado_centavos !== null && <div className={cn('h-full rounded-full', corAlerta[l.alerta])} style={{ width: `${pct}%` }} />}
        </div>
      </div>
    </li>
  );
}
