package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrarDuasVezes(t *testing.T) {
	d, err := Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx := context.Background()
	if err := Migrar(ctx, d, ""); err != nil {
		t.Fatal(err)
	}
	if err := Migrar(ctx, d, ""); err != nil {
		t.Fatal(err)
	}
	var n int
	d.QueryRow(`SELECT COUNT(*) FROM categorias WHERE tipo='despesa'`).Scan(&n)
	if n != 18 {
		t.Errorf("categorias de despesa = %d; quer 18", n)
	}
}
