# auth-service (Go)

Este é o serviço de autenticação do projeto ToggleMaster. Ele é responsável por criar e validar chaves de API.

## 📦 Pré-requisitos (Local)

* [Go](https://go.dev/doc/install) (versão 1.21 ou superior)
* [PostgreSQL](https://www.postgresql.org/download/) (rodando localmente ou em um contêiner Docker)

## 🚀 Rodando Localmente

1.  **Clone o repositório** e entre na pasta `auth-service`.

2.  **Prepare o Banco de Dados:**
    * Crie um banco de dados no seu PostgreSQL (ex: `auth_db`).
    * Execute o script `db/init.sql` para criar a tabela `api_keys`:
        ```bash
        psql -U seu_usuario -d auth_db -f db/init.sql
        ```

3.  **Configure as Variáveis de Ambiente:**
    Crie um arquivo chamado `.env` na raiz desta pasta (`auth-service/`) com o seguinte conteúdo:
    ```.env
    # String de conexão do seu banco de dados PostgreSQL
    DATABASE_URL="postgres://SEU_USUARIO:SUA_SENHA@localhost:5432/auth_db"
    
    # Porta que o serviço irá rodar
    PORT="8001"
    
    # Chave mestra para criar novas chaves de API
    MASTER_KEY="admin-secreto-123"
    ```

4.  **Instale as Dependências:**
    ```bash
    go mod tidy
    ```

5.  **Inicie o Serviço:**
    ```bash
    go run .
    ```
    O servidor estará rodando em `http://localhost:8001`.

## 🧪 Testando os Endpoints

Você pode usar `curl` ou Postman.

**1. Verifique a Saúde (Health Check):**
```bash
curl http://localhost:8001/health
```

Saída esperada: `{"status":"ok"}`

**2. Crie uma nova Chave de API (requer a MASTER_KEY):**

```bash
curl -X POST http://localhost:8001/admin/keys \
-H "Content-Type: application/json" \
-H "Authorization: Bearer admin-secreto-123" \
-d '{"name": "meu-primeiro-servico"}'
``` 

Saída esperada (A SUA CHAVE SERÁ DIFERENTE):

```json
{
  "name": "meu-primeiro-servico",
  "key": "tm_key_a1b2c3d4...",
  "message": "Guarde esta chave com segurança! Você não poderá vê-la novamente."
}
```

**3. Valide a Chave que você acabou de criar: (Substitua tm_key_... pela chave exata que você recebeu no passo anterior)**

```bash
curl http://localhost:8001/validate \
-H "Authorization: Bearer tm_key_a1b2c3d4..."
```

Saída esperada: `{"message":"Chave válida"}`

**4. Teste uma Chave Inválida:**

```bash
curl http://localhost:8001/validate \
-H "Authorization: Bearer chave-errada-123"
```

Saída esperada: `Chave de API inválida ou inativa`

## Kubernetes (`k8s/`)

Manifestos para implantar o `auth-service` no EKS:

| Arquivo | Conteúdo |
|---|---|
| `namespace.yaml` | Namespace `auth` |
| `serviceaccount.yaml` | ServiceAccount do pod |
| `configmap.yaml` | Variáveis não sensíveis (`PORT`) |
| `secret.yaml` | Variáveis sensíveis em base64 (`MASTER_KEY`) — **placeholders** |
| `deployment.yaml` | Deployment com imagem do ECR, requests/limits e probes em `/health` |
| `service.yaml` | Service `ClusterIP` na porta 8001 |
| `ingress.yaml` | Rota `/auth` no Nginx Ingress |
| `kustomization.yaml` | Aplica tudo de uma vez |

Antes de aplicar:

1. Troque `123456789012` pelo ID da sua conta AWS na imagem (`deployment.yaml`).
2. Preencha o `secret.yaml` com os valores reais (saídas do Terraform), em base64:
   `echo -n 'valor' | base64`. Não faça commit dos valores reais.

```bash
kubectl apply -k k8s/overlays/dev
kubectl -n auth get pods,svc,ingress
```

## 🐳 Docker

Imagem multi-stage (compilação separada da execução), rodando como usuário sem
privilégios (UID 10001) e com `HEALTHCHECK` em `/health`.

```bash
docker build -t auth-service .
docker run --rm -p 8001:8001 --env-file .env auth-service
```

Para subir o ecossistema inteiro (5 serviços + bancos), use o `docker-compose.yml`
do repositório raiz do projeto.

## ☸️ Kubernetes

Os manifestos usam Kustomize com **base + overlays por ambiente** (namespace `auth`):

```
k8s/
  base/                  manifestos comuns a todos os ambientes
  overlays/dev|hml|prd/  o que muda por ambiente: role IRSA, filas/hosts e tag da imagem
```

```bash
# troque a tag da imagem no overlay (newTag) e aplique o ambiente desejado
kubectl apply -k k8s/overlays/dev   # ou hml / prd
```

Para ver o resultado sem aplicar: `kubectl kustomize k8s/overlays/hml`. Nos
overlays `hml` e `prd`, confira os hosts do banco/Redis (o sufixo gerado pela
AWS vem do `terraform output` de cada ambiente). Não faça commit de segredos reais.

O `db-init-job.yaml` cria a tabela `api_keys` no RDS (o banco fica em subnet
privada, então o script roda de dentro do cluster).

## Deploy e destroy pelo GitHub Actions

`.github/workflows/k8s-deploy.yml` roda manualmente (Actions → *Kubernetes
(deploy / destroy)*), escolhendo o ambiente (`dev`, `hml`, `prd`) e a ação:

- **deploy**: aplica o overlay `k8s/overlays/<ambiente>`, ajustando a imagem para a do ECR da conta (tag
  escolhida, `latest` por padrão) e a role IRSA pela do ambiente, gera o Secret
  a partir do secret `K8S_SECRET_ENV` do GitHub Environment e roda
  `kubectl apply -k`, esperando o rollout.
- **destroy**: exige a confirmação `destroy-<ambiente>` e roda
  `kubectl delete -k`, apagando também o namespace `auth`.

Cadastre no repositório `AWS_ACCESS_KEY_ID` e `AWS_SECRET_ACCESS_KEY` (e
`AWS_SESSION_TOKEN` no AWS Academy) e, em *Settings → Environments* de cada
ambiente, o secret `K8S_SECRET_ENV` (uma linha `CHAVE=valor` por chave do
`k8s/base/secret.yaml`). Opcionais: a variável `K8S_CONFIG_ENV` (substitui o
ConfigMap) e `EKS_CLUSTER_NAME` (padrão `tech-challenge-eks-<ambiente>`). Sem
`K8S_SECRET_ENV`, o deploy mantém o Secret que já está no cluster.

Com o domínio do `terraform-eks-infra`, o serviço responde em
`https://api.<ambiente>.techchallenge.cloud` (em prd,
`https://api.techchallenge.cloud`), no mesmo caminho do Ingress.

Pela linha de comando:

```bash
kubectl delete -k k8s/overlays/dev
```

## Banco por role (IAM)

O serviço e o Job `db-init` entram no PostgreSQL com um token IAM gerado pela role do pod (IRSA), sem senha:
`DB_IAM_AUTH=true`, `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER` e `AWS_REGION` ficam no ConfigMap. O usuário
`auth_app` é criado pelo Terraform (terraform-eks-infra, Job `rds-iam-user`) com `GRANT rds_iam`, e a role
`togglemaster-<ambiente>-auth-service` tem `rds-db:connect` só nele. Local, sem IAM: defina `DATABASE_URL`.
