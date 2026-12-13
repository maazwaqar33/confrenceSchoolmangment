#!/usr/bin/env bash
set -euo pipefail
umask 077
state=${PHASE0_STATE_DIR:?Set PHASE0_STATE_DIR to the native media lab state}
state=$(cd -- "$state" && pwd)
media=$(cd -- "$(dirname -- "$0")/../../feasibility/media" && pwd)
nginx=${NGINX_BIN:-nginx}
livekit=${LIVEKIT_BIN:-livekit-server}
[[ -f "$state/livekit.yaml" && -f "$state/gateway.crt" && -f "$state/gateway.key" ]]
livekit_config="$state/livekit.yaml"
if [[ ${PHASE6_EXPLICIT_ROOMS:-0} == 1 ]]; then
    if grep -Eq '^room:' "$livekit_config"; then
        echo 'Set room.auto_create to false in the existing LiveKit configuration and omit PHASE6_EXPLICIT_ROOMS.' >&2
        exit 2
    fi
    { cat "$livekit_config"; printf '\nroom:\n  auto_create: false\n'; } > "$state/livekit-explicit-rooms.yaml"
    livekit_config="$state/livekit-explicit-rooms.yaml"
fi

{
    printf 'worker_processes 1;\npid nginx.pid;\nerror_log stderr crit;\nevents {}\nhttp {\n'
    printf 'client_body_temp_path body;\nproxy_temp_path proxy;\nfastcgi_temp_path fastcgi;\nuwsgi_temp_path uwsgi;\nscgi_temp_path scgi;\n'
    sed -e 's/listen 8443 ssl;/listen 127.0.0.1:18443 ssl;/' \
        -e 's|/lab/gateway|gateway|g' -e 's|/dev/stderr|error.log|' \
        -e 's/livekit:7880/127.0.0.1:17880/' "$media/nginx.conf"
    printf '}\n'
} > "$state/nginx-native.conf"
"$nginx" -p "$state/" -c "$state/nginx-native.conf" -t

children=()
cleanup() {
    if (( ${#children[@]} )); then
        kill "${children[@]}" 2>/dev/null || true
        wait "${children[@]}" 2>/dev/null || true
    fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
"$livekit" --bind 127.0.0.1 --config "$livekit_config" &
children+=("$!")
"$nginx" -p "$state/" -c "$state/nginx-native.conf" -g 'daemon off;' &
children+=("$!")
wait -n "${children[@]}"
