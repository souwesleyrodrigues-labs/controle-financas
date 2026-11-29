// Dinheiro sempre em centavos inteiros. Proibido parseFloat (ARCHITECTURE.md §7.4).

/** "1.234,56" → 123456. Retorna null se inválido. */
export function parseBRL(entrada: string): number | null {
  let s = entrada.trim().replace(/^R\$\s*/, '');
  let neg = false;
  if (s.startsWith('-')) {
    neg = true;
    s = s.slice(1).trim();
  }
  if (s === '') return null;
  let inteira = s;
  let frac = '';
  const i = s.lastIndexOf(',');
  if (i >= 0) {
    inteira = s.slice(0, i);
    frac = s.slice(i + 1);
  }
  inteira = inteira.split('.').join('');
  if (inteira === '') inteira = '0';
  if (frac.length > 2 || !/^\d*$/.test(frac) || !/^\d+$/.test(inteira)) return null;
  frac = (frac + '00').slice(0, 2);
  const v = Number(inteira + frac);
  if (!Number.isSafeInteger(v)) return null;
  return neg ? -v : v;
}

/** 123456 → "R$ 1.234,56" */
export function formatBRL(centavos: number, simbolo = true): string {
  const neg = centavos < 0;
  const abs = Math.abs(Math.trunc(centavos));
  const inteira = String(Math.floor(abs / 100)).replace(/\B(?=(\d{3})+(?!\d))/g, '.');
  const frac = String(abs % 100).padStart(2, '0');
  const txt = (simbolo ? 'R$ ' : '') + inteira + ',' + frac;
  return neg ? '-' + txt : txt;
}

/** Para preencher inputs: 123456 → "1.234,56" */
export function centavosParaEntrada(centavos: number): string {
  return formatBRL(centavos, false);
}

/** Pontos-base → "60,00%" */
export function formatBP(bp: number): string {
  return formatBRL(bp, false) + '%';
}
