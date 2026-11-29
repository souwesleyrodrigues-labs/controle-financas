// Package relatorio define o formato único dos relatórios (RN-REL) e a
// exportação CSV: separador ";", UTF-8 com BOM, vírgula decimal sem símbolo
// de moeda, datas DD/MM/AAAA e cabeçalhos em português.
package relatorio

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
)

// Tipos de coluna: o frontend formata e o CSV converte conforme o tipo.
const (
	Texto       = "texto"
	Dinheiro    = "dinheiro"    // centavos (int64)
	Data        = "data"        // AAAA-MM-DD
	Competencia = "competencia" // AAAA-MM
	BP          = "bp"          // pontos-base (int64), exibido como %
	Inteiro     = "inteiro"
)

type Coluna struct {
	Chave  string `json:"chave"`
	Titulo string `json:"titulo"`
	Tipo   string `json:"tipo"`
}

type Linha map[string]any

type Secao struct {
	Titulo  string   `json:"titulo"`
	Nota    string   `json:"nota,omitempty"`
	Colunas []Coluna `json:"colunas"`
	Linhas  []Linha  `json:"linhas"`
	Totais  Linha    `json:"totais,omitempty"`
	Vazio   string   `json:"vazio,omitempty"` // mensagem quando não há linhas
}

type Serie struct {
	Chave  string `json:"chave"`
	Titulo string `json:"titulo"`
	Cor    string `json:"cor"`
}

// Grafico desenhado a partir das linhas da primeira seção.
type Grafico struct {
	Tipo   string  `json:"tipo"` // barras | barras_empilhadas | linha
	X      string  `json:"x"`
	Series []Serie `json:"series"`
}

type Relatorio struct {
	Tipo      string   `json:"tipo"`
	Titulo    string   `json:"titulo"`
	Descricao string   `json:"descricao"`
	Periodo   string   `json:"periodo"`
	Secoes    []Secao  `json:"secoes"`
	Grafico   *Grafico `json:"grafico,omitempty"`
}

// ---------- CSV ----------

func centavosCSV(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v/100, 10) + "," + fmt.Sprintf("%02d", v%100)
	if neg {
		return "-" + s
	}
	return s
}

func numero(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case *int64:
		if x == nil {
			return 0, false
		}
		return *x, true
	}
	return 0, false
}

// Valor formata uma célula para o CSV.
func Valor(c Coluna, v any) string {
	if v == nil {
		return ""
	}
	switch c.Tipo {
	case Dinheiro, BP:
		n, ok := numero(v)
		if !ok {
			return ""
		}
		return centavosCSV(n) // bp tem 2 casas como os centavos: 6000 → 60,00
	case Inteiro:
		if n, ok := numero(v); ok {
			return strconv.FormatInt(n, 10)
		}
	case Data:
		if s, ok := v.(string); ok && len(s) == 10 {
			return s[8:10] + "/" + s[5:7] + "/" + s[0:4]
		}
	case Competencia:
		if s, ok := v.(string); ok && len(s) == 7 {
			return s[5:7] + "/" + s[0:4]
		}
	}
	switch x := v.(type) {
	case string:
		return x
	case *string:
		if x == nil {
			return ""
		}
		return *x
	}
	return fmt.Sprint(v)
}

func cabecalho(c Coluna) string {
	switch c.Tipo {
	case BP:
		if !strings.Contains(c.Titulo, "%") {
			return c.Titulo + " (%)"
		}
	case Dinheiro:
		return c.Titulo + " (R$)"
	}
	return c.Titulo
}

// CSV exporta todas as seções; seções extras vêm separadas por uma linha em branco e o título.
func CSV(r Relatorio) []byte {
	var b bytes.Buffer
	b.WriteString("\xef\xbb\xbf") // BOM para o Excel reconhecer UTF-8
	w := csv.NewWriter(&b)
	w.Comma = ';'
	w.UseCRLF = true
	for i, s := range r.Secoes {
		if i > 0 || len(r.Secoes) > 1 {
			if i > 0 {
				w.Write([]string{})
			}
			w.Write([]string{s.Titulo})
		}
		cab := make([]string, len(s.Colunas))
		for j, c := range s.Colunas {
			cab[j] = cabecalho(c)
		}
		w.Write(cab)
		for _, l := range append(append([]Linha{}, s.Linhas...), s.Totais) {
			if l == nil {
				continue
			}
			reg := make([]string, len(s.Colunas))
			for j, c := range s.Colunas {
				reg[j] = Valor(c, l[c.Chave])
			}
			w.Write(reg)
		}
	}
	w.Flush()
	return b.Bytes()
}
