package servico

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"financas/internal/auth"
	"financas/internal/relogio"
)

const validadeSessao = 30 * 24 * time.Hour

var (
	hashFicticio     string
	hashFicticioOnce sync.Once
)

type Usuario struct {
	ID            int64  `json:"id"`
	Nome          string `json:"nome"`
	Login         string `json:"login"`
	Cor           string `json:"cor"`
	ContaPadraoID *int64 `json:"conta_padrao_id"`
}

type Sessao struct {
	ID      int64
	Tipo    string
	Usuario Usuario
}

var ErrSemSessao = &Erro{http.StatusUnauthorized, "SEM_SESSAO", "Faça login para continuar.", nil}

func (s *Servico) Login(ctx context.Context, login, senha string) (string, Usuario, error) {
	agora := s.Rel.Agora()
	falha := &Erro{http.StatusUnauthorized, "LOGIN_INVALIDO", "Login ou senha incorretos.", nil}
	if s.Lim.Bloqueado(login, agora) {
		return "", Usuario{}, &Erro{429, "LOGIN_BLOQUEADO", "Muitas tentativas. Aguarde 15 minutos.", nil}
	}
	var u Usuario
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT id, nome, login, cor, conta_padrao_id, senha_hash FROM usuarios
		WHERE login = ? AND ativo = 1`, strings.TrimSpace(login)).Scan(&u.ID, &u.Nome, &u.Login, &u.Cor, &u.ContaPadraoID, &hash)
	if err != nil || !auth.ConferirSenha(hash, senha) {
		if err != nil {
			// custo equivalente para não revelar se o login existe
			hashFicticioOnce.Do(func() { hashFicticio, _ = auth.HashSenha("senha-ficticia-qualquer") })
			auth.ConferirSenha(hashFicticio, senha)
		}
		s.Lim.Falhou(login, agora)
		return "", Usuario{}, falha
	}
	s.Lim.Sucesso(login)
	token := auth.NovoToken()
	ag := relogio.Instante(agora)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sessoes (token_hash, usuario_id, tipo, criado_em, expira_em, ultimo_acesso_em)
		VALUES (?,?, 'usuario', ?,?,?)`, auth.HashToken(token), u.ID, ag, relogio.Instante(agora.Add(validadeSessao)), ag)
	return token, u, err
}

// ValidarSessao confere o token e renova a validade (deslizante).
func (s *Servico) ValidarSessao(ctx context.Context, token string) (Sessao, error) {
	if token == "" {
		return Sessao{}, ErrSemSessao
	}
	agora := s.Rel.Agora()
	var se Sessao
	var expira string
	err := s.DB.QueryRowContext(ctx, `SELECT s.id, s.tipo, s.expira_em, u.id, u.nome, u.login, u.cor, u.conta_padrao_id
		FROM sessoes s JOIN usuarios u ON u.id = s.usuario_id
		WHERE s.token_hash = ? AND s.revogada_em IS NULL AND u.ativo = 1`, auth.HashToken(token)).
		Scan(&se.ID, &se.Tipo, &expira, &se.Usuario.ID, &se.Usuario.Nome, &se.Usuario.Login, &se.Usuario.Cor, &se.Usuario.ContaPadraoID)
	if err != nil {
		return Sessao{}, ErrSemSessao
	}
	if t, _ := time.Parse(time.RFC3339, expira); agora.After(t) {
		return Sessao{}, ErrSemSessao
	}
	if se.Tipo == "usuario" {
		s.DB.ExecContext(ctx, `UPDATE sessoes SET ultimo_acesso_em=?, expira_em=? WHERE id=?`,
			relogio.Instante(agora), relogio.Instante(agora.Add(validadeSessao)), se.ID)
	}
	return se, nil
}

func (s *Servico) Logout(ctx context.Context, sessaoID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE sessoes SET revogada_em=? WHERE id=?`, s.agora(), sessaoID)
	return err
}

func (s *Servico) Usuarios(ctx context.Context) ([]Usuario, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, nome, login, cor, conta_padrao_id FROM usuarios WHERE ativo=1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Usuario{}
	for rows.Next() {
		var u Usuario
		if err := rows.Scan(&u.ID, &u.Nome, &u.Login, &u.Cor, &u.ContaPadraoID); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// TrocarSenha exige a senha atual e revoga as outras sessões (RN-AUT-04).
func (s *Servico) TrocarSenha(ctx context.Context, se Sessao, atual, nova string) error {
	v := validador{}
	v.checar(len([]rune(nova)) >= auth.SenhaMinima, "nova", "Mínimo de 10 caracteres.")
	if err := v.erro(); err != nil {
		return err
	}
	var hash string
	if err := s.DB.QueryRowContext(ctx, `SELECT senha_hash FROM usuarios WHERE id=?`, se.Usuario.ID).Scan(&hash); err != nil {
		return err
	}
	if !auth.ConferirSenha(hash, atual) {
		return errValidacao(map[string]string{"atual": "Senha atual incorreta."})
	}
	return s.DefinirSenha(ctx, se.Usuario.ID, nova, se.ID)
}

// DefinirSenha grava a senha e revoga as sessões do usuário, exceto manterSessao.
func (s *Servico) DefinirSenha(ctx context.Context, uid int64, nova string, manterSessao int64) error {
	if len([]rune(nova)) < auth.SenhaMinima {
		return errValidacao(map[string]string{"nova": "Mínimo de 10 caracteres."})
	}
	h, err := auth.HashSenha(nova)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE usuarios SET senha_hash=?, senha_alterada_em=?, atualizado_em=? WHERE id=?`,
			h, s.agora(), s.agora(), uid)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return errNaoEncontrado("Usuário")
		}
		_, err = tx.ExecContext(ctx, `UPDATE sessoes SET revogada_em=? WHERE usuario_id=? AND id<>? AND revogada_em IS NULL`,
			s.agora(), uid, manterSessao)
		return err
	})
}

func (s *Servico) UsuarioPorLogin(ctx context.Context, login string) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM usuarios WHERE login=?`, login).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNaoEncontrado("Usuário")
	}
	return id, err
}

// ---------- Inicialização (comando init) ----------

type DadosInit struct {
	NomeFamilia  string
	SenhaWesley  string
	SenhaMarilia string
	LoginWesley  string
	LoginMarilia string
}

var categoriasReceita = map[string][]string{
	"wesley":  {"Salário", "Freelancer de desenvolvimento", "Projetos extras", "Trabalhos eventuais", "Outras receitas"},
	"marilia": {"Salário", "Plantões médicos", "Preceptoria", "Consultas particulares", "Outras atividades médicas", "Outras receitas"},
}

// Inicializar cria família, usuários, contas e categorias de receita (DATABASE.md §6).
func (s *Servico) Inicializar(ctx context.Context, d DadosInit) error {
	if existe(ctx, s.DB, `SELECT 1 FROM familia`) {
		return errRegra("JA_INICIALIZADO", "A família já foi criada.")
	}
	for _, p := range []string{d.SenhaWesley, d.SenhaMarilia} {
		if len([]rune(p)) < auth.SenhaMinima {
			return errValidacao(map[string]string{"senha": "Mínimo de 10 caracteres."})
		}
	}
	hw, err := auth.HashSenha(d.SenhaWesley)
	if err != nil {
		return err
	}
	hm, err := auth.HashSenha(d.SenhaMarilia)
	if err != nil {
		return err
	}
	ag := s.agora()
	hoje := s.hoje().String()
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO familia (id, nome, criado_em, atualizado_em) VALUES (1,?,?,?)`, d.NomeFamilia, ag, ag); err != nil {
			return err
		}
		type pessoa struct {
			chave, nome, login, hash, cor, conta string
		}
		ps := []pessoa{
			{"wesley", "Wesley", d.LoginWesley, hw, "#0D9488", "Conta Wesley"},
			{"marilia", "Marília", d.LoginMarilia, hm, "#7C3AED", "Conta Marília"},
		}
		var primeiro int64
		for i, p := range ps {
			r, err := tx.ExecContext(ctx, `INSERT INTO usuarios (nome, login, senha_hash, cor, senha_alterada_em, criado_em, atualizado_em)
				VALUES (?,?,?,?,?,?,?)`, p.nome, p.login, p.hash, p.cor, ag, ag, ag)
			if err != nil {
				return err
			}
			uid, _ := r.LastInsertId()
			if i == 0 {
				primeiro = uid
			}
			r, err = tx.ExecContext(ctx, `INSERT INTO contas (nome, tipo, titular_usuario_id, data_saldo_inicial, criado_por, atualizado_por, criado_em, atualizado_em)
				VALUES (?, 'corrente', ?, ?, ?, ?, ?, ?)`, p.conta, uid, hoje, uid, uid, ag, ag)
			if err != nil {
				return err
			}
			cid, _ := r.LastInsertId()
			if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET conta_padrao_id=? WHERE id=?`, cid, uid); err != nil {
				return err
			}
			for ordem, nome := range categoriasReceita[p.chave] {
				if _, err := tx.ExecContext(ctx, `INSERT INTO categorias (nome, tipo, usuario_id, ordem, criado_em, atualizado_em)
					VALUES (?, 'receita', ?, ?, ?, ?)`, nome, uid, ordem+1, ag, ag); err != nil {
					return err
				}
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO contas (nome, tipo, data_saldo_inicial, criado_por, atualizado_por, criado_em, atualizado_em)
			VALUES ('Dinheiro', 'carteira', ?, ?, ?, ?, ?)`, hoje, primeiro, primeiro, ag, ag)
		return err
	})
}
