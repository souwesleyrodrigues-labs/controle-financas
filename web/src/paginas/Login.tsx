import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import { api, mensagemErro } from '@/api/cliente';
import { Botao, Campo, Entrada } from '@/componentes/ui';

export default function Login() {
  const [login, setLogin] = useState('');
  const [senha, setSenha] = useState('');
  const [erro, setErro] = useState('');
  const [enviando, setEnviando] = useState(false);
  const nav = useNavigate();
  const qc = useQueryClient();

  const entrar = async (e: FormEvent) => {
    e.preventDefault();
    setErro('');
    setEnviando(true);
    try {
      await api('/auth/login', { metodo: 'POST', corpo: { login, senha } });
      qc.clear();
      nav('/');
    } catch (x) {
      setErro(mensagemErro(x));
    } finally {
      setEnviando(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center px-4">
      <form onSubmit={entrar} className="w-full max-w-sm space-y-5 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm dark:border-slate-800 dark:bg-slate-900">
        <div className="flex items-center gap-3">
          <img src="/icone.svg" className="h-10 w-10" alt="" />
          <div>
            <h1 className="text-lg font-semibold">Finanças da Família</h1>
            <p className="text-sm text-slate-500">Entre para continuar</p>
          </div>
        </div>
        <Campo rotulo="Login">
          <Entrada autoFocus autoCapitalize="none" autoComplete="username" value={login} onChange={(e) => setLogin(e.target.value)} />
        </Campo>
        <Campo rotulo="Senha">
          <Entrada type="password" autoComplete="current-password" value={senha} onChange={(e) => setSenha(e.target.value)} />
        </Campo>
        {erro && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700 dark:bg-rose-950 dark:text-rose-300">{erro}</p>}
        <Botao className="w-full" disabled={enviando || !login || !senha}>
          {enviando ? 'Entrando…' : 'Entrar'}
        </Botao>
      </form>
    </div>
  );
}
