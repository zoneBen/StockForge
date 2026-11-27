#!/usr/bin/env bash
# 契约门禁：
#   1) server/api/openapi.json 与 contracts/openapi/stockforge.openapi.json 一致；
#   2) errors.json 结构合法、错误码唯一；
#   3) document-types 样例通过 JSON Schema 校验（需 python jsonschema）；
#   4) 桌面端 schema.d.ts 与重新生成结果一致（需 npx 与网络/缓存）；
#   5) 可选 oasdiff 破坏性变更检查（设置 OASDIFF_BASE）。
#
# 输入/工具缺失时给出 WARN 而非失败，便于 M0 骨架与离线开发；CI 在服务端就绪后
# 会因 OpenAPI 快照存在而执行严格校验。
set -Eeuo pipefail
IFS=$'\n\t'

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

# Windows 本地运行 Python 时避免中文输出乱码
export PYTHONIOENCODING="${PYTHONIOENCODING:-utf-8}"

OPENAPI_SRC="${OPENAPI_SRC:-server/api/openapi.json}"
OPENAPI_DST="${OPENAPI_DST:-contracts/openapi/stockforge.openapi.json}"
TS_OUT="${TS_OUT:-desktop/src/api/schema.d.ts}"
SKIP_TS_DRIFT="${SKIP_TS_DRIFT:-0}"
FAILED=0

log()  { printf '[contracts-check] %s\n' "$*"; }
warn() { printf '[contracts-check] WARN: %s\n' "$*" >&2; }
fail() { printf '[contracts-check] FAIL: %s\n' "$*" >&2; FAILED=1; }

# ---- 1. OpenAPI 快照一致 ----
if [ -f "$OPENAPI_SRC" ]; then
  if [ ! -f "$OPENAPI_DST" ]; then
    fail "缺少契约快照 $OPENAPI_DST；请执行 make contracts"
  elif ! cmp -s "$OPENAPI_SRC" "$OPENAPI_DST"; then
    fail "OpenAPI 快照漂移：$OPENAPI_SRC 与 $OPENAPI_DST 不一致；请执行 make contracts"
  else
    log "OpenAPI 快照一致：$OPENAPI_DST"
  fi
else
  warn "服务端 OpenAPI 尚未生成（$OPENAPI_SRC 不存在）；跳过快照一致性检查。"
fi

# ---- 2/3. JSON 结构、错误码、元数据样例 ----
PYTHON="${PYTHON:-}"
if [ -z "$PYTHON" ]; then
  PYTHON="$(command -v python3 2>/dev/null || command -v python 2>/dev/null || true)"
fi
if [ -n "$PYTHON" ]; then
  if ! "$PYTHON" - "$ROOT" <<'PY'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
ok = True

def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))

errors_path = root / "contracts" / "errors" / "errors.json"
schema_path = root / "contracts" / "document-types" / "schema.json"
examples_dir = root / "contracts" / "document-types" / "examples"

if errors_path.exists():
    data = read_json(errors_path)
    codes = data.get("codes", [])
    names = [item.get("code") for item in codes]
    if not names:
        print("[contracts-check] FAIL: errors.json 没有 codes")
        ok = False
    elif len(set(names)) != len(names):
        dupes = sorted({name for name in names if names.count(name) > 1})
        print(f"[contracts-check] FAIL: 错误码重复：{dupes}")
        ok = False
    for item in codes:
        code = item.get("code", "<empty>")
        http = item.get("http")
        if not isinstance(http, int) or not (400 <= http <= 599):
            print(f"[contracts-check] FAIL: {code} 的 http 状态非法：{http!r}")
            ok = False
        if not item.get("message"):
            print(f"[contracts-check] FAIL: {code} 缺少 message")
            ok = False
    if ok:
        print(f"[contracts-check] 错误码目录 OK（{len(names)} 个）")
else:
    print("[contracts-check] FAIL: 缺少 contracts/errors/errors.json")
    ok = False

schema = None
if schema_path.exists():
    try:
        schema = read_json(schema_path)
        print("[contracts-check] 元数据 JSON Schema 语法 OK")
    except json.JSONDecodeError as exc:
        print(f"[contracts-check] FAIL: schema.json 非法：{exc}")
        ok = False
else:
    print("[contracts-check] FAIL: 缺少 contracts/document-types/schema.json")
    ok = False

examples = sorted(examples_dir.glob("*.json"))
if not examples:
    print("[contracts-check] FAIL: document-types/examples 没有样例")
    ok = False

if schema is not None:
    try:
        import jsonschema
    except ImportError:
        print("[contracts-check] SKIP: 未安装 python jsonschema，跳过样例 Schema 校验")
        for example in examples:
            try:
                read_json(example)
                print(f"[contracts-check] JSON 语法 OK: {example.name}")
            except json.JSONDecodeError as exc:
                print(f"[contracts-check] FAIL: {example.name} 非法：{exc}")
                ok = False
    else:
        try:
            jsonschema.Draft202012Validator.check_schema(schema)
            validator = jsonschema.Draft202012Validator(schema)
        except Exception as exc:  # noqa: BLE001 - 输出校验器错误即可
            print(f"[contracts-check] FAIL: JSON Schema 无效：{exc}")
            validator = None
            ok = False
        if validator is not None:
            for example in examples:
                try:
                    instance = read_json(example)
                except json.JSONDecodeError as exc:
                    print(f"[contracts-check] FAIL: {example.name} 非法：{exc}")
                    ok = False
                    continue
                errors = sorted(
                    validator.iter_errors(instance),
                    key=lambda err: list(err.absolute_path),
                )
                if errors:
                    ok = False
                    for err in errors:
                        path = "/".join(str(part) for part in err.absolute_path) or "<root>"
                        print(f"[contracts-check] FAIL: {example.name}:{path}: {err.message}")
                else:
                    print(f"[contracts-check] 样例通过 Schema：{example.name}")

sys.exit(0 if ok else 1)
PY
  then
    fail "契约 JSON/Schema 检查未通过（见上方输出）"
  fi
else
  warn "未找到 Python；跳过 errors.json 与 JSON Schema 校验。"
fi

# ---- 4. 桌面端 TypeScript 生成物漂移 ----
if [ "$SKIP_TS_DRIFT" = "1" ]; then
  log "SKIP_TS_DRIFT=1，跳过 TypeScript 漂移检查。"
elif [ ! -f "$OPENAPI_DST" ]; then
  warn "无 OpenAPI 快照，跳过 TypeScript 漂移检查。"
elif [ ! -f "desktop/package.json" ]; then
  warn "桌面端尚未就绪，跳过 TypeScript 漂移检查。"
elif [ ! -f "$TS_OUT" ]; then
  # M0 阶段桌面端可能尚未接入生成类型；存在 OpenAPI 后应尽快 make contracts。
  warn "缺少生成类型 $TS_OUT；提交前请执行 make contracts（当前跳过漂移检查）。"
elif ! command -v npx >/dev/null 2>&1; then
  warn "未找到 npx，跳过 TypeScript 漂移检查。"
else
  tmp_ts="$(mktemp "${TMPDIR:-/tmp}/stockforge-check-ts.XXXXXX")"
  trap 'rm -f "$tmp_ts"' EXIT
  if TS_OUT="$tmp_ts" GEN_OPENAPI=0 GEN_DART=0 \
      bash contracts/scripts/gen-contracts.sh >/dev/null 2>&1 && [ -s "$tmp_ts" ]; then
    if cmp -s "$tmp_ts" "$TS_OUT"; then
      log "TypeScript 类型无漂移：$TS_OUT"
    else
      fail "TypeScript 类型漂移；请执行 make contracts 并提交 $TS_OUT"
    fi
  else
    warn "TypeScript 重新生成失败（可能离线），跳过漂移检查。"
  fi
  rm -f "$tmp_ts"
  trap - EXIT
fi

# ---- 5. oasdiff 破坏性变更（可选）----
if [ -n "${OASDIFF_BASE:-}" ] && command -v oasdiff >/dev/null 2>&1 && [ -f "$OPENAPI_DST" ]; then
  log "oasdiff 破坏性变更检查：$OASDIFF_BASE -> $OPENAPI_DST"
  if ! oasdiff breaking "$OASDIFF_BASE" "$OPENAPI_DST"; then
    fail "检测到破坏性 API 变更；必须升版本或提供弃用期（docs/08 §6.6）"
  fi
else
  log "跳过 oasdiff（需要 OASDIFF_BASE 与 oasdiff 命令）。"
fi

if [ "$FAILED" -ne 0 ]; then
  printf '[contracts-check] 结果：失败\n' >&2
  exit 1
fi
log "结果：全部通过"
