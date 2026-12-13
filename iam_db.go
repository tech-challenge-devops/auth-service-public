package main

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/rds/auth"
	"github.com/jackc/pgx/v4"
	"github.com/jackc/pgx/v4/stdlib"
)

// O token IAM só é exigido para ABRIR a conexão e vale 15 minutos. Recicla as
// conexões antes disso para que as novas sempre nasçam com um token válido.
const connMaxLifetime = 10 * time.Minute

// iamAuthEnabled diz se o serviço entra no banco com token IAM (role do pod,
// via IRSA) em vez de usuário e senha na DATABASE_URL.
func iamAuthEnabled() bool {
	return os.Getenv("DB_IAM_AUTH") == "true"
}

type iamSettings struct {
	Host, Port, Name, User, Region string
}

func iamSettingsFromEnv() (iamSettings, error) {
	s := iamSettings{
		Host:   os.Getenv("DB_HOST"),
		Port:   os.Getenv("DB_PORT"),
		Name:   os.Getenv("DB_NAME"),
		User:   os.Getenv("DB_USER"),
		Region: os.Getenv("AWS_REGION"),
	}
	if s.Port == "" {
		s.Port = "5432"
	}
	if s.Region == "" {
		s.Region = os.Getenv("AWS_DEFAULT_REGION")
	}
	if s.Host == "" || s.Name == "" || s.User == "" || s.Region == "" {
		return s, fmt.Errorf("com DB_IAM_AUTH=true defina DB_HOST, DB_NAME, DB_USER e AWS_REGION")
	}
	return s, nil
}

// connString não leva senha: o token entra em cada conexão (veja openIAMDB).
// O RDS exige SSL no login por token.
func (s iamSettings) connString() string {
	return fmt.Sprintf("host=%s port=%s dbname=%s user=%s sslmode=require", s.Host, s.Port, s.Name, s.User)
}

// openIAMDB abre o pool gerando um token novo a cada conexão nova.
func openIAMDB(ctx context.Context) (*sql.DB, error) {
	s, err := iamSettingsFromEnv()
	if err != nil {
		return nil, err
	}

	// Credenciais da role do pod (IRSA) pela cadeia padrão da AWS.
	awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(s.Region))
	if err != nil {
		return nil, fmt.Errorf("carregando credenciais AWS: %w", err)
	}

	connConfig, err := pgx.ParseConfig(s.connString())
	if err != nil {
		return nil, err
	}

	endpoint := net.JoinHostPort(s.Host, s.Port)
	beforeConnect := stdlib.OptionBeforeConnect(func(ctx context.Context, cc *pgx.ConnConfig) error {
		token, err := auth.BuildAuthToken(ctx, endpoint, s.Region, s.User, awsCfg.Credentials)
		if err != nil {
			return fmt.Errorf("gerando token IAM do banco: %w", err)
		}
		cc.Password = token
		return nil
	})

	db := stdlib.OpenDB(*connConfig, beforeConnect)
	db.SetConnMaxLifetime(connMaxLifetime)
	return db, nil
}
