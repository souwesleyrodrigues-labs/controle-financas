package servico

import (
	"testing"

	"financas/internal/importacao"
)

const nubankNov = `date,title,amount
2026-11-06,Padaria São Jorge,12.50
2026-11-10,Ifood *Restaurante,45.90
2026-11-20,Magazine Luiza - Parcela 1/3,100.00
2026-11-22,IOF de compra internacional,3.20
2026-11-25,Pagamento recebido,-500.00
2026-11-26,Estorno Loja X,-20.00
2026-11-27,Padaria São Jorge,12.50
`

const nubankDez = `date,title,amount
2026-11-20,Magazine Luiza - Parcela 2/3,100.00
2026-12-28,Padaria São Jorge,13.00
2026-11-06,Padaria São Jorge,12.50
`

func porDescricao(d ImportacaoDetalhe) map[string]TransacaoImportada {
	out := map[string]TransacaoImportada{}
	for _, t := range d.Transacoes {
		out[t.Data+" "+t.DescricaoOriginal] = t
	}
	return out
}

func TestImportacaoNubank(t *testing.T) {
	a := novoAmbiente(t, "2026-12-10")
	cid := a.cartaoA(t) // fecha 5, vence 12; controle desde 2026-11
	// lançado à mão antes de importar: deve ser conciliado, não duplicado
	if _, err := a.s.CriarCompra(a.ctx, a.wesley, CompraEntrada{CartaoID: cid, Descricao: "iFood", ValorTotalCentavos: 4590,
		DataCompra: "2026-11-09", CategoriaID: a.categoria(t, "Restaurantes e delivery")}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.s.Importar(a.ctx, a.wesley, cid, "", "nov.csv", []byte(nubankNov)); codigo(err) != "LAYOUT_AUSENTE" {
		t.Fatalf("sem layout: %v", err)
	}
	if err := a.s.SalvarLayout(a.ctx, a.wesley, cid, importacao.LayoutNubank); err != nil {
		t.Fatal(err)
	}
	d, err := a.s.Importar(a.ctx, a.wesley, cid, "", "nov.csv", []byte(nubankNov))
	if err != nil {
		t.Fatal(err)
	}
	if d.CompetenciaFatura != "2026-12" || len(d.Transacoes) != 7 {
		t.Fatalf("fatura=%s linhas=%d", d.CompetenciaFatura, len(d.Transacoes))
	}
	ts := porDescricao(d)
	tarifas := a.categoria(t, "Tarifas e encargos")
	checks := []struct {
		chave, tipo, situacao, decisao string
	}{
		{"2026-11-25 Pagamento recebido", "pagamento", "ignoravel", "ignorar"},
		{"2026-11-10 Ifood *Restaurante", "compra", "conciliavel", "conciliar"},
		{"2026-11-22 IOF de compra internacional", "encargo", "nova", "importar"},
		{"2026-11-20 Magazine Luiza - Parcela 1/3", "parcela", "nova", "importar"},
		{"2026-11-26 Estorno Loja X", "estorno", "nova", "importar"},
	}
	for _, c := range checks {
		x := ts[c.chave]
		if x.TipoDetectado != c.tipo || x.Situacao != c.situacao || x.Decisao != c.decisao {
			t.Errorf("%s: %s/%s/%s", c.chave, x.TipoDetectado, x.Situacao, x.Decisao)
		}
	}
	if iof := ts["2026-11-22 IOF de compra internacional"]; deref(iof.CategoriaFinalID) != tarifas {
		t.Errorf("IOF deveria ir para Tarifas e encargos")
	}
	if p := ts["2026-11-06 Padaria São Jorge"]; p.CategoriaSugeridaID != nil || p.Estabelecimento != "PADARIA SAO JORGE" {
		t.Errorf("padaria: %+v", p)
	}

	// caso de teste 9: mesmo arquivo em revisão devolve a mesma importação
	d2, err := a.s.Importar(a.ctx, a.wesley, cid, "", "copia.csv", []byte(nubankNov))
	if err != nil || d2.ID != d.ID {
		t.Fatalf("reenvio em revisão: %v id=%d", err, d2.ID)
	}

	// edição em lote: as duas padarias vão para Alimentação (vira regra aprendida)
	alim := a.categoria(t, "Alimentação")
	ids := []int64{ts["2026-11-06 Padaria São Jorge"].ID, ts["2026-11-27 Padaria São Jorge"].ID}
	if err := a.s.AtualizarTransacoes(a.ctx, a.wesley, d.ID, ids, EdicaoTransacao{CategoriaFinalID: &alim}); err != nil {
		t.Fatal(err)
	}
	importar := "importar"
	if err := a.s.AtualizarTransacoes(a.ctx, a.wesley, d.ID, []int64{ts["2026-11-25 Pagamento recebido"].ID},
		EdicaoTransacao{Decisao: &importar}); codigo(err) != "DECISAO_INVALIDA" {
		t.Errorf("importar pagamento: %v", err)
	}
	if _, err := a.s.ConfirmarImportacao(a.ctx, a.wesley, d.ID); err != nil {
		t.Fatal(err)
	}
	// fatura 2026-12: 12,50 ×2 + 45,90 (manual, conciliado) + 100 (parcela 1) + 3,20 − 20 = 154,10
	if v := a.somaGastos(t, "cartao_id=? AND competencia='2026-12'", cid); v != 15410 {
		t.Errorf("fatura dez = %d; quer 15410", v)
	}
	if v := a.somaGastos(t, "cartao_id=? AND competencia IN ('2027-01','2027-02')", cid); v != 20000 {
		t.Errorf("parcelas 2 e 3 = %d", v)
	}
	var n int
	a.s.DB.QueryRow(`SELECT COUNT(*) FROM compras_cartao WHERE valor_total_centavos=4590 AND excluido_em IS NULL`).Scan(&n)
	if n != 1 {
		t.Errorf("iFood duplicado: %d compras", n)
	}
	var regraCat int64
	a.s.DB.QueryRow(`SELECT categoria_id FROM regras_categorizacao WHERE padrao='PADARIA SAO JORGE' AND origem='aprendida'`).Scan(&regraCat)
	if regraCat != alim {
		t.Errorf("regra aprendida = %d", regraCat)
	}
	// caso de teste 9: confirmado, o mesmo arquivo é recusado
	if _, err := a.s.Importar(a.ctx, a.wesley, cid, "", "de novo.csv", []byte(nubankNov)); codigo(err) != "IMPORTACAO_DUPLICADA" {
		t.Errorf("arquivo repetido: %v", err)
	}

	// fatura seguinte: parcela 2/3 concilia com a compra criada; padaria sugerida e recorrente; linha repetida é duplicada
	e, err := a.s.Importar(a.ctx, a.wesley, cid, "", "dez.csv", []byte(nubankDez))
	if err != nil {
		t.Fatal(err)
	}
	ts = porDescricao(e)
	if e.CompetenciaFatura != "2027-01" {
		t.Errorf("fatura = %s", e.CompetenciaFatura)
	}
	if p := ts["2026-11-20 Magazine Luiza - Parcela 2/3"]; p.Decisao != "conciliar" || p.CompraConciliadaID == nil {
		t.Errorf("parcela 2/3 não conciliou: %+v", p)
	}
	pad := ts["2026-12-28 Padaria São Jorge"]
	if deref(pad.CategoriaSugeridaID) != alim || !pad.RecorrenteSugerido {
		t.Errorf("padaria: sugerida=%v recorrente=%v", pad.CategoriaSugeridaID, pad.RecorrenteSugerido)
	}
	if r := ts["2026-11-06 Padaria São Jorge"]; r.Situacao != "duplicada" {
		t.Errorf("linha já importada: %s", r.Situacao)
	}
	if _, err := a.s.ConfirmarImportacao(a.ctx, a.wesley, e.ID); err != nil {
		t.Fatal(err)
	}
	a.s.DB.QueryRow(`SELECT COUNT(*) FROM compras_cartao WHERE descricao LIKE 'Magazine%' AND excluido_em IS NULL`).Scan(&n)
	if n != 1 {
		t.Errorf("parcelado duplicado: %d compras", n)
	}
}

func TestImportacaoOFXETrocaDeFatura(t *testing.T) {
	a := novoAmbiente(t, "2026-12-10")
	cid := a.cartaoA(t)
	ofx := `OFXHEADER:100
<OFX><BANKTRANLIST>
<STMTTRN><DTPOSTED>20261103<TRNAMT>-89.90<FITID>S1<MEMO>POSTO SHELL
</STMTTRN>
<STMTTRN><DTPOSTED>20261104<TRNAMT>-89.90<FITID>S2<MEMO>POSTO SHELL
</STMTTRN>
</BANKTRANLIST></OFX>`
	d, err := a.s.Importar(a.ctx, a.wesley, cid, "2026-11", "santander.ofx", []byte(ofx))
	if err != nil {
		t.Fatal(err)
	}
	if d.Formato != "ofx" || len(d.Transacoes) != 2 || d.Resumo.ImportarCentavos != 17980 {
		t.Fatalf("ofx: %+v", d.Importacao)
	}
	if err := a.s.TrocarFatura(a.ctx, a.wesley, d.ID, "2026-12"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.s.ConfirmarImportacao(a.ctx, a.wesley, d.ID); err != nil {
		t.Fatal(err)
	}
	if v := a.somaGastos(t, "cartao_id=? AND competencia='2026-12'", cid); v != 17980 {
		t.Errorf("fatura após troca = %d", v)
	}
	// mesmo FITID em outro arquivo: duplicada
	outro := ofx + "\n"
	e, _ := a.s.Importar(a.ctx, a.wesley, cid, "", "outro.ofx", []byte(outro))
	if e.TotalDuplicadas != 2 || e.Resumo.ImportarQtd != 0 {
		t.Errorf("FITID repetido: duplicadas=%d importar=%d", e.TotalDuplicadas, e.Resumo.ImportarQtd)
	}
}
