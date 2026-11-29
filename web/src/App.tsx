import { Navigate, Route, Routes } from 'react-router-dom';
import { useEu } from '@/api/hooks';
import { Layout } from '@/componentes/Layout';
import { Carregando } from '@/componentes/ui';
import Login from '@/paginas/Login';
import Dashboard from '@/paginas/Dashboard';
import Receitas from '@/paginas/Receitas';
import Despesas from '@/paginas/Despesas';
import Cartoes, { CartaoDetalhe, FaturaPagina } from '@/paginas/Cartoes';
import Contas from '@/paginas/Contas';
import Recorrencias from '@/paginas/Recorrencias';
import Divisao from '@/paginas/Divisao';
import Projecoes from '@/paginas/Projecoes';
import Metas from '@/paginas/Metas';
import Orcamentos from '@/paginas/Orcamentos';
import Relatorios, { RelatorioPagina } from '@/paginas/Relatorios';
import Importacoes, { NovaImportacao, RevisaoImportacao } from '@/paginas/Importacoes';

function Protegido() {
  const eu = useEu();
  if (eu.isLoading) return <Carregando />;
  if (eu.isError) return <Navigate to="/login" replace />;
  return <Layout />;
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      <Route element={<Protegido />}>
        <Route index element={<Dashboard />} />
        <Route path="receitas" element={<Receitas />} />
        <Route path="despesas" element={<Despesas />} />
        <Route path="cartoes" element={<Cartoes />} />
        <Route path="cartoes/:id" element={<CartaoDetalhe />} />
        <Route path="cartoes/:id/faturas/:competencia" element={<FaturaPagina />} />
        <Route path="importacoes" element={<Importacoes />} />
        <Route path="importacoes/nova" element={<NovaImportacao />} />
        <Route path="importacoes/:id" element={<RevisaoImportacao />} />
        <Route path="projecoes" element={<Projecoes />} />
        <Route path="metas" element={<Metas />} />
        <Route path="orcamentos" element={<Orcamentos />} />
        <Route path="relatorios" element={<Relatorios />} />
        <Route path="relatorios/:tipo" element={<RelatorioPagina />} />
        <Route path="divisao" element={<Divisao />} />
        <Route path="configuracoes/contas" element={<Contas />} />
        <Route path="configuracoes/recorrencias" element={<Recorrencias />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}
