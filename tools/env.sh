# Process-only Go settings. Source it; it changes no system settings. A PC that
# keeps its tools elsewhere says so in tools/local.sh, which is not committed.
here="$(dirname "${BASH_SOURCE[0]:-$0}")"
if [ -f "$here/local.sh" ]; then . "$here/local.sh"; fi
export GOTOOLCHAIN=local
export CGO_ENABLED=0
