// Datas civis como string AAAA-MM-DD. Nunca usar new Date("AAAA-MM-DD") (interpreta UTC).

const MESES = ['jan', 'fev', 'mar', 'abr', 'mai', 'jun', 'jul', 'ago', 'set', 'out', 'nov', 'dez'];
const MESES_LONGOS = ['janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho', 'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro'];

function dois(n: number) {
  return String(n).padStart(2, '0');
}

/** Hoje no fuso do aparelho, como AAAA-MM-DD. */
export function hojeLocal(): string {
  const d = new Date();
  return `${d.getFullYear()}-${dois(d.getMonth() + 1)}-${dois(d.getDate())}`;
}

export function competenciaDe(data: string): string {
  return data.slice(0, 7);
}

/** "2026-11-17" → "17/11/2026" */
export function formatarData(data: string | null | undefined): string {
  if (!data) return '—';
  const [a, m, d] = data.split('-');
  return `${d}/${m}/${a}`;
}

/** "2026-11-17" → "17 nov" */
export function formatarDataCurta(data: string): string {
  const [, m, d] = data.split('-');
  return `${Number(d)} ${MESES[Number(m) - 1]}`;
}

/** "2026-11" → "nov/26" */
export function formatarCompetencia(c: string): string {
  const [a, m] = c.split('-');
  return `${MESES[Number(m) - 1]}/${a.slice(2)}`;
}

/** "2026-11" → "novembro de 2026" */
export function formatarCompetenciaLonga(c: string): string {
  const [a, m] = c.split('-');
  return `${MESES_LONGOS[Number(m) - 1]} de ${a}`;
}

export function somarMeses(c: string, n: number): string {
  const [a, m] = c.split('-').map(Number);
  const t = a * 12 + (m - 1) + n;
  return `${Math.floor(t / 12)}-${dois((t % 12) + 1)}`;
}
