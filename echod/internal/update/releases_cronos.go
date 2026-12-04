//go:build !dot && !spot && !panel

package update

// releases is where the Shows' releases are published. This fork follows its own releases, not the
// project's: a project release would replace the fork's app layer (docs/fork-releases.md).
const releases = "https://github.com/dennisyakkz/techo5/releases"

// firmwareKey is the public half of the key this fork's releases are signed with (tools/fork-release.sh).
// Its private half stays on the machine that publishes them.
var firmwareKey = "bcPRHWjynVT7qWWvmU92fHISQQxWX5iMsglJyKVwxhY="
