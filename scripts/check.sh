#!/usr/bin/env bash
# 本地与 CI 共用的唯一门禁入口。README 第九节、Taskfile 的 check 任务、.github/workflows/ci.yml
# 三者都指向这里——任何新增的门只加在这一处，就不会出现"本地绿 CI 红"的漂移。
#
# 用 bash 而不是 PowerShell：Go 的 gofmt -l 判空、grep 凭据守卫在两套 shell 里写法不同，
# 而 Git Bash / macOS / Linux 都有 bash；Windows CI runner 也自带。
set -euo pipefail

cd "$(dirname "$0")/.."
echo "==> 版本一致性"
node scripts/sync-version.mjs --check

echo "==> Go 门禁"
go test ./internal/... .
go vet ./internal/... .
unformatted="$(gofmt -l internal/ main.go)"
if [ -n "$unformatted" ]; then
  echo "gofmt 需要格式化：" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "==> 前端门禁"
npm --prefix frontend run typecheck
npm --prefix frontend run lint
npm --prefix frontend run test
npm --prefix frontend run build

echo "==> 凭据守卫（生成物中不得出现任何 key 字样）"
if grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/; then
  echo "凭据字段名泄漏到前端绑定层" >&2
  exit 1
fi

echo "全部门禁通过"
