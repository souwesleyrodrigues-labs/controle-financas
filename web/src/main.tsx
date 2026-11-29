import React from 'react';
import ReactDOM from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Toaster } from 'sonner';
import '@fontsource-variable/inter';
import './index.css';
import App from './App';
import { PreferenciasProvider, usePreferencias } from './contexto/Preferencias';

const qc = new QueryClient({
  defaultOptions: { queries: { staleTime: 15_000, refetchOnWindowFocus: true, retry: 1 } },
});

function Notificacoes() {
  const { escuro } = usePreferencias();
  return <Toaster richColors position="top-center" theme={escuro ? 'dark' : 'light'} />;
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={qc}>
      <PreferenciasProvider>
        <BrowserRouter>
          <App />
        </BrowserRouter>
        <Notificacoes />
      </PreferenciasProvider>
    </QueryClientProvider>
  </React.StrictMode>,
);
