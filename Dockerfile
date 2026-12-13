# syntax=docker/dockerfile:1

# ---------- Etapa 1: compilação ----------
# Imagens do espelho público da AWS (mesmo conteúdo do Docker Hub, sem limite de pull anônimo).
FROM --platform=$BUILDPLATFORM public.ecr.aws/docker/library/golang:1.24-alpine AS build
ARG TARGETARCH
WORKDIR /src

# Dependências primeiro, para aproveitar o cache de camadas.
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/auth-service .

# ---------- Etapa 2: execução ----------
FROM public.ecr.aws/docker/library/alpine:3.20
RUN apk add --no-cache ca-certificates \
 && adduser -D -H -u 10001 app
WORKDIR /app
COPY --from=build /out/auth-service /usr/local/bin/auth-service
# Script do banco, usado pelo Job de inicialização no Kubernetes.
COPY db/ /app/db/

ENV PORT=8001
EXPOSE 8001
USER 10001
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/health" >/dev/null || exit 1
ENTRYPOINT ["auth-service"]
