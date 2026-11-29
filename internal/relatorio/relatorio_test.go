package relatorio

import (
	"strings"
	"testing"
)

func TestCSV(t *testing.T) {
	bp := int64(6000)
	r := Relatorio{Secoes: []Secao{{
		Titulo: "Única",
		Colunas: []Coluna{{"c", "Competência", Competencia}, {"d", "Data", Data}, {"desc", "Descrição", Texto},
			{"v", "Valor", Dinheiro}, {"p", "Uso", BP}, {"n", "Qtd", Inteiro}},
		Linhas: []Linha{
			{"c": "2026-11", "d": "2026-11-05", "desc": "Padaria; café \"bom\"", "v": int64(123456), "p": &bp, "n": 3},
			{"c": "2026-12", "d": "2026-12-01", "desc": "Estorno", "v": int64(-5), "p": (*int64)(nil), "n": int64(0)},
		},
		Totais: Linha{"desc": "Total", "v": int64(123451)},
	}}}
	out := string(CSV(r))
	if !strings.HasPrefix(out, "\xef\xbb\xbf") {
		t.Fatal("sem BOM")
	}
	linhas := strings.Split(strings.TrimPrefix(out, "\xef\xbb\xbf"), "\r\n")
	quer := []string{
		"Competência;Data;Descrição;Valor (R$);Uso (%);Qtd",
		`11/2026;05/11/2026;"Padaria; café ""bom""";1234,56;60,00;3`,
		"12/2026;01/12/2026;Estorno;-0,05;;0",
		";;Total;1234,51;;",
	}
	for i, q := range quer {
		if linhas[i] != q {
			t.Errorf("linha %d = %q; quer %q", i, linhas[i], q)
		}
	}
}

func TestCSVVariasSecoes(t *testing.T) {
	r := Relatorio{Secoes: []Secao{
		{Titulo: "A", Colunas: []Coluna{{"x", "X", Texto}}, Linhas: []Linha{{"x": "1"}}},
		{Titulo: "B", Colunas: []Coluna{{"y", "Y", Texto}}, Linhas: []Linha{{"y": "2"}}},
	}}
	out := strings.TrimPrefix(string(CSV(r)), "\xef\xbb\xbf")
	if out != "A\r\nX\r\n1\r\n\r\nB\r\nY\r\n2\r\n" {
		t.Errorf("csv = %q", out)
	}
}
