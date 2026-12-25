# vms-gateway

Gateway REST do VMS. O serviço autentica sessões, aplica RBAC, limites de taxa e idempotência, e encaminha operações para `vms-database` e `vms-engine` por gRPC. O contrato das rotas públicas está em [api/openapi.yaml](api/openapi.yaml).

O Gateway não contém o Database nem o Engine. O Compose incluído inicia MySQL, migrações, Database e RabbitMQ; o Engine precisa estar disponível separadamente para as operações que dependem dele. A conversão de mídia pode ser iniciada com o perfil opcional `convert`.

## Atualização para v0.4.0

Aplique as migrações do Database até a versão 100 e instale o Database v0.4.0 antes de atualizar o Gateway. Esta versão usa o módulo público `github.com/macielcr7/vms-proto-go v0.4.0`. O perfil opcional `convert` permanece na versão v0.3.0.

- A consulta `GET /v1/system/video-performance` usa `dashboard.read`. Para uma instalação com um único Engine, configure a origem interna `ENGINE_METRICS_BASE_URL` em `.env.runtime` e aponte `GO2RTC_PROXY_TARGET_URL` para o go2rtc usado pelos players. Esses serviços são externos ao Compose incluído.
- A listagem `GET /v1/vms/streams?only_active=true` informa a reprodução da câmera dentro do escopo de `live.manage`. Várias sessões da mesma câmera podem compartilhar a mesma contagem de conexões.
- Em `/v1/system/video-reception`, o envio das medições WebRTC exige `live.manage` e a consulta do histórico por câmera exige `alerts.read`. Veja os limites em [ENVIRONMENT.md](ENVIRONMENT.md#desempenho-e-recepção-de-vídeo).
- Ao editar um DVR, envie `condominium_id` para atribuir o vínculo ou `clear_condominium: true` para removê-lo. Omitir ambos preserva o vínculo. A resposta HTTP 409 com `dvr_condominium_in_use` indica que o equipamento possui dados vinculados que impedem a transferência.

## Atualização para v0.3.0

Instale primeiro o Database v0.3.0 com as migrações aplicadas. As verificações de acesso e a consulta de cobertura usam os novos contratos. A rota de cobertura aceita até 500 observações por página. Mantenha os filtros ao seguir o cursor e descarte totais parciais em caso de truncamento.

## Executar com Docker Compose

São necessários Docker e Docker Compose, além de acesso à rede para baixar imagens e os repositórios públicos fixados em `compose.yaml`.

1. Copie o exemplo e preencha as variáveis obrigatórias:

   ```sh
   cp .env.example .env
   ```

   Defina valores não vazios e distintos para `JWT_SECRET` e `ENGINE_CALLBACK_SECRET`. Configure `MYSQL_PASSWORD`, `MYSQL_ROOT_PASSWORD` e `RABBITMQ_DEFAULT_PASS`. Preencha `MYSQL_DSN`, `MIGRATION_DATABASE_URL` e `RABBITMQ_URL` com os mesmos usuários e senhas definidos no arquivo. Com os nomes padrão `vms`, os formatos são:

   ```text
   MYSQL_DSN=vms:<senha_mysql>@tcp(mysql:3306)/vms?parseTime=true
   MIGRATION_DATABASE_URL=mysql://vms:<senha_mysql>@tcp(mysql:3306)/vms?multiStatements=true
   RABBITMQ_URL=amqp://vms:<senha_rabbitmq>@rabbitmq:5672/
   ```

   Substitua os marcadores, sem os sinais `<` e `>`. Para um ambiente local, senhas aleatórias alfanuméricas evitam problemas de escape nas URLs. O segredo de callback deve coincidir com o usado pelo Engine.

2. Inicie a stack:

   ```sh
   docker compose up --build -d
   curl http://127.0.0.1:8080/healthz
   curl http://127.0.0.1:8080/readyz
   ```

   A porta publicada pode ser alterada com `VMS_GATEWAY_HTTP_HOST_PORT`. O Compose só a publica em `127.0.0.1`. O `readyz` verifica a disponibilidade do Database; o Engine também pode ser exigido com `CHECK_ENGINE_READY=true`. Configure `ENGINE_GRPC_ADDR` com um endereço alcançável a partir do contêiner. O endereço padrão `vms-engine:50052` requer que esse nome exista na rede utilizada.

3. Para iniciar também o worker de conversão:

   ```sh
   docker compose --profile convert up --build -d
   ```

   Gateway e Convert compartilham o volume local de mídia. O Compose executa ambos com UID/GID `65532`; volumes preexistentes devem permitir escrita para esse usuário. O Compose é um exemplo de integração, sem Engine ou go2rtc incluídos. Para logins, provisione uma conta no Database conforme a documentação do próprio serviço.

O Compose usa `.env` para interpolar os valores declarados em `compose.yaml`; ele não repassa automaticamente todas as opções do arquivo ao Gateway. Para outras opções do processo, crie `.env.runtime` ou indique outro caminho em `VMS_GATEWAY_RUNTIME_ENV_FILE`. As entradas explícitas de `environment` no Compose prevalecem sobre o arquivo de runtime. Consulte [ENVIRONMENT.md](ENVIRONMENT.md) para defaults, storage, autenticação, roteamento e limites.

## Executar o processo diretamente

Com Go 1.25 ou posterior e os serviços gRPC disponíveis, exporte as variáveis no ambiente do processo e execute:

```sh
export JWT_SECRET='<segredo-jwt>'
export ENGINE_CALLBACK_SECRET='<segredo-compartilhado-com-engine>'
export DATABASE_GRPC_ADDR='localhost:50051'
export ENGINE_GRPC_ADDR='localhost:50052'
go run ./cmd/vms-gateway
```

Substitua os marcadores por segredos próprios. O processo não carrega `.env` automaticamente. `RABBITMQ_URL` é opcional fora do Compose: quando ausente, os publicadores e o worker de importação não se conectam. A importação assíncrona depende do broker, e a publicação de conversão manual é best-effort; uma conversão pode permanecer em `queued` sem mensagem publicada quando o broker está indisponível. O detalhe de RabbitMQ aparece em `/readyz`, sem por si só fazer a verificação falhar.

Para construir apenas a imagem do Gateway a partir deste repositório:

```sh
docker build -t vms-gateway:local .
```

A imagem inclui certificados CA e FFmpeg, expõe a porta 8080 e usa o usuário `65532:65532`. Para storage local, disponibilize `/data/media` com as permissões adequadas ou configure outro caminho.

## Desenvolvimento e verificação

```sh
go test ./...
go vet ./...
bash scripts/check_arch.sh
bash scripts/gen_openapi.sh
```

A geração usa `oapi-codegen` v2.5.1, a toolchain Go 1.25.14 e o contrato local `api/openapi.yaml`; o Go pode baixar essa versão da toolchain no primeiro uso. Os arquivos gerados ficam em `internal/infra/api/openapi`. O Gateway valida requests `/v1/` pelo contrato incorporado; probes e rotas internas ficam fora dessa validação.

O smoke de integração exige Docker Compose, Bash, `curl`, `jq` e utilitários comuns de shell:

```sh
bash scripts/smoke-gateway.sh
```

Ele cria um projeto e credenciais temporários, verifica autenticação, conversão e playback com Database e Convert, e remove os recursos do projeto ao terminar. O Engine não é necessário para esse teste.

O código segue a separação `internal/domain`, `internal/application`, `internal/infra` e `internal/app`. O binário de entrada fica em `cmd/vms-gateway`.
