// Package importacao lê extratos de cartão (CSV e OFX) e aplica as regras puras
// da RN-IMP: normalização, detecção de parcela e tipo, e impressão digital.
package importacao

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var semAcento = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// Normalizar: maiúsculas, sem acentos, espaços colapsados (RN-IMP-04).
func Normalizar(s string) string {
	t, _, err := transform.String(semAcento, s)
	if err != nil {
		t = s
	}
	return strings.Join(strings.Fields(strings.ToUpper(t)), " ")
}

var (
	reParcela1 = regexp.MustCompile(`PARC(?:ELA)?\.?\s*(\d{1,2})\s*(?:/|DE)\s*(\d{1,2})`)
	reParcela2 = regexp.MustCompile(`(\d{1,2})/(\d{1,2})\s*$`)
)

// Parcela detecta k/n numa descrição normalizada (RN-IMP-05). Devolve também o
// trecho casado, para removê-lo do estabelecimento.
func Parcela(norm string) (k, n int, trecho string, ok bool) {
	for _, re := range []*regexp.Regexp{reParcela1, reParcela2} {
		m := re.FindStringSubmatch(norm)
		if m == nil {
			continue
		}
		fmt.Sscan(m[1], &k)
		fmt.Sscan(m[2], &n)
		if k >= 1 && k <= n && n <= 48 && n >= 2 {
			return k, n, m[0], true
		}
	}
	return 0, 0, "", false
}

// Estabelecimento: normalizada, sem a parcela, só alfanuméricos, até 40 caracteres.
func Estabelecimento(norm string) string {
	if _, _, trecho, ok := Parcela(norm); ok {
		norm = strings.Replace(norm, trecho, " ", 1)
	}
	limpo := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return ' '
	}, norm)
	limpo = strings.Join(strings.Fields(limpo), " ")
	if utf8.RuneCountInString(limpo) > 40 {
		limpo = strings.TrimSpace(string([]rune(limpo)[:40]))
	}
	return limpo
}

const (
	TipoCompra        = "compra"
	TipoParcela       = "parcela"
	TipoEstorno       = "estorno"
	TipoPagamento     = "pagamento"
	TipoEncargo       = "encargo"
	TipoSaldoAnterior = "saldo_anterior"
)

func contem(s string, termos ...string) bool {
	for _, t := range termos {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}

// Tipo detectado, na ordem da tabela da RN-IMP-06. valor: + compra, − crédito.
func Tipo(norm string, valor int64) string {
	_, _, _, parcela := Parcela(norm)
	switch {
	case valor < 0 && contem(norm, "PAGAMENTO", "PAGTO", "PGTO"):
		return TipoPagamento
	case valor < 0:
		return TipoEstorno
	case contem(norm, "SALDO ANTERIOR"):
		return TipoSaldoAnterior
	case contem(norm, "JUROS", "IOF", "MULTA", "ENCARGO", "ANUIDADE", "TARIFA"):
		return TipoEncargo
	case parcela:
		return TipoParcela
	}
	return TipoCompra
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// HashArquivo: SHA-256 dos bytes (RN-IMP-02).
func HashArquivo(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Linha é uma transação lida do arquivo, já com sinal + compra / − crédito.
type Linha struct {
	Numero    int    // linha no arquivo (1 = primeira)
	Data      string // AAAA-MM-DD
	Descricao string
	Valor     int64
	FITID     string
}

// Impressoes calcula a impressão digital de cada linha (RN-IMP-07). Linhas
// idênticas no mesmo arquivo recebem ordinais diferentes.
func Impressoes(cartaoID int64, ls []Linha) []string {
	out := make([]string, len(ls))
	vistos := map[string]int{}
	for i, l := range ls {
		if l.FITID != "" {
			out[i] = sha(fmt.Sprintf("ofx|%d|%s", cartaoID, l.FITID))
			continue
		}
		chave := fmt.Sprintf("%s|%d|%s", l.Data, l.Valor, Normalizar(l.Descricao))
		vistos[chave]++
		out[i] = sha(fmt.Sprintf("%d|%s|%d", cartaoID, chave, vistos[chave]))
	}
	return out
}

// Decodificar converte para UTF-8. ISO-8859-1 quando configurado; se o arquivo
// dito UTF-8 não for válido, cai para Windows-1252 (comum em bancos).
func Decodificar(b []byte, codificacao string) string {
	b = []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
	switch {
	case codificacao == "iso-8859-1":
		s, _ := charmap.ISO8859_1.NewDecoder().Bytes(b)
		return string(s)
	case !utf8.Valid(b):
		s, _ := charmap.Windows1252.NewDecoder().Bytes(b)
		return string(s)
	}
	return string(b)
}
