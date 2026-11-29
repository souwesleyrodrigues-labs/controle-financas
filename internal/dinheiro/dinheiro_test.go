package dinheiro

import (
	"reflect"
	"testing"
)

func TestParseBRL(t *testing.T) {
	casos := map[string]int64{
		"1.234,56": 123456, "1234,5": 123450, "R$ 10": 1000, "-3,00": -300,
		"0,01": 1, "1.000.000,00": 100000000, ",5": 50,
	}
	for in, want := range casos {
		got, err := ParseBRL(in)
		if err != nil || got != want {
			t.Errorf("ParseBRL(%q) = %d, %v; quer %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "1,234", "1.2.3,4,5", "R$"} {
		if _, err := ParseBRL(in); err == nil {
			t.Errorf("ParseBRL(%q) deveria falhar", in)
		}
	}
}

func TestFormatBRL(t *testing.T) {
	casos := map[int64]string{123456: "R$ 1.234,56", 5: "R$ 0,05", -100000: "-R$ 1.000,00", 0: "R$ 0,00"}
	for in, want := range casos {
		if got := FormatBRL(in); got != want {
			t.Errorf("FormatBRL(%d) = %q; quer %q", in, got, want)
		}
	}
}

func TestMulRatio(t *testing.T) {
	if got := MulRatio(1001, 8, 10); got != 801 {
		t.Errorf("1001×8/10 = %d; quer 801", got)
	}
	if got := MulRatio(-1001, 8, 10); got != -801 {
		t.Errorf("-1001×8/10 = %d; quer -801", got)
	}
	if got := MediaInteira(400000, 6); got != 66667 {
		t.Errorf("média = %d; quer 66667", got)
	}
}

func TestRatear(t *testing.T) {
	if got := Ratear(10001, []int64{5000, 5000}); !reflect.DeepEqual(got, []int64{5001, 5000}) {
		t.Errorf("Ratear igualitária = %v", got)
	}
	if got := Ratear(10000, []int64{600000, 400000}); !reflect.DeepEqual(got, []int64{6000, 4000}) {
		t.Errorf("Ratear proporcional = %v", got)
	}
	got := Ratear(100, []int64{1, 1, 1})
	if got[0]+got[1]+got[2] != 100 || got[0] != 34 {
		t.Errorf("Ratear 3 partes = %v", got)
	}
}

func TestParcelar(t *testing.T) {
	if got := Parcelar(100000, 3); !reflect.DeepEqual(got, []int64{33334, 33333, 33333}) {
		t.Errorf("1000 em 3x = %v", got)
	}
	if got := Parcelar(120000, 6); !reflect.DeepEqual(got, []int64{20000, 20000, 20000, 20000, 20000, 20000}) {
		t.Errorf("1200 em 6x = %v", got)
	}
}
