package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func setIAMEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DB_IAM_AUTH", "true")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "1")
	t.Setenv("DB_NAME", "auth_db")
	t.Setenv("DB_USER", "auth_app")
	t.Setenv("AWS_REGION", "us-east-1")
}

func TestIAMSettingsFromEnvExigeVariaveis(t *testing.T) {
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_NAME", "")
	t.Setenv("DB_USER", "")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	if _, err := iamSettingsFromEnv(); err == nil {
		t.Fatal("esperava erro sem DB_HOST/DB_NAME/DB_USER/AWS_REGION")
	}
}

func TestIAMConnStringSemSenhaComSSL(t *testing.T) {
	setIAMEnv(t)
	t.Setenv("DB_PORT", "")
	s, err := iamSettingsFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	got := s.connString()
	want := "host=127.0.0.1 port=5432 dbname=auth_db user=auth_app sslmode=require"
	if got != want {
		t.Fatalf("connString = %q, quero %q", got, want)
	}
	if strings.Contains(got, "password") {
		t.Fatal("a string de conexão não pode ter senha")
	}
}

func TestIAMAuthEnabled(t *testing.T) {
	t.Setenv("DB_IAM_AUTH", "")
	if iamAuthEnabled() {
		t.Fatal("desligado por padrão")
	}
	t.Setenv("DB_IAM_AUTH", "true")
	if !iamAuthEnabled() {
		t.Fatal("deveria estar ligado")
	}
}

// Com credenciais falsas o token é gerado localmente (sem rede); a conexão em si
// falha porque não há banco na porta 1, mas o erro tem que ser de conexão, não de token.
func TestIAMGeraTokenAntesDeConectar(t *testing.T) {
	setIAMEnv(t)
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAFAKEFAKEFAKEFAKE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fake-secret")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	db, err := openIAMDB(context.Background())
	if err != nil {
		t.Fatalf("openIAMDB: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = db.PingContext(ctx)
	if err == nil {
		t.Fatal("não deveria conseguir conectar na porta 1")
	}
	if strings.Contains(err.Error(), "gerando token IAM") {
		t.Fatalf("falhou na geração do token: %v", err)
	}
}
