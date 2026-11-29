package importacao

import (
	"encoding/csv"
	"fmt"
	"regexp"
	"strings"

	"financas/internal/datas"
	"financas/internal/dinheiro"
)

// Layout de CSV por cartão (tabela layouts_importacao).
type Layout struct {
	Delimitador         string `json:"delimitador"` // , ; tab
	Codificacao         string `json:"codificacao"` // utf-8 | iso-8859-1
	LinhasIgnorarInicio int    `json:"linhas_ignorar_inicio"`
	TemCabecalho        bool   `json:"tem_cabecalho"`
	ColunaData          int    `json:"coluna_data"`
	ColunaDescricao     int    `json:"coluna_descricao"`
	ColunaValor         int    `json:"coluna_valor"`
	FormatoData         string `json:"formato_data"`      // DD/MM/AAAA | AAAA-MM-DD | DD/MM/AA
	SeparadorDecimal    string `json:"separador_decimal"` // , | .
	SinalCompra         string `json:"sinal_compra"`      // positivo | negativo
}

// Nubank: exportação da fatura do cartão (date,title,amount).
var LayoutNubank = Layout{Delimitador: ",", Codificacao: "utf-8", TemCabecalho: true, ColunaData: 0, ColunaDescricao: 1,
	ColunaValor: 2, FormatoData: "AAAA-MM-DD", SeparadorDecimal: ".", SinalCompra: "positivo"}

type ErroLinha struct {
	Linha  int    `json:"linha"`
	Motivo string `json:"motivo"`
}

func (l Layout) runa() rune {
	switch l.Delimitador {
	case ";":
		return ';'
	case "tab":
		return '\t'
	}
	return ','
}

func ParseData(s, formato string) (string, error) {
	s = strings.TrimSpace(s)
	var a, m, d int
	var err error
	switch formato {
	case "AAAA-MM-DD":
		if len(s) >= 10 {
			s = s[:10]
		}
		_, err = fmt.Sscanf(s, "%4d-%2d-%2d", &a, &m, &d)
	case "DD/MM/AA":
		_, err = fmt.Sscanf(s, "%2d/%2d/%2d", &d, &m, &a)
		a += 2000
	default:
		_, err = fmt.Sscanf(s, "%2d/%2d/%4d", &d, &m, &a)
	}
	if err != nil {
		return "", fmt.Errorf("data inválida %q", s)
	}
	x := fmt.Sprintf("%04d-%02d-%02d", a, m, d)
	if _, err := datas.ParseData(x); err != nil {
		return "", fmt.Errorf("data inválida %q", s)
	}
	return x, nil
}

// ParseValor lê "1.234,56", "-1234.56", "R$ 10,00" conforme o separador decimal.
func ParseValor(s, sep string) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	s = strings.ReplaceAll(s, " ", "")
	if sep == "." {
		s = strings.ReplaceAll(s, ",", "")
		s = strings.ReplaceAll(s, ".", ",")
	}
	v, err := dinheiro.ParseBRL(s)
	if err != nil {
		return 0, fmt.Errorf("valor inválido %q", s)
	}
	return v, nil
}

// LerCSV interpreta o arquivo pelo layout. Linhas ruins são reportadas, não abortam.
func LerCSV(b []byte, l Layout) ([]Linha, []ErroLinha) {
	texto := Decodificar(b, l.Codificacao)
	r := csv.NewReader(strings.NewReader(texto))
	r.Comma, r.LazyQuotes, r.FieldsPerRecord, r.TrimLeadingSpace = l.runa(), true, -1, true
	var out []Linha
	var erros []ErroLinha
	pular := l.LinhasIgnorarInicio
	if l.TemCabecalho {
		pular++
	}
	for n := 1; ; n++ {
		reg, err := r.Read()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			erros = append(erros, ErroLinha{n, "linha ilegível"})
			continue
		}
		if n <= pular || (len(reg) == 1 && strings.TrimSpace(reg[0]) == "") {
			continue
		}
		maxCol := max(l.ColunaData, l.ColunaDescricao, l.ColunaValor)
		if len(reg) <= maxCol {
			erros = append(erros, ErroLinha{n, "colunas insuficientes"})
			continue
		}
		data, err := ParseData(reg[l.ColunaData], l.FormatoData)
		if err != nil {
			erros = append(erros, ErroLinha{n, err.Error()})
			continue
		}
		v, err := ParseValor(reg[l.ColunaValor], l.SeparadorDecimal)
		if err != nil {
			erros = append(erros, ErroLinha{n, err.Error()})
			continue
		}
		if l.SinalCompra == "negativo" {
			v = -v
		}
		desc := strings.TrimSpace(reg[l.ColunaDescricao])
		if v == 0 || desc == "" {
			erros = append(erros, ErroLinha{n, "sem valor ou descrição"})
			continue
		}
		out = append(out, Linha{Numero: n, Data: data, Descricao: desc, Valor: v})
	}
	return out, erros
}

var (
	reBloco = regexp.MustCompile(`(?is)<STMTTRN>(.*?)(?:</STMTTRN>|<STMTTRN>|</BANKTRANLIST>|$)`)
	reTag   = map[string]*regexp.Regexp{}
)

func tag(bloco, nome string) string {
	re, ok := reTag[nome]
	if !ok {
		re = regexp.MustCompile(`(?i)<` + nome + `>\s*([^<\r\n]*)`)
		reTag[nome] = re
	}
	m := re.FindStringSubmatch(bloco)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func init() {
	for _, t := range []string{"DTPOSTED", "TRNAMT", "FITID", "NAME", "MEMO"} {
		tag("", t)
	}
}

// LerOFX: parser tolerante para SGML (v1) e XML (v2). No cartão, TRNAMT negativo = compra.
func LerOFX(b []byte) ([]Linha, []ErroLinha) {
	texto := Decodificar(b, "utf-8")
	var out []Linha
	var erros []ErroLinha
	for i, m := range reBloco.FindAllStringSubmatch(texto, -1) {
		n := i + 1
		bl := m[1]
		dt := tag(bl, "DTPOSTED")
		if len(dt) < 8 {
			erros = append(erros, ErroLinha{n, "DTPOSTED ausente"})
			continue
		}
		data, err := ParseData(dt[:4]+"-"+dt[4:6]+"-"+dt[6:8], "AAAA-MM-DD")
		if err != nil {
			erros = append(erros, ErroLinha{n, err.Error()})
			continue
		}
		amt := tag(bl, "TRNAMT")
		sep := "."
		if strings.Contains(amt, ",") && !strings.Contains(amt, ".") {
			sep = ","
		}
		v, err := ParseValor(amt, sep)
		if err != nil || v == 0 {
			erros = append(erros, ErroLinha{n, "TRNAMT inválido"})
			continue
		}
		desc := tag(bl, "NAME")
		if memo := tag(bl, "MEMO"); desc == "" || (memo != "" && len(memo) > len(desc)) {
			desc = memo
		}
		if desc == "" {
			desc = "(sem descrição)"
		}
		out = append(out, Linha{Numero: n, Data: data, Descricao: desc, Valor: -v, FITID: tag(bl, "FITID")})
	}
	return out, erros
}

// EhOFX reconhece o formato pelo conteúdo.
func EhOFX(b []byte) bool {
	ini := strings.ToUpper(string(b[:min(len(b), 2048)]))
	return strings.Contains(ini, "OFXHEADER") || strings.Contains(ini, "<OFX>")
}

// ---------- prévia e sugestão de layout (primeira importação) ----------

type Previa struct {
	Linhas  []string `json:"linhas"` // 10 primeiras linhas brutas, decodificadas
	Layout  Layout   `json:"layout_sugerido"`
	Modelo  string   `json:"modelo"` // "nubank" quando reconhecido
	Colunas []string `json:"colunas"`
}

// SugerirLayout lê as primeiras linhas e adivinha delimitador, colunas e formatos.
func SugerirLayout(b []byte) Previa {
	cod := "utf-8"
	if !utfValido(b) {
		cod = "iso-8859-1"
	}
	texto := Decodificar(b, cod)
	var linhas []string
	for _, l := range strings.Split(strings.ReplaceAll(texto, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			linhas = append(linhas, l)
		}
		if len(linhas) == 10 {
			break
		}
	}
	p := Previa{Linhas: linhas}
	if len(linhas) > 0 && strings.EqualFold(strings.ReplaceAll(strings.TrimSpace(linhas[0]), " ", ""), "date,title,amount") {
		p.Layout, p.Modelo, p.Colunas = LayoutNubank, "nubank", []string{"date", "title", "amount"}
		return p
	}
	l := Layout{Codificacao: cod, Delimitador: ",", FormatoData: "DD/MM/AAAA", SeparadorDecimal: ",", SinalCompra: "positivo",
		ColunaData: 0, ColunaDescricao: 1, ColunaValor: 2}
	conta := map[string]int{}
	for _, ln := range linhas {
		conta[";"] += strings.Count(ln, ";")
		conta["tab"] += strings.Count(ln, "\t")
		conta[","] += strings.Count(ln, ",")
	}
	if conta[";"] >= conta[","] && conta[";"] >= conta["tab"] && conta[";"] > 0 {
		l.Delimitador = ";"
	} else if conta["tab"] > conta[","] {
		l.Delimitador = "tab"
	}
	// primeira linha com data: tudo antes vira cabeçalho/linhas ignoradas
	reDataBR, reDataISO := regexp.MustCompile(`^\d{2}/\d{2}/\d{2,4}$`), regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
	for i, ln := range linhas {
		r := csv.NewReader(strings.NewReader(ln))
		r.Comma, r.LazyQuotes, r.FieldsPerRecord = l.runa(), true, -1
		reg, err := r.Read()
		if err != nil {
			continue
		}
		achou := false
		for c, campo := range reg {
			campo = strings.TrimSpace(campo)
			if reDataISO.MatchString(campo) || reDataBR.MatchString(campo) {
				l.ColunaData, achou = c, true
				switch {
				case reDataISO.MatchString(campo):
					l.FormatoData = "AAAA-MM-DD"
				case len(campo) == 8:
					l.FormatoData = "DD/MM/AA"
				}
				break
			}
		}
		if !achou {
			continue
		}
		if i > 0 {
			l.TemCabecalho = true
			l.LinhasIgnorarInicio = i - 1
			hr := csv.NewReader(strings.NewReader(linhas[i-1]))
			hr.Comma, hr.LazyQuotes, hr.FieldsPerRecord = l.runa(), true, -1
			p.Colunas, _ = hr.Read()
		}
		// valor: última coluna numérica; descrição: coluna de texto mais longa
		maior := -1
		for c, campo := range reg {
			campo = strings.TrimSpace(campo)
			if c == l.ColunaData {
				continue
			}
			if regexp.MustCompile(`^-?\s*(R\$)?\s*-?[\d.,]+$`).MatchString(campo) && strings.ContainsAny(campo, ",.") {
				l.ColunaValor = c
				if strings.Contains(campo, ".") && !strings.Contains(campo, ",") {
					l.SeparadorDecimal = "."
				}
			} else if len(campo) > maior {
				l.ColunaDescricao, maior = c, len(campo)
			}
		}
		break
	}
	p.Layout = l
	return p
}

func utfValido(b []byte) bool {
	return strings.ToValidUTF8(string(b), "�") == string(b)
}
