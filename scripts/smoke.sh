#!/usr/bin/env bash
# 端到端冒烟：对已运行且已迁移的服务走一遍「看模板 → 建产品（复制物模型 + 产品参数）→ 登记设备 →
# 查看产品物模型 → 多实例上报与寻址校验 → 查最新/历史 → 收紧产品参数 → 改产品与设备 →
# 参数校验拒绝 → 删除约束 → 删除清理」。
#
# 用法：BASE_URL=http://localhost:8080 bash scripts/smoke.sh
# 依赖：curl 与 python（用于 JSON 断言）。
set -euo pipefail

BASE="${BASE_URL:-http://localhost:8080}"
PY="${PYTHON:-}"
if [ -z "$PY" ]; then
  if command -v python3 >/dev/null 2>&1; then PY=python3; elif command -v python >/dev/null 2>&1; then PY=python; else
    echo "smoke: 需要 python3 或 python" >&2; exit 1
  fi
fi

TMP="$(mktemp -d 2>/dev/null || { d="temp/smoke-$$"; mkdir -p "$d"; printf '%s' "$d"; })"
trap 'rm -rf "$TMP" 2>/dev/null || true' EXIT

req() {
  curl -fsS -H 'Content-Type: application/json' "$@"
}

# call <method> <path> <out-file> [data]：把响应体写入 out-file，把 HTTP 状态码打印到 stdout。
call() {
  local method="$1" path="$2" out="$3" data="${4:-}"
  if [ -n "$data" ]; then
    curl -sS -o "$out" -w '%{http_code}' -X "$method" -H 'Content-Type: application/json' "$BASE$path" -d "$data"
  else
    curl -sS -o "$out" -w '%{http_code}' -X "$method" -H 'Content-Type: application/json' "$BASE$path"
  fi
}

expect_code() {
  local want="$1" got="$2" what="$3" file="$4"
  if [ "$got" != "$want" ]; then
    echo "smoke: $what expected HTTP $want, got $got" >&2
    cat "$file" >&2 || true
    exit 1
  fi
}

expect_error() {
  local file="$1" want="$2"
  "$PY" -c 'import json,sys; b=json.load(open(sys.argv[1],encoding="utf-8")); c=(b.get("error") or {}).get("code"); assert c==sys.argv[2], b' "$file" "$want"
}

# wait_history <path> <out-file>：历史写入是业务提交后的异步动作，轮询等到有点返回（最多 5 秒）。
wait_history() {
  local path="$1" out="$2" i
  for i in 1 2 3 4 5 6 7 8 9 10; do
    if req "$BASE$path" -o "$out" 2>/dev/null && \
      "$PY" -c 'import json,sys; d=json.load(open(sys.argv[1],encoding="utf-8")); sys.exit(0 if d.get("points") else 1)' "$out"; then
      return 0
    fi
    sleep 0.5
  done
  echo "smoke: history not visible in time: $path" >&2
  return 1
}

echo "[1/15] healthz"
req "$BASE/healthz" -o "$TMP/health.json"

echo "[2/15] thing-model templates"
req "$BASE/api/v1/thing-model-templates" -o "$TMP/templates.json"

SUFFIX="$(date +%s)-$$"
# 历史查询必填时间范围（RFC3339）：覆盖服务端默认 observed_at=now 的前后浮动。
FROM_TS="$("$PY" -c 'import datetime;print((datetime.datetime.now(datetime.timezone.utc)-datetime.timedelta(hours=1)).strftime("%Y-%m-%dT%H:%M:%SZ"))')"
TO_TS="$("$PY" -c 'import datetime;print((datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(minutes=5)).strftime("%Y-%m-%dT%H:%M:%SZ"))')"
echo "[3/15] create env product + device"
req -X POST "$BASE/api/v1/products" \
  -d "{\"code\":\"smoke-env-$SUFFIX\",\"name\":\"Smoke Env\",\"templateId\":\"env_sensor\"}" \
  -o "$TMP/product_env.json"
PID_ENV="$("$PY" -c 'import json,sys;print(json.load(open(sys.argv[1],encoding="utf-8"))["product"]["id"])' "$TMP/product_env.json")"
req -X POST "$BASE/api/v1/devices" \
  -d "{\"productId\":$PID_ENV,\"name\":\"Smoke Sensor\",\"sn\":\"SMOKE-ENV-$SUFFIX\"}" -o "$TMP/device_env.json"
DID_ENV="$("$PY" -c 'import json,sys;print(json.load(open(sys.argv[1],encoding="utf-8"))["device"]["id"])' "$TMP/device_env.json")"

echo "[4/15] create screen product (params outputCount=2) + device"
req -X POST "$BASE/api/v1/products" \
  -d "{\"code\":\"smoke-screen-$SUFFIX\",\"name\":\"Smoke Screen\",\"templateId\":\"screen\",\"params\":{\"outputCount\":2,\"mediaFormats\":[\"image\",\"video\"]}}" \
  -o "$TMP/product_screen.json"
PID_SCREEN="$("$PY" -c 'import json,sys;print(json.load(open(sys.argv[1],encoding="utf-8"))["product"]["id"])' "$TMP/product_screen.json")"
req -X POST "$BASE/api/v1/devices" \
  -d "{\"productId\":$PID_SCREEN,\"name\":\"Smoke Display\",\"sn\":\"SMOKE-SCREEN-$SUFFIX\"}" -o "$TMP/device_screen.json"
DID_SCREEN="$("$PY" -c 'import json,sys;print(json.load(open(sys.argv[1],encoding="utf-8"))["device"]["id"])' "$TMP/device_screen.json")"

echo "[5/15] product thing models"
req "$BASE/api/v1/products/$PID_ENV/thing-model" -o "$TMP/model_env.json"
req "$BASE/api/v1/products/$PID_SCREEN/thing-model" -o "$TMP/model_screen.json"

echo "[6/15] report telemetry (env + multi-instance screen)"
req -X POST "$BASE/api/v1/devices/$DID_ENV/telemetry" \
  -d '{"items":[{"moduleInstance":"env_sensor","identifier":"temperature","value":23.5},{"moduleInstance":"device","identifier":"online","value":true}]}' \
  -o "$TMP/report_env.json"
req -X POST "$BASE/api/v1/devices/$DID_SCREEN/telemetry" \
  -d '{"items":[{"moduleInstance":"output:2","identifier":"screen_state","value":1},{"moduleInstance":"output:2","identifier":"brightness","value":80},{"moduleInstance":"device","identifier":"online","value":true}]}' \
  -o "$TMP/report_screen.json"

echo "[7/15] verify latest telemetry"
req "$BASE/api/v1/devices/$DID_ENV" -o "$TMP/detail_env.json"
req "$BASE/api/v1/devices/$DID_SCREEN" -o "$TMP/detail_screen.json"

echo "[8/15] reject non-canonical / out-of-range output instances, query output:2 history"
CODE="$(call POST "/api/v1/devices/$DID_SCREEN/telemetry" "$TMP/report_bad3.json" '{"items":[{"moduleInstance":"output:3","identifier":"brightness","value":80}]}')"
expect_code 400 "$CODE" "report output:3" "$TMP/report_bad3.json"
expect_error "$TMP/report_bad3.json" unknown_telemetry
CODE="$(call POST "/api/v1/devices/$DID_SCREEN/telemetry" "$TMP/report_bad01.json" '{"items":[{"moduleInstance":"output:01","identifier":"brightness","value":80}]}')"
expect_code 400 "$CODE" "report output:01" "$TMP/report_bad01.json"
expect_error "$TMP/report_bad01.json" unknown_telemetry
wait_history "/api/v1/devices/$DID_SCREEN/telemetry/history?moduleInstance=output:2&identifier=brightness&from=$FROM_TS&to=$TO_TS" "$TMP/history_output2.json"
CODE="$(call GET "/api/v1/devices/$DID_SCREEN/telemetry/history?moduleInstance=output:3&identifier=brightness&from=$FROM_TS&to=$TO_TS" "$TMP/history_bad3.json")"
expect_code 400 "$CODE" "history output:3" "$TMP/history_bad3.json"
expect_error "$TMP/history_bad3.json" unknown_telemetry

echo "[9/15] patch product params (shrink outputCount to 1) + product/device fields"
req -X PATCH "$BASE/api/v1/products/$PID_SCREEN" -d '{"params":{"outputCount":1,"mediaFormats":["image"]}}' -o "$TMP/product_screen_patched.json"
req -X PATCH "$BASE/api/v1/products/$PID_ENV" -d '{"name":"Smoke Env Renamed"}' -o "$TMP/product_env_patched.json"
req -X PATCH "$BASE/api/v1/devices/$DID_SCREEN" -d '{"name":"Smoke Display Renamed"}' -o "$TMP/device_screen_patched.json"
req -X PATCH "$BASE/api/v1/devices/$DID_ENV" \
  -d '{"name":"Smoke Sensor Renamed","lifecycleState":2}' -o "$TMP/device_env_patched.json"

echo "[10/15] output:2 rejected after shrink, output:1 accepted"
req "$BASE/api/v1/products/$PID_SCREEN/thing-model" -o "$TMP/model_screen_after.json"
CODE="$(call POST "/api/v1/devices/$DID_SCREEN/telemetry" "$TMP/report_after_bad2.json" '{"items":[{"moduleInstance":"output:2","identifier":"brightness","value":50}]}')"
expect_code 400 "$CODE" "report output:2 after shrink" "$TMP/report_after_bad2.json"
expect_error "$TMP/report_after_bad2.json" unknown_telemetry
req -X POST "$BASE/api/v1/devices/$DID_SCREEN/telemetry" \
  -d '{"items":[{"moduleInstance":"output:1","identifier":"brightness","value":50}]}' -o "$TMP/report_after_ok1.json"

echo "[11/15] reject invalid product params (patch + create)"
CODE="$(call PATCH "/api/v1/products/$PID_SCREEN" "$TMP/patch_bad_params.json" '{"params":{"outputCount":9}}')"
expect_code 400 "$CODE" "patch outputCount=9" "$TMP/patch_bad_params.json"
expect_error "$TMP/patch_bad_params.json" invalid_request
CODE="$(call POST "/api/v1/products" "$TMP/create_bad_params.json" "{\"code\":\"smoke-bad-$SUFFIX\",\"name\":\"Smoke Bad\",\"templateId\":\"screen\",\"params\":{\"outputCount\":9}}")"
expect_code 400 "$CODE" "create with outputCount=9" "$TMP/create_bad_params.json"
expect_error "$TMP/create_bad_params.json" invalid_request

echo "[12/15] query env telemetry history (raw + 5m downsample)"
wait_history "/api/v1/devices/$DID_ENV/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=$FROM_TS&to=$TO_TS" "$TMP/history_env.json"
req "$BASE/api/v1/devices/$DID_ENV/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=$FROM_TS&to=$TO_TS&interval=5m" -o "$TMP/history_env_5m.json"

echo "[13/15] assert responses"
"$PY" - "$TMP" <<'PYEOF'
import json, os, sys

tmp = sys.argv[1]

def load(name):
    with open(os.path.join(tmp, name), encoding="utf-8") as f:
        return json.load(f)

assert load("health.json").get("status") == "ok"

templates = load("templates.json").get("templates") or []
by_id = {t.get("id"): t for t in templates}
assert "env_sensor" in by_id and "screen" in by_id, list(by_id)
screen_tpl = by_id["screen"]
tpl_param_keys = [p.get("key") for p in screen_tpl.get("productParams") or []]
assert tpl_param_keys == ["outputCount", "mediaFormats"], tpl_param_keys
tpl_tel = {(t["moduleInstance"], t["identifier"]) for t in screen_tpl.get("telemetry") or []}
assert ("output:1", "brightness") in tpl_tel and ("output:1", "screen_state") in tpl_tel, tpl_tel

product_env = load("product_env.json")["product"]
product_screen = load("product_screen.json")["product"]
device_env = load("device_env.json")["device"]
device_screen = load("device_screen.json")["device"]
assert product_env["modelId"] == product_env["code"]
assert product_env.get("params") == {}, product_env.get("params")
assert product_screen["modelId"] == product_screen["code"]
assert product_screen.get("params") == {"outputCount": 2, "mediaFormats": ["image", "video"]}, product_screen.get("params")
assert device_env["productId"] == product_env["id"] and device_env["modelId"] == product_env["code"]
assert device_screen["productId"] == product_screen["id"] and device_screen["modelId"] == product_screen["code"]

model_env = load("model_env.json")["model"]
assert model_env["id"] == product_env["code"]
assert {m["moduleId"] for m in model_env["modules"]} == {"device", "env_sensor"}, model_env["modules"]
for mod in model_env["modules"]:
    assert mod["expandedInstances"] == [mod["moduleId"]], mod

model_screen = load("model_screen.json")["model"]
assert model_screen["id"] == product_screen["code"]
mods = {m["moduleId"]: m for m in model_screen["modules"]}
assert set(mods) == {"device", "output"}, list(mods)
out_mod = mods["output"]
assert out_mod["instances"]["kind"] == "PRODUCT_COUNT" and out_mod["instances"]["countSource"] == "outputCount", out_mod["instances"]
assert out_mod["expandedInstances"] == ["output:1", "output:2"], out_mod["expandedInstances"]
params_def = {p["key"]: p for p in model_screen["productParams"]}
assert params_def["outputCount"]["dataType"] == "int32" and params_def["outputCount"]["default"] == 1, params_def
assert params_def["outputCount"]["specs"]["min"] == 1 and params_def["outputCount"]["specs"]["max"] == 4
assert params_def["mediaFormats"]["dataType"] == "array" and params_def["mediaFormats"]["specs"]["minSize"] == 1
media_prop = next(p for p in out_mod["properties"] if p["identifier"] == "media_formats")
assert media_prop["valueSource"] == "product_params" and media_prop["paramKey"] == "mediaFormats", media_prop
brightness = next(t for t in out_mod["telemetry"] if t["identifier"] == "brightness")
assert brightness["dataType"] == "int32" and brightness["unit"] == "%" and brightness["history"]["mode"] == 1, brightness
actions = model_screen["actionCard"]["actions"]
assert [a["key"] for a in actions] == ["screenOn", "screenOff"], actions
assert [a["priority"] for a in actions] == [10, 20]
assert all(a["service"] == "output.set_screen_state" and a["waitForSuccess"] is False for a in actions), actions

assert load("report_env.json").get("stored") == 2, load("report_env.json")
assert load("report_screen.json").get("stored") == 3, load("report_screen.json")

latest_env = {(v["moduleInstance"], v["identifier"]): v["value"] for v in load("detail_env.json").get("latestTelemetry") or []}
assert latest_env.get(("env_sensor", "temperature")) == 23.5, latest_env
assert latest_env.get(("device", "online")) is True, latest_env
latest_screen = {(v["moduleInstance"], v["identifier"]): v["value"] for v in load("detail_screen.json").get("latestTelemetry") or []}
assert latest_screen.get(("output:2", "brightness")) == 80, latest_screen
assert latest_screen.get(("output:2", "screen_state")) == 1, latest_screen
assert latest_screen.get(("device", "online")) is True, latest_screen

assert load("report_after_ok1.json").get("stored") == 1, load("report_after_ok1.json")
model_after = {m["moduleId"]: m for m in load("model_screen_after.json")["model"]["modules"]}
assert model_after["output"]["expandedInstances"] == ["output:1"], model_after["output"]["expandedInstances"]

screen_patched = load("product_screen_patched.json")["product"]
assert screen_patched["params"] == {"outputCount": 1, "mediaFormats": ["image"]}, screen_patched
env_patched = load("product_env_patched.json")["product"]
assert env_patched["name"] == "Smoke Env Renamed" and env_patched["modelId"] == product_env["code"], env_patched
assert load("device_screen_patched.json")["device"]["name"] == "Smoke Display Renamed"
device_patched = load("device_env_patched.json")["device"]
assert device_patched["name"] == "Smoke Sensor Renamed" and device_patched["lifecycleState"] == 2, device_patched

hist2 = load("history_output2.json")
assert hist2.get("interval") == "raw" and hist2.get("dataType") == "int32", hist2
assert hist2.get("moduleInstance") == "output:2" and hist2.get("identifier") == "brightness", hist2
pts2 = hist2.get("points") or []
assert any(p.get("value") == 80 for p in pts2), pts2

hist_env = load("history_env.json")
assert hist_env.get("interval") == "raw" and hist_env.get("dataType") == "double" and hist_env.get("unit") == "°C", hist_env
pts_env = hist_env.get("points") or []
assert any(p.get("value") == 23.5 for p in pts_env), pts_env

hist_5m = load("history_env_5m.json")
assert hist_5m.get("interval") == "5m" and hist_5m.get("identifier") == "temperature", hist_5m
buckets = hist_5m.get("points") or []
bucket = next((p for p in buckets if p.get("avg") == 23.5), None)
assert bucket is not None and bucket.get("min") == 23.5 and bucket.get("max") == 23.5, buckets
assert "value" not in bucket, bucket
print("smoke assertions OK: env=%s screen=%s output:2 latest=%s" % (product_env["id"], product_screen["id"], latest_screen))
PYEOF

echo "[14/15] delete referenced product -> expect 409 conflict"
CODE="$(call DELETE "/api/v1/products/$PID_ENV" "$TMP/delete_conflict.json")"
expect_code 409 "$CODE" "delete referenced product" "$TMP/delete_conflict.json"
expect_error "$TMP/delete_conflict.json" conflict

echo "[15/15] delete devices + products -> 204, deleted device -> 404"
for pair in "$DID_ENV:$PID_ENV:env" "$DID_SCREEN:$PID_SCREEN:screen"; do
  did="${pair%%:*}"; rest="${pair#*:}"; pid="${rest%%:*}"; tag="${rest#*:}"
  CODE="$(call DELETE "/api/v1/devices/$did" "$TMP/delete_device_$tag.out")"
  expect_code 204 "$CODE" "delete device $tag" "$TMP/delete_device_$tag.out"
  CODE="$(call DELETE "/api/v1/products/$pid" "$TMP/delete_product_$tag.out")"
  expect_code 204 "$CODE" "delete product $tag" "$TMP/delete_product_$tag.out"
done
CODE="$(call GET "/api/v1/devices/$DID_ENV" "$TMP/deleted_device.json")"
expect_code 404 "$CODE" "get deleted device" "$TMP/deleted_device.json"
expect_error "$TMP/deleted_device.json" device_not_found

echo "smoke OK: full CRUD + thing model contract + multi-instance addressing + telemetry history passed"
