import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';

interface Preferencias {
  escuro: boolean;
  alternarTema: () => void;
  ocultarValores: boolean;
  alternarOcultar: () => void;
}

const Ctx = createContext<Preferencias | null>(null);

function ler(k: string): string | null {
  try {
    return localStorage.getItem(k);
  } catch {
    return null;
  }
}
function gravar(k: string, v: string) {
  try {
    localStorage.setItem(k, v);
  } catch {
    /* armazenamento indisponível */
  }
}

export function PreferenciasProvider({ children }: { children: ReactNode }) {
  const [escuro, setEscuro] = useState(() => document.documentElement.classList.contains('dark'));
  const [ocultarValores, setOcultar] = useState(() => ler('ocultar') === '1');

  useEffect(() => {
    document.documentElement.classList.toggle('dark', escuro);
  }, [escuro]);

  return (
    <Ctx.Provider
      value={{
        escuro,
        alternarTema: () =>
          setEscuro((v) => {
            gravar('tema', !v ? 'escuro' : 'claro');
            return !v;
          }),
        ocultarValores,
        alternarOcultar: () =>
          setOcultar((v) => {
            gravar('ocultar', !v ? '1' : '0');
            return !v;
          }),
      }}
    >
      {children}
    </Ctx.Provider>
  );
}

export function usePreferencias() {
  const c = useContext(Ctx);
  if (!c) throw new Error('PreferenciasProvider ausente');
  return c;
}
