#!/usr/bin/env bash
# Publishes a release of this fork on its own GitHub releases, which the fork's Shows update from
# (docs/fork-releases.md).
#
#   tools/fork-release.sh v1.6.63.1 [notes]         # build, sign and publish
#   DRY_RUN=1 tools/fork-release.sh v1.6.63.1       # build and sign only, into build/fork-<version>
#
# The version is the project release the fork is merged up to, with a fourth number for the fork's own
# releases on top of it. The release is made from HEAD, which must be committed and pushed.
#
# Environment:
#   FORK_SIGN_KEY   the signing key file (default ~/.config/techo5-fork/sign.key); never in the repo
#   FORK_REPO       the repository to publish on (default: origin's)
set -euo pipefail

version=${1:?usage: tools/fork-release.sh vX.Y.Z.N [notes]}
notes=${2:-}
base=${version%.*}
key=${FORK_SIGN_KEY:-$HOME/.config/techo5-fork/sign.key}
root=$(git rev-parse --show-toplevel)
cd "$root"

repo=${FORK_REPO:-$(git remote get-url origin | sed -E 's#^(git@github\.com:|https://github\.com/)##; s#\.git$##')}
[ -r "$key" ] || { echo "fork-release: no signing key at $key" >&2; exit 1; }
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "fork-release: $version is not vX.Y.Z.N" >&2; exit 1; }

if [ -z "${DRY_RUN:-}" ]; then
	[ -z "$(git status --porcelain --untracked-files=no)" ] || { echo "fork-release: commit first" >&2; exit 1; }
	git fetch -q origin
	[ "$(git rev-parse HEAD)" = "$(git rev-parse '@{u}')" ] || { echo "fork-release: push HEAD first" >&2; exit 1; }
	! gh release view "$version" --repo "$repo" >/dev/null 2>&1 || { echo "fork-release: $version is already released" >&2; exit 1; }
fi

out=build/fork-$version
mkdir -p "$out"
(
	cd echod
	pkg=github.com/HuskerMinion/techo5/echod/internal/layout
	GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X $pkg.Version=$version -X $pkg.GitCommit=$(git rev-parse --short HEAD) -X $pkg.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
		-o "../$out/echod-arm.build" ./cmd/echod
	go run ./cmd/forkrelease -base "$base" -version "$version" -daemon "../$out/echod-arm.build" \
		-repo "$repo" -sign-key "$key" -out "../$out" -notes "$notes"
)

files=("$out/manifest.json" "$out/manifest.json.sig" "$out/echod-arm" "$out/techo5-rootfs-athena-$version.tar.gz" "$out/techo5-rootfs-arm-$version.tar.gz")
if [ -n "${DRY_RUN:-}" ]; then
	echo "fork-release: dry run; the release's files are in $out"
	exit 0
fi
gh release create "$version" --repo "$repo" --target "$(git rev-parse HEAD)" --latest \
	--title "TECHO5 $version" --notes "${notes:-Fork release on top of $base.}" "${files[@]}"
echo "fork-release: published $version on $repo"
