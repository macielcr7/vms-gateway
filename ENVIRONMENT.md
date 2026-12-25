# Environment: `vms-gateway`

Este documento descreve as variáveis de ambiente do `vms-gateway` com base no loader real em `internal/config/config.go`, nos consumers auxiliares de observabilidade e nos fluxos ativos do runtime.

## Fontes de configuração

O processo lê variáveis de ambiente e não carrega arquivos `.env` sozinho.
No `compose.yaml`, `.env` fornece valores para interpolação; `.env.runtime`,
quando existe, fornece opções adicionais ao processo. As variáveis declaradas em
`environment` no Compose prevalecem sobre `.env.runtime`, incluindo segredos,
endereços gRPC, `RABBITMQ_URL`, porta e storage local. É possível alterar o
caminho do arquivo de runtime com `VMS_GATEWAY_RUNTIME_ENV_FILE`.

As opções de conexão e credenciais da stack Compose são descritas no [README](README.md).

## Regras rápidas

- `JWT_SECRET` e `ENGINE_CALLBACK_SECRET` são obrigatórios em qualquer ambiente e não podem ser vazios ou conter apenas espaços.
- `JWT_SECRET_PREVIOUS` e `JWT_SECRET_PREVIOUS_ACCEPT_UNTIL` sempre andam juntos.
- `LIVE_STREAM_PLAYER_URL_SECRET` cai para `JWT_SECRET` quando vazio.
- Quando `GATEWAY_ENGINE_DISCOVERY_ENABLED=true`, entram em jogo também `KUBECONFIG` e `CLUSTER_DOMAIN` fora do cluster.
- Quando `OTEL_ENABLED=true`, a SDK Go também respeita as variáveis padrão `OTEL_EXPORTER_OTLP_*`.
- Os valores de rate limit em `.env.example` são baseline local/dev; em staging e produção, configure `RATE_LIMIT_RPS_*` e `RATE_LIMIT_BURST_*` conforme o tráfego.

## Core Runtime

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `PORT` | Opcional | `8080` | Porta HTTP pública do gateway. |
| `LOG_LEVEL` | Opcional | `info` | Nível de log do processo. |
| `OTEL_ENABLED` | Opcional | `false` | Liga tracing OpenTelemetry no serviço. |
| `HTTP_STACK` | Opcional | `gin` | Implementação HTTP selecionada no bootstrap atual. |
| `HTTP_MAX_BODY_BYTES` | Opcional | `1048576` | Teto em bytes para corpos recebidos em `/v1/`, `/internal/v1/`, `/healthz`, `/readyz` e `/metrics`. |
| `HTTP_MAX_IMPORT_BYTES` | Opcional | `4194304` | Teto em bytes para `POST` em `/v1/database/cameras/import-jobs`, `/v1/database/dvrs/import-jobs` e `/v1/vms/dvrs/import-jobs`. |
| `HTTP_BODY_READ_TIMEOUT` | Opcional | `5s` | Prazo de leitura do corpo nessas rotas, em formato de duração Go. |
| `DATABASE_GRPC_ADDR` | Opcional | `vms-database:50051` | Endereço gRPC do `vms-database`. |
| `ENGINE_GRPC_ADDR` | Opcional | `vms-engine:50052` | Endereço gRPC base do `vms-engine` no modo `single`. |
| `ENGINE_METRICS_BASE_URL` | Opcional | vazio | Origem HTTP ou HTTPS de um único Engine. O Gateway acrescenta `/metrics`. Sem valor ou fora do modo `single`, a coleta fica desligada. |
| `GRPC_DIAL_TIMEOUT_SECONDS` | Opcional | `3` | Timeout de criação de conexões gRPC. |
| `RABBITMQ_URL` | Opcional no processo; obrigatória no Compose incluído | vazio | URL AMQP para publicadores de conversão e importação e para o worker de importação. |
| `RABBITMQ_RECONNECT_DELAY` | Opcional | `2s` | Intervalo entre tentativas de reconexão ao RabbitMQ. |

O gateway aplica os tetos antes da validação OpenAPI e da autenticação. Corpos acima do teto recebem `413` com `payload_too_large`. Se a leitura exceder o prazo, o gateway responde `408`. Valores não positivos usam o padrão. Esses limites se aplicam apenas à leitura do pedido. O proxy `/go2rtc/` tem seu próprio fluxo.

Quando `RABBITMQ_URL` está vazia, não há tentativa de conexão nem processamento
de importação assíncrona. `/readyz` informa o publisher indisponível nos detalhes,
mas a indisponibilidade do RabbitMQ não altera por si só o status de readiness.
A publicação de conversão manual é best-effort: uma solicitação pode permanecer
em `queued` sem mensagem publicada se o broker estiver ausente ou desconectado.

## Desempenho e recepção de vídeo

Com `ENGINE_METRICS_BASE_URL` configurada, cada processo do Gateway lê `/metrics` no início e aguarda 10 segundos após cada tentativa. A origem deve apontar diretamente para um Engine. O cliente não segue redirecionamentos e limita a resposta a 128 KiB e 2 segundos. Uma falha ou leitura com 30 segundos de idade marca a série como indisponível sem criar pontos artificiais.

O endpoint `GET /v1/system/video-performance` serve até 90 pontos dos últimos 15 minutos em memória. Reiniciar o Gateway limpa o histórico. Se o tempo de atividade ou um contador acumulado recuar, a próxima leitura inicia uma nova série. Réplicas do Gateway mantêm séries independentes. Sessões de condomínio recebem `scoped` sem amostras globais.

A resposta inclui `data.playback` com o total de conexões de reprodução na última coleta, sua origem e horário. O contador mede players. Duas abas da mesma pessoa podem gerar duas conexões. Em modo `single`, o Gateway lê `/api/streams` diretamente na origem de `GO2RTC_PROXY_TARGET_URL`, de forma independente do Engine. Não há consulta externa no caminho da requisição do painel. A leitura tem limite de 2 MiB, 2 segundos, 4.096 streams e 8.192 consumidores analisados. O intervalo entre leituras é de 10 segundos. O Gateway mantém em memória apenas identificadores de DVR e câmera, totais, horários e indicadores de classificação. Uma leitura parcial informa um limite inferior. Se a coleta falhar ou estiver defasada em 30 segundos, o número fica indisponível.

Com `ENGINE_LIVE_OUTPUT_MODE=mjpeg`, a contagem também vem do go2rtc. O Engine mede a conexão que alimenta o go2rtc, que pode distribuir a mesma origem a vários players. Os totais globais ficam ocultos para contas de condomínio.

Em `GET /v1/vms/streams?only_active=true`, a permissão `live.manage` permite consultar `items[].playback` nas sessões do escopo autorizado. O Gateway usa a mesma coleta e guarda a contagem por par DVR e câmera. Duas sessões da mesma câmera compartilham a contagem. Evite somar as duas linhas. A listagem com `only_active=false` omite esses dados.

- `ready` informa as conexões em `observed_at`. Com zero conexões, `without_viewers_since` indica o início das leituras consecutivas sem espectadores, limitado à criação da sessão. Uma interrupção de 20 segundos entre leituras reinicia a contagem de tempo.
- `partial` informa apenas um limite inferior positivo. Uma classificação incompleta sem conexões confirmadas fica `unavailable`.
- `unavailable` também indica câmera ausente, coleta sem produtor e sem conexões confirmadas, leitura antiga ou anterior à sessão ou à troca de perfil. No modo `kubernetes` a coleta local fica desabilitada.

O diagnóstico mede as conexões de reprodução da câmera inteira. Uma leitura sem espectadores não identifica o motivo da ausência nem encerra sessões.

A recepção WebRTC é consultada em `GET /v1/system/video-reception?camera_id=42&days=7`, com períodos de 1, 7 ou 30 dias. Os totais ficam no Database. Cada período inclui a hora UTC em andamento e as horas anteriores até o limite de 24, 168 ou 720 horas. O histórico soma os navegadores por perfil. Não some percentuais horários para estimar a perda do período.

`POST /v1/system/video-reception` recebe até 64 janelas por lote, no máximo uma por sessão. Cada janela cobre 4 a 20 segundos e 100 a 1.000.000 de pacotes. O relógio pode adiantar até 5 segundos ou atrasar até 45 segundos. O campo `data.accepted` conta as janelas efetivamente salvas. Um reenvio pode retornar zero. Aplique as migrações do Database até a versão 100 para incluir os índices por DVR e atualize o Database antes do Gateway e do Admin.

## Orçamentos por processo

| Variável | Padrão | Função |
| --- | --- | --- |
| `VMS_BATCH_WORKERS` | `8` | Máximo de workers por lote. O contrato aceita até 100 itens. Repetições equivalentes por câmera ou sessão executam uma vez. |
| `VMS_BATCH_START_LIMIT` / `VMS_BATCH_CONTROL_LIMIT` | `32` / `8` | Capacidade compartilhada por pod para operações de início e para heartbeat/stop, respectivamente. |
| `VMS_BATCH_PER_DVR_LIMIT` | `2` | Operações de início simultâneas para o mesmo DVR por pod. |
| `DATABASE_RPC_TIMEOUT` / `ENGINE_RPC_TIMEOUT` | `5s` / `10s` | Prazos máximos das RPCs. Um prazo menor aplicado pelo chamador tem prioridade. |
| `VMS_STATUS_WRITE_TIMEOUT` / `IDEMPOTENCY_WRITE_TIMEOUT` | `2s` / `2s` | Prazo das últimas escritas de status e idempotência, inclusive após cancelamento do cliente. |
| `LIVE_STREAM_FENCED_STOPS_ENABLED` | `true` | Ativa a reconciliação e as paradas live que consultam as sessões durante a transição no Engine. Use `false` durante atualização escalonada até todos os serviços participantes suportarem o protocolo. |
| `HTTP_DRAIN_DELAY` / `HTTP_SHUTDOWN_TIMEOUT` | `3s` / `25s` | Tempo para propagar a retirada de readiness e orçamento total para encerrar o servidor HTTP. |
| `RATE_LIMIT_KEY_TTL_SECONDS` / `RATE_LIMIT_MAX_KEYS` | `300` / `10000` | TTL de inatividade e teto de chaves por limitador. |
| `RBAC_CACHE_MAX_ENTRIES` | `1024` | Máximo de papéis mantidos no cache local de permissões. |
| `TRUSTED_PROXY_CIDRS` | vazio | Lista de redes dos proxies que podem encaminhar o IP do cliente, separada por vírgula. Por padrão, vale o IP da conexão. |
| `AUTH_ADMISSION_RPS` / `AUTH_ADMISSION_BURST` | `100` / `200` | Controle adicional antes da consulta de sessão ao Database, após verificar o token localmente. |

## Geração e transferências de mídia

| Variável | Padrão | Função |
| --- | --- | --- |
| `MEDIA_FFMPEG_MAX_CONCURRENT` / `MEDIA_FFMPEG_MAX_QUEUED` | `2` / `4` | Trabalhos de geração admitidos e fila por pod. Fila zero aplica rejeição imediata quando todos os slots estão em uso. |
| `MEDIA_FFMPEG_QUEUE_TIMEOUT` / `MEDIA_GENERATION_TIMEOUT` | `2s` / `2m` | Tempo máximo de espera por slot e orçamento de preparação, geração e publicação. |
| `MEDIA_GENERATION_MAX_INPUT_BYTES` | `536870912` | Tamanho máximo da origem aceita por trabalho. |
| `MEDIA_GENERATION_MAX_OUTPUT_BYTES` | `134217728` | Tamanho máximo por artefato ou exportação. |
| `MEDIA_GENERATION_MAX_TEMP_BYTES` | `805306368` | Reserva máxima de disco temporário por trabalho, incluindo origem e saídas intermediárias. |
| `MEDIA_GENERATION_TEMP_DIR` | temporários do SO | Pasta de trabalho. Em Kubernetes, o Gateway usa um `emptyDir` limitado. |
| `MEDIA_EVIDENCE_RETENTION` | `720h` | Idade máxima para download de evidências geradas. Configure expiração de objetos no mesmo horizonte. |
| `MEDIA_LIVE_HTTP_MAX_CONCURRENT` / `MEDIA_WEBSOCKET_MAX_CONCURRENT` / `MEDIA_PLAYBACK_MAX_CONCURRENT` | `64` / `64` / `32` | Capacidades independentes por pod. |
| `MEDIA_UPSTREAM_HEADERS_TIMEOUT` | `5s` | Prazo para receber cabeçalhos do go2rtc. |
| `MEDIA_HTTP_IDLE_TIMEOUT` / `MEDIA_WEBSOCKET_IDLE_TIMEOUT` | `30s` / `2m` | Janela de inatividade. Transferências com tráfego em progresso continuam após a janela inicial. |

Para o perfil S3, dê ao Gateway leitura das origens e leitura, gravação e remoção em `<MEDIA_PREFIX>/evidence/s3/`. Configure o lifecycle de objetos desse prefixo com a retenção aprovada para evidências. Dimensione o espaço temporário do pod para o produto dos slots de FFmpeg pela reserva máxima de cada trabalho.

Na atualização escalonada do protocolo live, pause a reconciliação com `LIVE_STREAM_FENCED_STOPS_ENABLED=false`, atualize o Database e o Engine e substitua todas as réplicas antigas do Gateway antes de reativar a opção. A pausa conserva os marcadores vencidos para a próxima reconciliação.

## Engine Routing And Drain

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `ENGINE_ROUTING_MODE` | Opcional | `single` | Modo de roteamento: `single` ou `kubernetes`. |
| `ENGINE_ROUTING_HASH_VERSION` | Opcional | `fnv1a-v1` | Hash de seleção do candidato inicial. Use a mesma versão (`fnv1a-v1` ou `sha256-v2`) no Gateway e no Scheduler. |
| `ENGINE_DRAINING_ENGINE_IDS` | Opcional | vazio | Lista CSV de `engine_id` drenadas para novas alocações. |
| `ENGINE_DRAINING_POD_NAMES` | Opcional | vazio | Lista CSV de pods drenados para novas alocações. |
| `ENGINE_DRAINING_CONFIG_CACHE_SECONDS` | Opcional | `30` | TTL do cache local do overlay dinâmico de drain. |
| `GATEWAY_ENGINE_DISCOVERY_ENABLED` | Opcional | `false` | Liga descoberta de réplicas ready em Kubernetes. |
| `GATEWAY_ENGINE_REROUTE_ON_CONFLICT_ENABLED` | Opcional | `false` | Permite reroute automático após `ownership_conflict`. |
| `ENGINE_HEADLESS_SERVICE` | Opcional | `vms-engine-headless` | Service headless usado na descoberta Kubernetes. |
| `ENGINE_NAMESPACE` | Opcional | `POD_NAMESPACE` ou `default` | Namespace usado para descoberta de engines. |
| `ENGINE_DISCOVERY_RESYNC_SECONDS` | Opcional | `1800` | Intervalo de resync da descoberta Kubernetes. |
| `ENGINE_ROUTING_RETRY_MAX` | Opcional | `1` | Quantidade máxima de tentativas de reroute. |
| `CHECK_ENGINE_READY` | Opcional | `false` | Exige readiness do engine antes de algumas operações. |
| `ENGINE_CALLBACK_SECRET` | Obrigatória | sem default | Segredo compartilhado com o `vms-engine` para callbacks internos. |

A alteração da versão do hash requer rollout coordenado com o Scheduler.

## Conflict Alerts

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `ENGINE_CONFLICT_ALERT_ENABLED` | Opcional | `true` | Gera alerta operacional para storm de conflito de ownership. |
| `ENGINE_CONFLICT_ALERT_THRESHOLD` | Opcional | `5` | Quantidade de conflitos para disparar o alerta. |
| `ENGINE_CONFLICT_ALERT_WINDOW_SECONDS` | Opcional | `60` | Janela de observação dos conflitos. |
| `ENGINE_CONFLICT_ALERT_COOLDOWN_SECONDS` | Opcional | `300` | Janela mínima antes de alertar de novo. |

## Auth, JWT And Sessions

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `JWT_SECRET` | Obrigatória | sem default | Chave usada para assinar access tokens. |
| `JWT_SECRET_PREVIOUS` | Condicional | vazio | Segredo anterior aceito durante rotação manual controlada. |
| `JWT_SECRET_PREVIOUS_ACCEPT_UNTIL` | Condicional | vazio | Timestamp RFC3339 UTC que encerra a aceitação do segredo anterior. |
| `ACCESS_TOKEN_TTL_SECONDS` | Opcional | `900` | TTL dos access tokens em segundos. |
| `REFRESH_TOKEN_TTL_SECONDS` | Opcional | `604800` | TTL dos refresh tokens em segundos. |
| `AUTH_ACCESS_COOKIE_NAME` / `AUTH_REFRESH_COOKIE_NAME` | Opcional | `vms_admin_access_token` / `vms_admin_refresh_token` | Nomes dos cookies de sessão. |
| `AUTH_COOKIE_DOMAIN` / `AUTH_COOKIE_PATH` | Opcional | vazio / `/` | Domínio e caminho dos cookies. |
| `AUTH_COOKIE_SECURE` / `AUTH_COOKIE_SAMESITE` | Opcional | `false` / `Lax` | Flags de segurança e política SameSite dos cookies. |
| `AUTH_LOCKOUT_ENABLED` | Opcional | `true` | Liga a política distribuída de lockout de login. |
| `AUTH_LOCKOUT_THRESHOLD` | Opcional | `5` | Falhas antes de disparar lockout. |
| `AUTH_LOCKOUT_WINDOW_SECONDS` | Opcional | `300` | Janela de observação das falhas de login. |
| `AUTH_LOCKOUT_BASE_SECONDS` | Opcional | `60` | Duração base do lockout. |
| `AUTH_LOCKOUT_MAX_SECONDS` | Opcional | `1800` | Teto da duração do lockout. |
| `AUTH_SSO_OIDC_ENABLED` | Opcional | `false` | Liga o provider OIDC bootstrap por ambiente. Esse provider serve como fallback/seed quando ainda não houver configuração persistida no banco. |
| `AUTH_SSO_OIDC_PROVIDER_ID` | Opcional | `oidc` | Identificador público do provider bootstrap exibido na API/UI. |
| `AUTH_SSO_OIDC_PROVIDER_NAME` | Opcional | `Entrar com SSO` | Rótulo do botão do provider bootstrap no `admin-ui`. |
| `AUTH_SSO_OIDC_ISSUER_URL` | Condicional | vazio | URL do issuer OIDC usada em discovery pelo provider bootstrap. |
| `AUTH_SSO_OIDC_CLIENT_ID` | Condicional | vazio | Client ID do aplicativo registrado no IdP para o provider bootstrap. |
| `AUTH_SSO_OIDC_CLIENT_SECRET` | Condicional | vazio | Client secret do aplicativo registrado no IdP para o provider bootstrap. |
| `AUTH_SSO_OIDC_REDIRECT_URL` | Condicional | vazio | Callback absoluto do provider bootstrap, por exemplo `https://gateway.example.com/v1/auth/sso/oidc/callback`. |
| `AUTH_SSO_OIDC_SCOPES` | Opcional | `openid,profile,email` | Lista CSV de scopes do provider bootstrap. Providers persistidos usam a própria configuração salva em `identity_providers`. |
| `AUTH_SSO_STATE_COOKIE_NAME` | Opcional | `vms_admin_sso_state` | Cookie HttpOnly temporário usado no handshake de estado do SSO. |
| `AUTH_SSO_STATE_TTL_SECONDS` | Opcional | `300` | TTL do cookie temporário do handshake SSO. |
| `RBAC_CACHE_TTL_SECONDS` | Opcional | `300` | TTL do cache local de permissões/roles. |

## Rate Limit And Idempotency

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `RATE_LIMIT_ENABLED` | Opcional | `true` | Liga o rate limit HTTP do gateway. |
| `RATE_LIMIT_RPS_PUBLIC` | Obrigatória em produção | `2` | RPS para rotas públicas genéricas. `healthz` e `readyz` não passam por esse limiter. O valor versionado é conservador e serve como baseline local/dev. |
| `RATE_LIMIT_BURST_PUBLIC` | Obrigatória em produção | `5` | Burst para rotas públicas genéricas. Em produção, ajuste junto com `RATE_LIMIT_RPS_PUBLIC`. |
| `RATE_LIMIT_RPS_AUTH` | Obrigatória em produção | `10` | RPS para fluxos de autenticação e rotas autenticadas. Login usa chave `username+ip`; refresh usa `refresh_token hash + ip`; rotas autenticadas usam `route + session/user`. O valor versionado é baseline local/dev. |
| `RATE_LIMIT_BURST_AUTH` | Obrigatória em produção | `20` | Burst para fluxos de autenticação e rotas autenticadas. Em produção, ajuste junto com `RATE_LIMIT_RPS_AUTH`. |
| `RATE_LIMIT_RPS_MEDIA_PUBLIC` | Obrigatória em produção | `30` | RPS para acesso público assinado de mídia. Cobre a URL de player e o proxy `/go2rtc/*`, com chave por `route + session_id + ip` quando a sessão está disponível. |
| `RATE_LIMIT_BURST_MEDIA_PUBLIC` | Obrigatória em produção | `60` | Burst para acesso público assinado de mídia. Em produção, ajuste junto com `RATE_LIMIT_RPS_MEDIA_PUBLIC`. |
| `IDEMPOTENCY_TTL_SECONDS` | Opcional | `604800` | TTL das chaves de idempotência persistidas pelo gateway. |

## VMS Operations, Replay And Live

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `VMS_OP_TIMEOUT_PER_CAMERA_SECONDS` | Opcional | `10` | Timeout por câmera em operações batch. |
| `VMS_OP_TIMEOUT_GLOBAL_SECONDS` | Opcional | `30` | Timeout global da operação VMS. |
| `VMS_OP_TIMEOUT_LIVE_START_SECONDS` | Opcional | `8` | Limite de `StartLive` por câmera após a criação da sessão, compartilhado com o fallback de perfil e sujeito ao prazo global e ao cancelamento do chamador. |
| `REPLAY_MAX_RANGE_CACHE_TTL_SECONDS` | Opcional | `60` | TTL do cache local de `replay.max_range_seconds`. |
| `DOWNLOAD_TIME_MAX_RANGE_SECONDS` | Opcional | `3600` | Fallback de janela máxima quando `system_config` falha. |
| `LIVE_STREAM_SESSION_TTL_SECONDS` | Opcional | `90` | TTL da sessão explícita de live no banco. |
| `LIVE_STREAM_PLAYER_URL_SECRET` | Opcional | `JWT_SECRET` | Segredo usado para assinar URL temporária do player. |
| `LIVE_STREAM_PLAYER_URL_TTL_SECONDS` | Opcional | `300` | TTL da URL temporária do player. |
| `LIVE_STREAM_CLEANUP_INTERVAL_SECONDS` | Opcional | `30` | Frequência do cleanup de sessões expiradas. |
| `LIVE_STREAM_CLEANUP_BATCH_SIZE` | Opcional | `100` | Quantidade máxima por ciclo de cleanup. |
| `RECORDING_FAILOVER_AUTO_CONTINUE_ENABLED` | Opcional | `true` | Liga a continuação automática de gravação após falha recuperável. |
| `RECORDING_FAILOVER_AUTO_CONTINUE_MIN_SECONDS` | Opcional | `15` | Tempo remanescente mínimo para abrir um novo segmento. |

## Media And Frontend Integration

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `MEDIA_STORAGE_DRIVER` | Opcional | `local` | Driver padrão de mídia. |
| `MEDIA_PLAYBACK_STORAGE_DRIVER` | Opcional | valor de `MEDIA_STORAGE_DRIVER` | Driver de playback MP4 e da origem e do destino da geração de evidências (`local` ou `s3`). |
| `MEDIA_BASE_PATH` | Opcional | `/data/media` | Raiz local usada para playback e inspeção de arquivos. |
| `MEDIA_BUCKET` | Condicional | vazio | Bucket S3 usado no playback remoto; necessário quando o driver de playback é `s3`. |
| `MEDIA_PREFIX` | Opcional | vazio | Prefixo dos objetos, igual ao usado pelo conversor. |
| `AWS_REGION` | Condicional | cadeia padrão da AWS | Região do bucket. |
| `AWS_S3_ENDPOINT` | Opcional | endpoint AWS | Endpoint S3 compatível, quando necessário. |
| `AWS_S3_FORCE_PATH_STYLE` | Opcional | `false` | Usa URLs path-style para serviços S3 compatíveis. |
| `MEDIA_FFMPEG_BIN` | Opcional | `ffmpeg` | Binário usado para gerar snapshots PNG a partir de MP4 reproduzível. |
| `MEDIA_CLIP_TIMEOUT_SECONDS` | Opcional | `30` | Timeout máximo por geração de clip MP4 no gateway. |
| `MEDIA_CLIP_MAX_DURATION_SECONDS` | Opcional | `300` | Duração máxima, em segundos, para clips sob demanda. |
| `MEDIA_SNAPSHOT_TIMEOUT_SECONDS` | Opcional | `10` | Timeout máximo por captura de snapshot no gateway. |
| `GO2RTC_PUBLIC_BASE_URL` | Opcional | vazio | Base pública do player quando nao houver proxy same-origin em `/go2rtc`. O caminho recomendado e deixar vazio e publicar o player pelo proprio gateway. |
| `GO2RTC_PROXY_TARGET_URL` | Opcional | `http://go2rtc:1984` | Target interno para o proxy do go2rtc. Nao deve ser exposto publicamente por padrao. |
| `CORS_ALLOWED_ORIGINS` | Opcional | vazio | Lista CSV de origins permitidas no CORS. |
| `LIVE_PLAYER_FRAME_ANCESTORS` | Opcional | vazio | Lista CSV usada na política de embedding do player. |

## Kubernetes-Only Overrides

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `POD_NAMESPACE` | Opcional | `default` | Namespace inferido quando `ENGINE_NAMESPACE` não é definido. |
| `KUBECONFIG` | Condicional | vazio | Kubeconfig usado fora do cluster quando discovery está ligado. |
| `CLUSTER_DOMAIN` | Opcional | `cluster.local` | Sufixo DNS do cluster para compor endereços de pod/service. |

## Notas operacionais

- `ENGINE_CALLBACK_SECRET` deve ser idêntico no `vms-gateway` e no `vms-engine`.
- O Compose incluído não inicia o Engine; configure um endpoint alcançável pelo contêiner quando precisar de operações VMS.
- Ajuste `RATE_LIMIT_RPS_PUBLIC`, `RATE_LIMIT_BURST_PUBLIC`, `RATE_LIMIT_RPS_AUTH`, `RATE_LIMIT_BURST_AUTH`, `RATE_LIMIT_RPS_MEDIA_PUBLIC` e `RATE_LIMIT_BURST_MEDIA_PUBLIC` ao tráfego de produção.
- O modo `kubernetes` exige RBAC e descoberta operacional corretos; em dev local o padrão continua sendo `single`.

## Provedores de identidade e seleção de DVRs

No Compose, as opções adicionais do processo ficam em `.env.runtime`.

| Variável | Uso | Padrão | Descrição |
| --- | --- | --- | --- |
| `AUTH_SSO_OIDC_ALLOWED_EMAIL_DOMAINS` | Opcional | vazio | Domínios exatos separados por vírgula para o provedor de ambiente. Sem domínios, prepare o primeiro vínculo pelo identificador externo no painel. Com domínios, a associação automática exige e-mail verificado e uma única conta ativa correspondente. |
| `AUTH_SSO_OIDC_TRUSTED_HOSTS` | Opcional | vazio | Lista de destinos HTTPS internos do provedor autorizados para descoberta e autenticação. Separe por vírgula e inclua a porta se diferente de 443, como `sso.intra.example:8443`. A exceção é por nome e porta, sem curingas. Inclua também destinos internos distintos anunciados pelo emissor. A verificação do certificado permanece ativa. |
| `AUTH_SSO_PUBLIC_ORIGIN` | Recomendada em produção | vazio | Origem pública do Admin UI, incluindo o esquema e eventual porta, sem caminho. O gateway valida os retornos cadastrados pelo painel contra essa origem. Se omitida, compara o host e a porta da requisição, preservados pelos proxies do projeto. |
| `VMS_AUTOMATIC_DVR_IDS` | Opcional | vazio | IDs positivos de DVR separados por vírgula para a pré-carga e a recuperação automática de lives. Em branco, inclui todos os DVRs elegíveis. |
