#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_ID="$$"
SERVER_NAME="cms-e2e-server-${RUN_ID}"
SERVER_DATA_VOL="cms-e2e-server-data-${RUN_ID}"
WORKDIR="$(mktemp -d)"
MACHINES_FILE="/data/state/machines.json"

SLUG_A="-home-e2e-a"
SLUG_B="-home-e2e-b"
SLUG_D="-home-e2e-d"
SLUG_E="-home-e2e-e"
PROJECT_E="solo"
OLD_SERVER_NAME="cms-e2e-old-server-${RUN_ID}"
OLD_DATA_VOL="cms-e2e-old-data-${RUN_ID}"
INDEX_STUB="# Memory index"
SCOPED_RULE_FILE="scoped-rule.md"
EXTRA_SKILL="extra"
SESSION_ID="11111111-1111-4111-8111-111111111111"
SESSION_SECRET="blue""house""42"
EXTRACT_DIR="/data/extracts/machine-a/HOME"

PASS=0
FAIL=0

CLAUDE_A="local claude content for machine-a"
CLAUDE_B="local claude content for machine-b"
RULE_A="rule content from machine-a"
SKILL_A="Demo skill body from machine-a."
ENTRY_A="Entry A content from machine-a."
ENTRY_B="Entry B content from machine-b."

cleanup() {
  docker rm -f "${SERVER_NAME}" >/dev/null 2>&1 || true
  docker volume rm "${SERVER_DATA_VOL}" >/dev/null 2>&1 || true
  docker rm -f "${OLD_SERVER_NAME}" >/dev/null 2>&1 || true
  docker volume rm "${OLD_DATA_VOL}" >/dev/null 2>&1 || true
  rm -rf "${WORKDIR}"
}
trap cleanup EXIT

record() {
  local status="$1" desc="$2"
  if [[ "${status}" -eq 0 ]]; then
    echo "PASS: ${desc}"
    PASS=$((PASS + 1))
  else
    echo "FAIL: ${desc}"
    FAIL=$((FAIL + 1))
  fi
}

assert_true() {
  local desc="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    record 0 "${desc}"
  else
    record 1 "${desc}"
  fi
}

assert_false() {
  local desc="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    record 1 "${desc}"
  else
    record 0 "${desc}"
  fi
}

assert_eq() {
  local desc="$1" expected="$2" actual="$3"
  if [[ "${expected}" == "${actual}" ]]; then
    record 0 "${desc}"
  else
    echo "  expected: [${expected}]"
    echo "  actual:   [${actual}]"
    record 1 "${desc}"
  fi
}

assert_contains() {
  local desc="$1" needle="$2" haystack="$3"
  if grep -qF "${needle}" <<<"${haystack}"; then
    record 0 "${desc}"
  else
    echo "  needle:   [${needle}]"
    echo "  haystack: [${haystack}]"
    record 1 "${desc}"
  fi
}

assert_not_contains() {
  local desc="$1" needle="$2" haystack="$3"
  if grep -qF "${needle}" <<<"${haystack}"; then
    echo "  unexpected: [${needle}]"
    record 1 "${desc}"
  else
    record 0 "${desc}"
  fi
}

store_path() {
  "${WORKDIR}/memoryctl" store-path "$@"
}

build_server_image() {
  docker build -f "${ROOT}/build/server.Dockerfile" -t memory-server:e2e "${ROOT}"
}

build_binaries() {
  CGO_ENABLED=0 go build -o "${WORKDIR}/memoryctl" "${ROOT}/cmd/memoryctl"
  CGO_ENABLED=0 go build -o "${WORKDIR}/agent" "${ROOT}/cmd/agent"
}

start_server() {
  docker volume create "${SERVER_DATA_VOL}" >/dev/null
  docker run -d --name "${SERVER_NAME}" \
    -p 127.0.0.1:0:8080 \
    -v "${SERVER_DATA_VOL}:/data" \
    memory-server:e2e >/dev/null
}

issue_token() {
  local machine="$1"
  docker run --rm \
    -v "${SERVER_DATA_VOL}:/data" \
    -v "${WORKDIR}/memoryctl:/usr/local/bin/memoryctl:ro" \
    --entrypoint sh \
    alpine/git -c '
      set -e
      mkdir -p /data/state
      memoryctl machine-token --machines-file "$1" --name "$2"
      chown -R 1000:1000 /data/state
    ' sh "${MACHINES_FILE}" "${machine}"
}

wait_for_server() {
  for _ in $(seq 1 30); do
    if docker exec "${SERVER_NAME}" wget -qO- http://localhost:8080/v1/healthz >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "FAIL: server did not become healthy"
  exit 1
}

server_host_url() {
  local addr
  addr="$(docker port "${SERVER_NAME}" 8080/tcp | head -n1)"
  printf 'http://%s' "${addr}"
}

git_ls_tree() {
  local repo="$1"
  docker exec "${SERVER_NAME}" git --git-dir="/data/repos/${repo}" ls-tree -r main --name-only 2>/dev/null || true
}

git_show() {
  local repo="$1" rev="$2" path="$3"
  docker exec "${SERVER_NAME}" git --git-dir="/data/repos/${repo}" show "${rev}:${path}" 2>/dev/null || true
}

git_ref() {
  local repo="$1" ref="$2"
  docker exec "${SERVER_NAME}" git --git-dir="/data/repos/${repo}" rev-parse --verify --quiet "${ref}" 2>/dev/null || true
}

make_fixture_a() {
  mkdir -p "${FIXTURE_A}/rules" "${FIXTURE_A}/skills/demo" "${FIXTURE_A}/projects/${SLUG_A}/memory"
  printf '%s\n' "${CLAUDE_A}" > "${FIXTURE_A}/CLAUDE.md"
  printf '%s\n' "${RULE_A}" > "${FIXTURE_A}/rules/test-rule.md"
  printf -- '---\nname: demo\ndescription: demo skill\n---\n%s\n' "${SKILL_A}" > "${FIXTURE_A}/skills/demo/SKILL.md"
  printf -- '---\nname: entry-a\ndescription: entry from machine-a\n---\n%s\n' "${ENTRY_A}" > "${FIXTURE_A}/projects/${SLUG_A}/memory/entry-a.md"
  printf '# Memory index\n\n- [entry-a](entry-a.md) — entry from machine-a\n' > "${FIXTURE_A}/projects/${SLUG_A}/memory/MEMORY.md"
}

make_fixture_b() {
  mkdir -p "${FIXTURE_B}/projects/${SLUG_B}/memory"
  printf '%s\n' "${CLAUDE_B}" > "${FIXTURE_B}/CLAUDE.md"
  printf -- '---\nname: entry-b\ndescription: entry from machine-b\n---\n%s\n' "${ENTRY_B}" > "${FIXTURE_B}/projects/${SLUG_B}/memory/entry-b.md"
  printf '# Memory index\n\n- [entry-b](entry-b.md) — entry from machine-b\n' > "${FIXTURE_B}/projects/${SLUG_B}/memory/MEMORY.md"
}

make_stub_ops() {
  cat > "${WORKDIR}/stub-ops.txt" <<'EOF'
===FILE: merged-entry.md===
---
name: merged-entry
description: stub merged entry from the synthesis pipeline
type: reference
---
Stub merged content produced by the e2e test's ops stub.
===END===
EOF
}

run_agent() {
  local token="$1" fixture="$2" slug_prefix="$3" state_dir="$4"
  MEMORY_SERVER_URL="$(server_host_url)" \
    MEMORY_TOKEN="${token}" \
    MEMORY_SLUG_PREFIX="${slug_prefix}" \
    MEMORY_RUN_ONCE=true \
    MEMORY_CLAUDE_DIR="${fixture}" \
    MEMORY_STATE_DIR="${state_dir}" \
    MEMORY_CONFIG="${state_dir}/config.yaml" \
    "${WORKDIR}/agent"
}

run_canonical_update() {
  local logfile="$1" notes_dir project_dir
  notes_dir="$(store_path --kind notes-dir --project HOME)"
  project_dir="$(store_path --kind project-dir --project HOME)"
  docker run --rm \
    -v "${SERVER_DATA_VOL}:/data" \
    -v "${WORKDIR}/memoryctl:/usr/local/bin/memoryctl:ro" \
    -v "${WORKDIR}/stub-ops.txt:/stub-ops.txt:ro" \
    --entrypoint sh \
    alpine/git -c '
      set -e
      git config --global safe.directory "*"
      git config --global user.email e2e@example.com
      git config --global user.name e2e
      memoryctl ensure-work --repos-dir /data/repos --work-dir /data/work/canonical --lock /data/state/canonical.lock
      memoryctl ops-apply --memory-dir "/data/work/canonical/$1" < /stub-ops.txt
      memoryctl commit --work-dir /data/work/canonical \
        --lock /data/state/canonical.lock \
        --message "synthesize: merged entry (e2e)" \
        --pathspec "$2"
      memoryctl push --work-dir /data/work/canonical --lock /data/state/canonical.lock
      echo "canonical update completed"
    ' sh "${notes_dir}" "${project_dir}" > "${logfile}" 2>&1
}

http_status() {
  curl -s -o /dev/null -w '%{http_code}' "$@" || true
}

push_invalid_sync_list_status() {
  local host_url
  host_url="$(server_host_url)"
  http_status -X POST \
    -H "Authorization: Bearer ${TOKEN_C}" \
    -H "Content-Type: application/json" \
    --data '{"lists":"conflict: sideways\n","usage":"","deletions":"","files":[]}' \
    "${host_url}/v1/sync/push"
}

assertions_after_agent_a() {
  local tree
  tree="$(git_ls_tree clients/machine-a.git)"
  assert_contains "3: machine-a repo commit contains global/CLAUDE.md" "global/CLAUDE.md" "${tree}"
  assert_contains "3: machine-a repo commit contains projects/HOME/memory/entry-a.md" "projects/HOME/memory/entry-a.md" "${tree}"
  assert_contains "3: machine-a repo commit contains global/rules/test-rule.md" "global/rules/test-rule.md" "${tree}"
  assert_contains "3: machine-a repo commit contains global/skills/demo/SKILL.md" "global/skills/demo/SKILL.md" "${tree}"
  assert_contains "3: machine-a repo commit contains usage.json" "usage.json" "${tree}"
  assert_contains "3: machine-a repo commit contains sync.yaml" "sync.yaml" "${tree}"
  assert_contains "3: machine-a repo commit contains manifest.json" "manifest.json" "${tree}"
}

assertions_after_agent_b() {
  local tree
  tree="$(git_ls_tree clients/machine-b.git)"
  assert_contains "4: machine-b repo commit contains global/CLAUDE.md" "global/CLAUDE.md" "${tree}"
  assert_contains "4: machine-b repo commit contains projects/HOME/memory/entry-b.md" "projects/HOME/memory/entry-b.md" "${tree}"
}

assertions_push_rejected() {
  local host_url
  host_url="$(server_host_url)"
  assert_eq "5: manifest request without a token is rejected" "401" \
    "$(http_status "${host_url}/v1/sync/manifest")"
  assert_eq "5: manifest request with an unknown token is rejected" "401" \
    "$(http_status -H "Authorization: Bearer cms_unknown-token-value" "${host_url}/v1/sync/manifest")"
  assert_eq "5: push with an invalid sync.yaml is rejected" "422" \
    "$(push_invalid_sync_list_status)"
  local main_ref
  main_ref="$(git_ref clients/machine-c.git refs/heads/main)"
  assert_eq "5: machine-c repo has no main ref after rejected push" "" "${main_ref}"
}

assertions_git_protocol_gone() {
  local host_url status
  host_url="$(server_host_url)"
  status="$(http_status "${host_url}/git/canonical.git/info/refs?service=git-upload-pack")"
  assert_false "6: git protocol endpoint does not answer 200" test "${status}" = "200"
}

assertions_after_canonical_update() {
  local log memory_tree notes_dir
  notes_dir="$(store_path --kind notes-dir --project HOME)"
  log="$(cat "${WORKDIR}/canonical-update.log")"
  echo "${log}"
  assert_contains "7: canonical update completed" "canonical update completed" "${log}"

  memory_tree="$(git_ls_tree canonical.git)"
  assert_contains "7: canonical has pipeline-produced merged-entry.md" \
    "$(store_path --kind note --project HOME --file merged-entry.md)" "${memory_tree}"
  assert_not_contains "7: canonical holds no notes index" "${notes_dir}/MEMORY.md" "${memory_tree}"
}

assertions_after_downsync_a() {
  local claude_a_first_line
  claude_a_first_line="$(head -n1 "${FIXTURE_A}/CLAUDE.md")"
  assert_true "8: agent A down-synced pipeline merged-entry.md into local project memory" \
    test -f "${FIXTURE_A}/projects/${SLUG_A}/memory/merged-entry.md"
  assert_contains "8: down-synced merged-entry.md has stub content" \
    "Stub merged content produced by the e2e test's ops stub." \
    "$(cat "${FIXTURE_A}/projects/${SLUG_A}/memory/merged-entry.md" 2>/dev/null || true)"
  assert_eq "8: agent A's own CLAUDE.md is untouched (local wins)" \
    "${CLAUDE_A}" "${claude_a_first_line}"
}

add_scoped_files_to_fixture_a() {
  mkdir -p "${FIXTURE_A}/skills/${EXTRA_SKILL}"
  printf -- '---\npaths:\n  - "src/**"\n---\nScoped rule body from machine-a.\n' > "${FIXTURE_A}/rules/${SCOPED_RULE_FILE}"
  printf -- '---\nname: %s\ndescription: extra skill\n---\nExtra skill body from machine-a.\n' "${EXTRA_SKILL}" > "${FIXTURE_A}/skills/${EXTRA_SKILL}/SKILL.md"
  printf 'helper file of the extra skill\n' > "${FIXTURE_A}/skills/${EXTRA_SKILL}/helper.md"
}

run_intake() {
  local logfile="$1"
  docker run --rm \
    -v "${SERVER_DATA_VOL}:/data" \
    -v "${WORKDIR}/memoryctl:/usr/local/bin/memoryctl:ro" \
    --entrypoint sh \
    alpine/git -c '
      set -e
      git config --global safe.directory "*"
      git config --global user.email e2e@example.com
      git config --global user.name e2e
      memoryctl ensure-work --repos-dir /data/repos --work-dir /data/work/canonical --lock /data/state/canonical.lock
      memoryctl clients-scan --repos-dir /data/repos > /tmp/scan.json
      memoryctl config-merge --repos-dir /data/repos --work-dir /data/work/canonical < /tmp/scan.json
      memoryctl commit --work-dir /data/work/canonical \
        --lock /data/state/canonical.lock \
        --message "intake: config (e2e)" \
        --pathspec .
      memoryctl push --work-dir /data/work/canonical --lock /data/state/canonical.lock
      echo "intake completed"
    ' > "${logfile}" 2>&1
}

assertions_after_intake() {
  local log tree rule_path skill_path rule_content
  log="$(cat "${WORKDIR}/intake.log")"
  echo "${log}"
  assert_contains "9: intake completed" "intake completed" "${log}"

  rule_path="$(store_path --kind rule --file "${SCOPED_RULE_FILE}")"
  skill_path="$(store_path --kind skill --name "${EXTRA_SKILL}")"
  tree="$(git_ls_tree canonical.git)"
  assert_contains "9: store holds the scoped rule at its store path" "${rule_path}" "${tree}"
  assert_contains "9: store holds the skill at its store path" "${skill_path}" "${tree}"

  rule_content="$(git_show canonical.git main "${rule_path}")"
  assert_contains "9: stored rule frontmatter has applies_to" "applies_to:" "${rule_content}"
  assert_not_contains "9: stored rule frontmatter has no paths" "paths:" "${rule_content}"
}

assertions_after_downsync_b() {
  assert_true "10: machine B receives the rule byte-identical to machine A" \
    cmp "${FIXTURE_A}/rules/${SCOPED_RULE_FILE}" "${FIXTURE_B}/rules/${SCOPED_RULE_FILE}"
  assert_true "10: machine B receives SKILL.md byte-identical to machine A" \
    cmp "${FIXTURE_A}/skills/${EXTRA_SKILL}/SKILL.md" "${FIXTURE_B}/skills/${EXTRA_SKILL}/SKILL.md"
  assert_true "10: machine B receives the extra skill file byte-identical to machine A" \
    cmp "${FIXTURE_A}/skills/${EXTRA_SKILL}/helper.md" "${FIXTURE_B}/skills/${EXTRA_SKILL}/helper.md"
}

make_legacy_fixture() {
  local dir="${WORKDIR}/legacy-fixture"
  mkdir -p "${dir}/global/rules" "${dir}/global/skills/old-skill" "${dir}/projects/HOME/memory"
  printf '%s\n' "legacy claude content" > "${dir}/global/CLAUDE.md"
  printf -- '---\npaths:\n  - "src/**"\n---\nLegacy rule body.\n' > "${dir}/global/rules/old-rule.md"
  printf -- '---\nname: old-skill\ndescription: legacy skill\n---\nLegacy skill body.\n' > "${dir}/global/skills/old-skill/SKILL.md"
  printf -- '---\nname: old-note\ndescription: legacy note\nmetadata:\n  type: reference\n---\nLegacy note body.\n' > "${dir}/projects/HOME/memory/old-note.md"
  printf '# Memory index\n\n- [old-note](old-note.md) — legacy note\n' > "${dir}/projects/HOME/memory/MEMORY.md"
}

seed_legacy_store() {
  docker volume create "${SERVER_DATA_VOL}" >/dev/null
  docker run --rm \
    -v "${SERVER_DATA_VOL}:/data" \
    -v "${WORKDIR}/legacy-fixture:/fixture:ro" \
    --entrypoint sh \
    alpine/git -c '
      set -e
      git config --global safe.directory "*"
      git config --global user.email e2e@example.com
      git config --global user.name e2e
      mkdir -p /data/repos
      git init -q --bare -b main /data/repos/canonical.git
      git init -q -b main /tmp/seed
      cp -r /fixture/. /tmp/seed/
      cd /tmp/seed
      git add -A
      git commit -q -m "seed legacy store"
      git push -q /data/repos/canonical.git main
      chown -R 1000:1000 /data
    ' >/dev/null
}

run_store_migrate() {
  local mode="$1"
  docker run --rm \
    -v "${SERVER_DATA_VOL}:/data" \
    -v "${WORKDIR}/memoryctl:/usr/local/bin/memoryctl:ro" \
    --entrypoint sh \
    alpine/git -c '
      set -e
      git config --global safe.directory "*"
      git config --global user.email e2e@example.com
      git config --global user.name e2e
      memoryctl ensure-work --repos-dir /data/repos --work-dir /data/work/canonical --lock /data/state/canonical.lock >/dev/null
      memoryctl store-migrate --repos-dir /data/repos --work-dir /data/work/canonical --lock /data/state/canonical.lock "$1" 2>/dev/null
    ' sh "${mode}"
}

git_commit_count() {
  docker exec "${SERVER_NAME}" git --git-dir=/data/repos/canonical.git rev-list --count main 2>/dev/null || true
}

manifest_paths() {
  local token="$1"
  curl -s -H "Authorization: Bearer ${token}" "$(server_host_url)/v1/sync/manifest" | jq -r '.files[].path' | sort
}

scenario_old_store() {
  local SERVER_NAME="${OLD_SERVER_NAME}" SERVER_DATA_VOL="${OLD_DATA_VOL}"
  local token manifest_url old_head old_paths dry_run applied again new_tree

  make_legacy_fixture
  seed_legacy_store
  start_server
  wait_for_server
  token="$(issue_token machine-old)"
  manifest_url="$(server_host_url)/v1/sync/manifest"
  old_head="$(git_ref canonical.git refs/heads/main)"
  old_paths="$(git_ls_tree canonical.git | sort)"

  assert_eq "11: manifest of an old store is refused" "503" \
    "$(http_status -H "Authorization: Bearer ${token}" "${manifest_url}")"

  dry_run="$(run_store_migrate --dry-run)"
  assert_eq "11: dry run moves files" "true" "$(jq '.moved > 0' <<<"${dry_run}")"
  assert_eq "11: dry run leaves nothing unplaced" "0" "$(jq '.unplaced | length' <<<"${dry_run}")"
  assert_eq "11: dry run commits nothing" "${old_head}" "$(git_ref canonical.git refs/heads/main)"

  applied="$(run_store_migrate --apply)"
  assert_eq "11: apply reports migrated" "true" "$(jq '.migrated' <<<"${applied}")"
  assert_eq "11: apply adds exactly one commit" "2" "$(git_commit_count)"
  new_tree="$(git_ls_tree canonical.git)"
  assert_contains "11: instructions are at the store path" "$(store_path --kind instructions)" "${new_tree}"
  assert_contains "11: rule is at the store path" "$(store_path --kind rule --file old-rule.md)" "${new_tree}"
  assert_contains "11: skill is at the store path" "$(store_path --kind skill --name old-skill)" "${new_tree}"
  assert_contains "11: note is at the store path" "$(store_path --kind note --project HOME --file old-note.md)" "${new_tree}"
  assert_not_contains "11: old instructions path is gone" "global/CLAUDE.md" "${new_tree}"
  assert_not_contains "11: old note path is gone" "projects/HOME/memory/old-note.md" "${new_tree}"
  assert_eq "11: manifest of the migrated store is served" "200" \
    "$(http_status -H "Authorization: Bearer ${token}" "${manifest_url}")"
  assert_eq "11: manifest lists the machine paths of the old tree" "${old_paths}" "$(manifest_paths "${token}")"

  again="$(run_store_migrate --apply)"
  assert_eq "11: second apply reports not migrated" "false" "$(jq '.migrated' <<<"${again}")"

  run_store_migrate --revert >/dev/null
  assert_eq "11: revert restores the old head" "${old_head}" "$(git_ref canonical.git refs/heads/main)"
  assert_eq "11: manifest of the reverted store is refused again" "503" \
    "$(http_status -H "Authorization: Bearer ${token}" "${manifest_url}")"
}

assertions_after_downsync_d() {
  assert_contains "8: fresh machine D receives the derived MEMORY.md with the index header" \
    "${INDEX_STUB}" "$(cat "${FIXTURE_D}/projects/${SLUG_D}/memory/MEMORY.md" 2>/dev/null || true)"
  assert_contains "8: the derived MEMORY.md of fresh machine D names merged-entry.md" \
    "merged-entry.md" "$(cat "${FIXTURE_D}/projects/${SLUG_D}/memory/MEMORY.md" 2>/dev/null || true)"
  assert_true "8: fresh machine D receives merged-entry.md" \
    test -f "${FIXTURE_D}/projects/${SLUG_D}/memory/merged-entry.md"
}

scenario_index_without_notes() {
  local token fixture state index_file index_path
  fixture="${WORKDIR}/fixture-e"
  state="${WORKDIR}/state-e"
  index_file="${fixture}/projects/${SLUG_E}-${PROJECT_E}/memory/MEMORY.md"
  index_path="projects/HOME-${PROJECT_E}/memory/MEMORY.md"
  token="$(issue_token machine-e)"

  mkdir -p "$(dirname "${index_file}")"
  printf '# Memory index\n\nlocal index without notes\n' > "${index_file}"
  run_agent "${token}" "${fixture}" "${SLUG_E}" "${state}"
  run_intake "${WORKDIR}/intake-e.log"
  run_agent "${token}" "${fixture}" "${SLUG_E}" "${state}"

  assert_true "12: local MEMORY.md of a project without notes survives the next cycle" test -f "${index_file}"
  assert_contains "12: manifest lists the MEMORY.md the machine holds" "${index_path}" "$(manifest_paths "${token}")"
}

stored_extract() {
  docker exec "${SERVER_NAME}" sh -c 'gunzip -c "$1" 2>/dev/null' sh "${EXTRACT_DIR}/${SESSION_ID}/main.jsonl.gz" || true
}

scenario_session_extracts() {
  local logs="${FIXTURE_A}/projects/${SLUG_A}" log stored
  log="${logs}/${SESSION_ID}.jsonl"
  printf '%s\n' \
    '{"type":"user","timestamp":"2026-01-02T10:00:00Z","uuid":"u1","message":{"role":"user","content":"how do I list pods, password: '"${SESSION_SECRET}"'"}}' \
    '{"type":"assistant","timestamp":"2026-01-02T10:01:00Z","uuid":"a1","message":{"role":"assistant","content":[{"type":"text","text":"use kubectl get pods"}]}}' \
    > "${log}"
  touch -d '2 hours ago' "${log}"

  run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
  assert_eq "13: no session is sent without sessions in the config" "" "$(stored_extract)"

  sed -i 's/^\( *\)kind: claude$/&\n\1sessions:\n\1    include:\n\1        - HOME/' "${STATE_A}/config.yaml"
  run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
  stored="$(stored_extract)"
  assert_contains "13: the stored session holds the user text" "how do I list pods" "${stored}"
  assert_contains "13: the stored session holds the reply" "use kubectl get pods" "${stored}"
  assert_not_contains "13: the stored session holds no secret" "${SESSION_SECRET}" "${stored}"
  assert_not_contains "13: the pushed sync list holds no sessions section" "sessions" "$(git_show clients/machine-a.git main sync.yaml)"
  assert_eq "13: the session is not in the machine repository" "0" "$(git_ls_tree clients/machine-a.git | grep -c "${SESSION_ID}" || true)"

  printf '%s\n' '{"type":"user","timestamp":"2026-01-02T11:00:00Z","uuid":"u3","message":{"role":"user","content":"and how do I list services"}}' >> "${log}"
  touch -d '1 hour ago' "${log}"
  run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
  stored="$(stored_extract)"
  assert_eq "13: the grown session holds the new text once" "1" "$(grep -o 'and how do I list services' <<<"${stored}" | wc -l)"
  assert_eq "13: the grown session holds the old text once" "1" "$(grep -o 'use kubectl get pods' <<<"${stored}" | wc -l)"

  docker exec "${SERVER_NAME}" sh -c 'touch "$1.deleted" && rm -r "$1"' sh "${EXTRACT_DIR}/${SESSION_ID}"
  printf '%s\n' '{"type":"user","timestamp":"2026-01-02T12:00:00Z","uuid":"u2","message":{"role":"user","content":"thanks"}}' >> "${log}"
  touch -d '1 hour ago' "${log}"
  run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
  assert_eq "13: a deleted session does not come back" "" "$(stored_extract)"
}

FIXTURE_A="${WORKDIR}/fixture-a"
FIXTURE_B="${WORKDIR}/fixture-b"
STATE_A="${WORKDIR}/state-a"
STATE_B="${WORKDIR}/state-b"
FIXTURE_D="${WORKDIR}/fixture-d"
STATE_D="${WORKDIR}/state-d"

echo "== 1: build server image and binaries =="
build_server_image
build_binaries

echo "== 2: start server and issue machine tokens =="
start_server
wait_for_server

TOKEN_A="$(issue_token machine-a)"
TOKEN_B="$(issue_token machine-b)"
TOKEN_C="$(issue_token machine-c)"
TOKEN_D="$(issue_token machine-d)"

echo "== 3: agent A first run =="
make_fixture_a
run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
assertions_after_agent_a

echo "== 4: agent B first run (same canonical project key) =="
make_fixture_b
run_agent "${TOKEN_B}" "${FIXTURE_B}" "${SLUG_B}" "${STATE_B}"
assertions_after_agent_b

echo "== 5: push rejected =="
assertions_push_rejected

echo "== 6: git protocol is gone =="
assertions_git_protocol_gone

echo "== 7: canonical update via memoryctl (as the synth flows do) =="
make_stub_ops
run_canonical_update "${WORKDIR}/canonical-update.log"
assertions_after_canonical_update

echo "== 8: agent A down-sync picks up pipeline output =="
run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
assertions_after_downsync_a
mkdir -p "${FIXTURE_D}"
run_agent "${TOKEN_D}" "${FIXTURE_D}" "${SLUG_D}" "${STATE_D}"
assertions_after_downsync_d

echo "== 9: conversion on the way in =="
add_scoped_files_to_fixture_a
run_agent "${TOKEN_A}" "${FIXTURE_A}" "${SLUG_A}" "${STATE_A}"
run_intake "${WORKDIR}/intake.log"
assertions_after_intake

echo "== 10: conversion on the way out =="
run_agent "${TOKEN_B}" "${FIXTURE_B}" "${SLUG_B}" "${STATE_B}"
assertions_after_downsync_b

echo "== 11: old store is refused, migrated, reverted =="
scenario_old_store

echo "== 12: index without notes is not deleted =="
scenario_index_without_notes

echo "== 13: session extracts are sent only when configured =="
scenario_session_extracts

echo "----"
echo "PASS: ${PASS} FAIL: ${FAIL}"

if [[ "${FAIL}" -gt 0 ]]; then
  exit 1
fi
