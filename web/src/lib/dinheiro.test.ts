import { describe, expect, it } from 'vitest';
import { formatBRL, parseBRL } from './dinheiro';
import { formatarData, somarMeses } from './datas';

describe('dinheiro', () => {
  it('parseBRL por string', () => {
    expect(parseBRL('1.234,56')).toBe(123456);
    expect(parseBRL('0,1')).toBe(10);
    expect(parseBRL('R$ 10')).toBe(1000);
    expect(parseBRL('-3,00')).toBe(-300);
    expect(parseBRL('0,07')).toBe(7);
    expect(parseBRL('1,234')).toBeNull();
    expect(parseBRL('abc')).toBeNull();
  });
  it('formatBRL', () => {
    expect(formatBRL(123456)).toBe('R$ 1.234,56');
    expect(formatBRL(-5)).toBe('-R$ 0,05');
    expect(formatBRL(100000000)).toBe('R$ 1.000.000,00');
  });
});

describe('datas', () => {
  it('formata sem fuso', () => {
    expect(formatarData('2026-12-01')).toBe('01/12/2026');
    expect(somarMeses('2026-12', 1)).toBe('2027-01');
    expect(somarMeses('2027-01', -1)).toBe('2026-12');
  });
});
