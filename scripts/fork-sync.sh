#!/usr/bin/env bash
# Merges an upstream 3x-ui release into the fork.
#   scripts/fork-sync.sh v3.13.5
# Files that differ from upstream only by branding are taken from upstream and
# re-branded; generated files are taken from upstream and rebuilt by the caller.
# Real conflicts stay in the tree for manual resolution. Nothing is committed.
set -euo pipefail
cd "$(dirname "$0")/.."

tag=${1:?usage: scripts/fork-sync.sh <upstream tag, e.g. v3.13.5>}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "expected a stable upstream tag" >&2; exit 1; }
[[ -z "$(git status --porcelain)" ]] || { echo "working tree is not clean" >&2; exit 1; }

git remote get-url upstream > /dev/null 2>&1 || git remote add upstream https://github.com/MHSanaei/3x-ui.git
git fetch --quiet upstream "refs/tags/${tag}:refs/tags/${tag}"
target=$(git rev-parse --verify "refs/tags/${tag}^{commit}")
if git merge-base --is-ancestor "$target" HEAD; then
    echo "${tag} is already merged. Keeping the current fork revision."
    exit 0
fi
if ! git merge --no-commit --no-ff "refs/tags/${tag}"; then
    # A conflict leaves a merge in progress. Stop on any other failure.
    [[ "$(git rev-parse -q --verify MERGE_HEAD)" == "$target" ]] || exit 1
fi

take_upstream=(
    frontend/src/layouts/AppSidebar.tsx
    internal/config/version
    docs/public/openapi.json
    frontend/public/openapi.json
)
for f in "${take_upstream[@]}"; do
    if [[ -n "$(git ls-files --unmerged -- "$f")" ]]; then
        git checkout --theirs -- "$f"
        git add -- "$f"
    fi
done
mapfile -d '' -t generated < <(git diff --name-only -z --diff-filter=U -- frontend/src/generated)
for f in "${generated[@]}"; do
    git checkout --theirs -- "$f"
    git add -- "$f"
done

bash scripts/fork-brand.sh
printf '%s-oidc.1' "${tag#v}" > internal/config/version
# Preserve conflicts in the fork's update handlers and release workflows.
# Finish reading the index before staging files. Concurrent writers can race on index.lock.
mapfile -d '' -t branded < <(git diff --name-only -z --diff-filter=MD -- .github/workflows install.sh update.sh x-ui.sh \
    internal/config/version internal/web/service/panel/panel.go frontend/src/layouts/AppSidebar.tsx)
for file in "${branded[@]}"; do
    if [[ -z "$(git ls-files --unmerged -- "$file")" ]]; then
        git add -A -- "$file"
    fi
done

# Stage the branded deletion only when this path exists in the index.
if git ls-files --error-unmatch bot_context_test.go > /dev/null 2>&1; then
    git add -A -- bot_context_test.go
fi

conflicts=$(git diff --name-only --diff-filter=U)
if [[ -n "$conflicts" ]]; then
    echo "Resolve these by hand, then follow FORK.md:"
    echo "$conflicts"
    exit 1
fi
echo "Merged ${tag}. Next: regenerate, test and commit as described in FORK.md."
