#!/usr/bin/env bash
set -euo pipefail

root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root_dir"

for tool in docker curl jq od tr awk sed mktemp cmp head wc; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "Ferramenta obrigatória ausente ($tool)" >&2
    exit 1
  fi
done
docker compose version >/dev/null

random_hex() {
  od -An -N16 -tx1 /dev/urandom | tr -d '[:space:]'
}

project="vms-gateway-smoke-$(random_hex)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/vms-gateway-smoke.XXXXXXXX")"
env_file="$tmp_dir/empty.env"
headers="$tmp_dir/headers"
body="$tmp_dir/body"
artifact="$tmp_dir/artifact.mp4"
: > "$env_file"

export MYSQL_DATABASE=vms_smoke
export MYSQL_USER=smoke_user
export MYSQL_PASSWORD="$(random_hex)"
export MYSQL_ROOT_PASSWORD="$(random_hex)"
export MYSQL_DSN="${MYSQL_USER}:${MYSQL_PASSWORD}@tcp(mysql:3306)/${MYSQL_DATABASE}?parseTime=true"
export MIGRATION_DATABASE_URL="mysql://${MYSQL_USER}:${MYSQL_PASSWORD}@tcp(mysql:3306)/${MYSQL_DATABASE}?multiStatements=true"
export RABBITMQ_DEFAULT_USER=smoke_user
export RABBITMQ_DEFAULT_PASS="$(random_hex)"
export RABBITMQ_URL="amqp://${RABBITMQ_DEFAULT_USER}:${RABBITMQ_DEFAULT_PASS}@rabbitmq:5672/"
export JWT_SECRET="$(random_hex)$(random_hex)"
export ENGINE_CALLBACK_SECRET="$(random_hex)"
export DATABASE_GRPC_ADDR=vms-database:50051
export ENGINE_GRPC_ADDR=127.0.0.1:50052
export CHECK_ENGINE_READY=false
export VMS_GATEWAY_HTTP_HOST_PORT=0
export VMS_GATEWAY_RUNTIME_ENV_FILE="$env_file"
user_email='gateway-smoke@example.test'
user_password="$(random_hex)"

compose() {
  docker compose --project-name "$project" --env-file "$env_file" -f "$root_dir/compose.yaml" \
    --profile convert "$@"
}

cleanup() {
  local status=$?
  trap - EXIT
  if (( status != 0 )); then
    compose logs --tail=100 2>&1 | sed \
      -e "s/${MYSQL_PASSWORD}/[redacted]/g" \
      -e "s/${MYSQL_ROOT_PASSWORD}/[redacted]/g" \
      -e "s/${RABBITMQ_DEFAULT_PASS}/[redacted]/g" \
      -e "s/${JWT_SECRET}/[redacted]/g" \
      -e "s/${ENGINE_CALLBACK_SECRET}/[redacted]/g" \
      -e "s/${user_password}/[redacted]/g" >&2 || true
  fi
  if ! compose down --volumes --remove-orphans --rmi local >/dev/null 2>&1; then
    echo "Falha ao remover o projeto descartável $project" >&2
    status=1
  fi
  if ! rm -f -- "$env_file" "$headers" "$body" "$artifact" || ! rmdir -- "$tmp_dir"; then
    echo "Falha ao remover os arquivos temporários em $tmp_dir" >&2
    status=1
  fi
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

wait_for() {
  local description="$1" timeout="$2"
  shift 2
  local deadline=$((SECONDS + timeout))
  while (( SECONDS < deadline )); do
    if "$@" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "Tempo esgotado ao aguardar $description" >&2
  return 1
}

request() {
  local expected_status="$1" path="$2" status
  shift 2
  status="$(curl --disable --noproxy '*' --silent --show-error --max-time 5 \
    --dump-header "$headers" --output "$body" --write-out '%{http_code}' "$@" "$gateway_url$path")" ||
    return 1
  if [[ "$status" != "$expected_status" ]]; then
    echo "HTTP $status em $path (esperado $expected_status)" >&2
    return 1
  fi
}

gateway_ready() {
  request 200 /readyz &&
    jq -e '.status == "ready" and .details.rabbitmq == null' "$body"
}

mysql_exec() {
  compose exec -T mysql sh -c \
    'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --protocol=TCP --host=127.0.0.1 --user="$MYSQL_USER" --database="$MYSQL_DATABASE" --batch --skip-column-names --execute "$1"' _ "$1"
}

create_recording() {
  mysql_exec "
    INSERT INTO dvrs (name, ip_address, username, manufacturer, status)
    VALUES ('gateway-smoke-dvr', '192.0.2.1', 'smoke', 'dahua', 'inactive');
    SET @dvr_id = LAST_INSERT_ID();
    INSERT INTO cameras (dvr_id, channel, name, status, recording_enabled, streaming_enabled)
    VALUES (@dvr_id, 1, 'gateway-smoke-camera', 'inactive', FALSE, FALSE);
    SET @camera_id = LAST_INSERT_ID();
    INSERT INTO recordings (dvr_id, camera_id, file_name, file_path, duration, start_time, end_time, recording_type, status)
    VALUES (@dvr_id, @camera_id, 'gateway-smoke.dav', '$source_path', 1,
            '2026-03-07 12:00:00', '2026-03-07 12:00:01', 'manual', 'completed');
    SET @recording_id = LAST_INSERT_ID();
    UPDATE recordings SET root_recording_id = @recording_id WHERE id = @recording_id;
    SELECT @recording_id;"
}

recording_converted() {
  request 200 "$recording_endpoint" "${auth[@]}" &&
    jq -e --arg path "$artifact_path" \
      '.data.conversion_status == "completed" and .data.mp4_file_path == $path' "$body"
}

echo "Construindo Gateway, Database e Convert para o projeto descartável $project"
compose build migrate vms-database vms-gateway vms-convert
compose up --detach --no-build vms-gateway
gateway_address="$(compose port vms-gateway 8080)"
if [[ ! "$gateway_address" =~ ^127[.]0[.]0[.]1:[0-9]+$ ]]; then
  echo "O endereço do Gateway de teste não está em loopback" >&2
  exit 1
fi
gateway_url="http://$gateway_address"
wait_for 'Gateway e publisher RabbitMQ' 120 gateway_ready

echo 'Validando autenticação HTTP com uma conta provisionada no Database'
printf '%s\n' "$user_password" | compose run --rm --no-deps -T vms-database create-user \
  --email "$user_email" --name 'Gateway smoke' --role admin
request 401 /v1/auth/me
login_body="$(jq -nc --arg username "$user_email" --arg password "$user_password" '{$username, $password}')"
request 200 /v1/auth/login -H 'Content-Type: application/json' --data "$login_body"
token="$(jq -er '.access_token | strings | select(length > 0)' "$body")"
auth=(-H "Authorization: Bearer $token")
request 200 /v1/auth/me "${auth[@]}"
jq -e --arg email "$user_email" '.data.email == $email' "$body" >/dev/null

echo 'Criando mídia sintética e solicitando conversão pela API'
source_path='recordings/smoke/gateway-smoke.dav'
artifact_path='recordings/smoke/.conversion/1/gateway-smoke.mp4'
compose run --rm --no-deps -T --entrypoint /bin/sh vms-convert -eu -c '
  mkdir -p "/data/media/${1%/*}"
  ffmpeg -hide_banner -loglevel error -nostdin -f lavfi -i testsrc2=size=160x120:rate=10 \
    -t 1 -c:v mpeg4 -threads 1 -f matroska "/data/media/$1"
' _ "$source_path"
recording_id="$(create_recording)"
if [[ ! "$recording_id" =~ ^[1-9][0-9]*$ ]]; then
  echo 'Falha ao cadastrar a gravação sintética' >&2
  exit 1
fi
recording_endpoint="/v1/vms/recordings/$recording_id"
conversion_endpoint="$recording_endpoint/convert"
idempotency=(-H "Idempotency-Key: $(random_hex)")
request 202 "$conversion_endpoint" -X POST "${auth[@]}" "${idempotency[@]}"
queued_response="$(jq -ceS 'select(.data.conversion_status == "queued")' "$body")"

compose up --detach --no-deps --no-build vms-convert
wait_for 'conversão pelo worker e leitura dos metadados pela API' 120 recording_converted

echo 'Validando o replay idempotente depois que a gravação já está convertida'
request 202 "$conversion_endpoint" -X POST "${auth[@]}" "${idempotency[@]}"
if [[ "$(jq -ceS . "$body")" != "$queued_response" ]]; then
  echo 'O replay idempotente retornou uma resposta diferente da original' >&2
  exit 1
fi

echo 'Validando o MP4 autorizado e seu intervalo de bytes'
compose exec -T vms-convert ffprobe -v error -show_entries format=format_name \
  -of default=noprint_wrappers=1:nokey=1 "/data/media/$artifact_path" |
  awk 'index("," $0 ",", ",mp4,") { ok=1 } END { exit !ok }'
compose exec -T vms-convert cat "/data/media/$artifact_path" > "$artifact"
artifact_size="$(wc -c < "$artifact" | tr -d '[:space:]')"
request 401 "$recording_endpoint/playback"
request 200 "$recording_endpoint/playback" "${auth[@]}"
cmp -s "$artifact" "$body"
request 206 "$recording_endpoint/playback" "${auth[@]}" -H 'Range: bytes=0-31'
awk -v expected="bytes 0-31/$artifact_size" '
  tolower($1) == "content-range:" { sub(/\r$/, ""); ok = ($2 " " $3 == expected) }
  END { exit !ok }
' "$headers"
head -c 32 "$artifact" | cmp - "$body"

echo 'Smoke do Gateway passou'
