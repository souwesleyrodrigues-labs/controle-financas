package importacao

import (
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestNormalizarEEstabelecimento(t *testing.T) {
	n := Normalizar("  Padaria   São João - Parcela 2/6 ")
	if n != "PADARIA SAO JOAO - PARCELA 2/6" {
		t.Errorf("normalizar = %q", n)
	}
	if e := Estabelecimento(n); e != "PADARIA SAO JOAO" {
		t.Errorf("estabelecimento = %q", e)
	}
	if e := Estabelecimento(Normalizar("Supermercado Extraordinariamente Grande Ltda Filial 0042")); len(e) > 40 {
		t.Errorf("estabelecimento passou de 40: %q", e)
	}
}

func TestParcela(t *testing.T) {
	casos := map[string][2]int{
		"LOJA X PARC 03/10":      {3, 10},
		"LOJA X PARCELA 2 DE 6":  {2, 6},
		"MAGAZINE 04/12":         {4, 12},
		"NETSHOES - PARCELA 1/3": {1, 3},
	}
	for in, q := range casos {
		k, n, _, ok := Parcela(in)
		if !ok || k != q[0] || n != q[1] {
			t.Errorf("Parcela(%q) = %d/%d %v", in, k, n, ok)
		}
	}
	for _, in := range []string{"LOJA 7/3", "CAFE 1/1", "PARC 5/60", "UBER TRIP"} {
		if _, _, _, ok := Parcela(in); ok {
			t.Errorf("Parcela(%q) não deveria detectar", in)
		}
	}
}

func TestTipo(t *testing.T) {
	casos := []struct {
		desc string
		v    int64
		quer string
	}{
		{"PAGAMENTO RECEBIDO", -100000, TipoPagamento},
		{"ESTORNO DE COMPRA", -5000, TipoEstorno},
		{"SALDO ANTERIOR", 30000, TipoSaldoAnterior},
		{"IOF DE COMPRA INTERNACIONAL", 120, TipoEncargo},
		{"JUROS DE ATRASO", 4500, TipoEncargo},
		{"LOJA PARCELA 2/6", 20000, TipoParcela},
		{"IFOOD", 4590, TipoCompra},
	}
	for _, c := range casos {
		if got := Tipo(c.desc, c.v); got != c.quer {
			t.Errorf("Tipo(%q, %d) = %s; quer %s", c.desc, c.v, got, c.quer)
		}
	}
}

// Dois cafés iguais no mesmo dia geram impressões diferentes (RN-IMP-07).
func TestImpressoes(t *testing.T) {
	ls := []Linha{{Data: "2026-11-10", Descricao: "Café", Valor: 800}, {Data: "2026-11-10", Descricao: "CAFE", Valor: 800},
		{Data: "2026-11-10", Descricao: "x", Valor: 1, FITID: "abc"}}
	im := Impressoes(1, ls)
	if im[0] == im[1] || len(im[0]) != 64 {
		t.Errorf("impressões repetidas: %v", im)
	}
	if im2 := Impressoes(1, ls); im2[1] != im[1] || im2[2] != im[2] {
		t.Error("impressão não é determinística")
	}
	if Impressoes(2, ls)[2] == im[2] {
		t.Error("FITID deve depender do cartão")
	}
}

const csvNubank = "date,title,amount\n2026-11-02,Ifood *Restaurante,45.90\n2026-11-05,Magazine Luiza - Parcela 2/6,200.00\n" +
	"2026-11-08,Pagamento recebido,-1500.00\n2026-11-09,\"Estorno de Loja, X\",-30.00\nlinha quebrada\n"

func TestCSVNubank(t *testing.T) {
	p := SugerirLayout([]byte(csvNubank))
	if p.Modelo != "nubank" {
		t.Fatalf("nubank não reconhecido: %+v", p)
	}
	ls, erros := LerCSV([]byte(csvNubank), p.Layout)
	if len(ls) != 4 || len(erros) != 1 {
		t.Fatalf("linhas=%d erros=%v", len(ls), erros)
	}
	if ls[0].Valor != 4590 || ls[0].Data != "2026-11-02" || ls[2].Valor != -150000 || ls[3].Descricao != "Estorno de Loja, X" {
		t.Errorf("linhas = %+v", ls)
	}
}

func TestCSVBrasileiroLatin1(t *testing.T) {
	txt := "Extrato do cartão\nData;Descrição;Valor (R$)\n03/11/2026;Padaria São Jorge;1.234,56\n04/11/2026;Farmácia;-12,00\n"
	b, _ := charmap.ISO8859_1.NewEncoder().Bytes([]byte(txt))
	p := SugerirLayout(b)
	l := p.Layout
	if l.Delimitador != ";" || l.Codificacao != "iso-8859-1" || l.LinhasIgnorarInicio != 1 || !l.TemCabecalho ||
		l.ColunaData != 0 || l.ColunaDescricao != 1 || l.ColunaValor != 2 || l.SeparadorDecimal != "," || l.FormatoData != "DD/MM/AAAA" {
		t.Fatalf("layout sugerido = %+v", l)
	}
	ls, erros := LerCSV(b, l)
	if len(erros) != 0 || len(ls) != 2 || ls[0].Valor != 123456 || ls[0].Descricao != "Padaria São Jorge" {
		t.Errorf("linhas = %+v erros = %v", ls, erros)
	}
	l.SinalCompra = "negativo"
	if ls, _ := LerCSV(b, l); ls[1].Valor != 1200 {
		t.Errorf("sinal negativo: %+v", ls)
	}
}

const ofxSGML = `OFXHEADER:100
DATA:OFXSGML
CHARSET:1252
<OFX><CREDITCARDMSGSRSV1><CCSTMTTRNRS><CCSTMTRS><BANKTRANLIST>
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20261103120000[-3:BRT]<TRNAMT>-89.90<FITID>A1<MEMO>POSTO SHELL
</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261110<TRNAMT>1500,00<FITID>A2<NAME>PAGAMENTO
</STMTTRN>
</BANKTRANLIST></CCSTMTRS></CCSTMTTRNRS></CREDITCARDMSGSRSV1></OFX>`

func TestOFX(t *testing.T) {
	if !EhOFX([]byte(ofxSGML)) || EhOFX([]byte(csvNubank)) {
		t.Fatal("detecção de formato")
	}
	ls, erros := LerOFX([]byte(ofxSGML))
	if len(erros) != 0 || len(ls) != 2 {
		t.Fatalf("linhas=%+v erros=%v", ls, erros)
	}
	if ls[0].Valor != 8990 || ls[0].Data != "2026-11-03" || ls[0].FITID != "A1" || ls[0].Descricao != "POSTO SHELL" {
		t.Errorf("compra = %+v", ls[0])
	}
	if ls[1].Valor != -150000 || Tipo(Normalizar(ls[1].Descricao), ls[1].Valor) != TipoPagamento {
		t.Errorf("pagamento = %+v", ls[1])
	}
	xml := `<?xml version="1.0"?><OFX><BANKTRANLIST><STMTTRN><DTPOSTED>20261201</DTPOSTED><TRNAMT>-10.00</TRNAMT><FITID>X9</FITID><NAME>UBER</NAME></STMTTRN></BANKTRANLIST></OFX>`
	if ls, _ := LerOFX([]byte(xml)); len(ls) != 1 || ls[0].Valor != 1000 || ls[0].Descricao != "UBER" {
		t.Errorf("OFX XML = %+v", ls)
	}
}
