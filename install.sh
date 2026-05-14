#!/usr/bin/env sh
# shellcheck shell=sh
#
# prodia-cli installer
#
#   curl -fsSL https://raw.githubusercontent.com/prodialabs/prodia-cli/main/install.sh | sh
#
# Inspired by the Amp CLI installer (https://ampcode.com/install.sh).
#
# Environment overrides:
#   PRODIA_HOME       install root (default: $HOME/.prodia)
#   PRODIA_VERSION    pin to a specific release tag (default: latest)
#   PRODIA_NO_SYMLINK skip the ~/.local/bin symlink step (default: unset)
#   PRODIA_NO_MODIFY  never modify shell profiles; just print instructions
#

set -eu

# ---------------------------------------------------------------------------
# configuration
# ---------------------------------------------------------------------------

REPO="prodialabs/prodia-cli"
BIN="prodia"
PRODIA_HOME=${PRODIA_HOME:-"$HOME/.prodia"}
INSTALL_DIR="$PRODIA_HOME/bin"
PRODIA_VERSION=${PRODIA_VERSION:-"latest"}
TMP_DIR=""

# ---------------------------------------------------------------------------
# colored output
# ---------------------------------------------------------------------------

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
	C_RESET="$(printf '\033[0m')"
	C_BLUE="$(printf '\033[34m')"
	C_YELLOW="$(printf '\033[33m')"
	C_RED="$(printf '\033[31m')"
	C_GREEN="$(printf '\033[32m')"
	C_DIM="$(printf '\033[2m')"
	C_BOLD="$(printf '\033[1m')"
else
	C_RESET=""; C_BLUE=""; C_YELLOW=""; C_RED=""; C_GREEN=""; C_DIM=""; C_BOLD=""
fi

log()     { printf '%s[info]%s %s\n'  "$C_BLUE"   "$C_RESET" "$*"; }
warn()    { printf '%s[warn]%s %s\n'  "$C_YELLOW" "$C_RESET" "$*" >&2; }
error()   { printf '%s[error]%s %s\n' "$C_RED"    "$C_RESET" "$*" >&2; }
success() { printf '%s[ok]%s %s\n'    "$C_GREEN"  "$C_RESET" "$*"; }

# ---------------------------------------------------------------------------
# banner
# ---------------------------------------------------------------------------

banner() {
	[ -t 1 ] || return 0
	printf '%s' "$C_BOLD"
	cat <<'EOF'
                     ___
   ___  _______  ___/ (_)__ _
  / _ \/ __/ _ \/ _  / / _ `/
 / .__/_/  \___/\_,_/_/\_,_/
/_/
EOF
	printf '%s\n' "$C_RESET"
	printf '%sthe official prodia cli installer%s\n\n' "$C_DIM" "$C_RESET"
}

# ---------------------------------------------------------------------------
# cleanup / trap
# ---------------------------------------------------------------------------

cleanup() {
	if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
		rm -rf "$TMP_DIR"
	fi
}
trap cleanup EXIT INT TERM HUP

abort() {
	error "$1"
	exit 1
}

# ---------------------------------------------------------------------------
# prerequisites
# ---------------------------------------------------------------------------

command_exists() { command -v "$1" >/dev/null 2>&1; }

need_cmd() {
	if ! command_exists "$1"; then
		abort "required command not found: $1"
	fi
}

check_prereqs() {
	need_cmd uname
	need_cmd mktemp
	need_cmd chmod
	need_cmd mkdir
	need_cmd rm
	need_cmd tr

	# At least one downloader.
	if ! command_exists curl && ! command_exists wget; then
		abort "neither curl nor wget is installed"
	fi

	# At least one sha256 verifier.
	if ! command_exists sha256sum && ! command_exists shasum; then
		warn "no sha256sum/shasum found — checksum verification will be skipped"
	fi
}

# ---------------------------------------------------------------------------
# platform detection
# ---------------------------------------------------------------------------

detect_platform() {
	uname_s=$(uname -s 2>/dev/null || echo unknown)
	uname_m=$(uname -m 2>/dev/null || echo unknown)

	case "$uname_s" in
		Darwin)              OS=darwin ;;
		Linux)               OS=linux ;;
		MINGW*|MSYS*|CYGWIN*) OS=windows ;;
		*) abort "unsupported OS: $uname_s" ;;
	esac

	case "$uname_m" in
		x86_64|amd64)        ARCH=amd64 ;;
		arm64|aarch64)       ARCH=arm64 ;;
		*) abort "unsupported architecture: $uname_m" ;;
	esac

	# Honest about Rosetta — uname -m may report x86_64 even on Apple Silicon.
	if [ "$OS" = "darwin" ] && [ "$ARCH" = "amd64" ]; then
		if [ "$(sysctl -in sysctl.proc_translated 2>/dev/null || echo 0)" = "1" ]; then
			ARCH=arm64
			log "Rosetta detected; using darwin/arm64 binary"
		fi
	fi

	EXT=""
	[ "$OS" = "windows" ] && EXT=".exe"

	ASSET="${BIN}-${OS}-${ARCH}${EXT}"
	log "platform: ${C_BOLD}${OS}/${ARCH}${C_RESET}"
}

# ---------------------------------------------------------------------------
# downloader (curl / wget with snap-curl fallback)
# ---------------------------------------------------------------------------

# Snap's curl is sandboxed and can't see /tmp — detect and warn off.
is_snap_curl() {
	command_exists curl || return 1
	curl_path=$(command -v curl)
	case "$curl_path" in
		/snap/*) return 0 ;;
	esac
	return 1
}

download() {
	# download URL DEST
	url=$1
	dest=$2

	if command_exists curl && ! is_snap_curl; then
		curl --fail --silent --show-error --location --output "$dest" "$url"
	elif command_exists wget; then
		wget --quiet --output-document="$dest" "$url"
	elif command_exists curl; then
		warn "using snap curl; falling back may fail — consider installing apt's curl"
		curl --fail --silent --show-error --location --output "$dest" "$url"
	else
		abort "no curl or wget available"
	fi
}

# ---------------------------------------------------------------------------
# version resolution
# ---------------------------------------------------------------------------

fetch_latest_version() {
	if [ "$PRODIA_VERSION" != "latest" ]; then
		echo "$PRODIA_VERSION"
		return
	fi
	api_url="https://api.github.com/repos/${REPO}/releases/latest"
	tmp="$TMP_DIR/release.json"
	if ! download "$api_url" "$tmp" 2>/dev/null; then
		abort "could not fetch release info from $api_url"
	fi
	# Minimal JSON scrape — avoids a jq dep.
	tag=$(grep -m1 '"tag_name":' "$tmp" | tr -d ' ",' | sed 's/tag_name://')
	if [ -z "$tag" ]; then
		abort "could not parse latest release tag (is there a published release yet?)"
	fi
	echo "$tag"
}

# ---------------------------------------------------------------------------
# checksum
# ---------------------------------------------------------------------------

sha256_of() {
	if command_exists sha256sum; then
		sha256sum "$1" | awk '{print $1}'
	elif command_exists shasum; then
		shasum -a 256 "$1" | awk '{print $1}'
	else
		echo ""
	fi
}

verify_checksum() {
	# verify_checksum FILE EXPECTED-SUMS-FILE NAME
	file=$1
	sums=$2
	name=$3

	got=$(sha256_of "$file")
	if [ -z "$got" ]; then
		warn "skipping checksum verification (no sha256 tool)"
		return 0
	fi

	want=$(awk -v n="$name" '$2 == n || $2 == "*"n {print $1; exit}' "$sums")
	if [ -z "$want" ]; then
		warn "no checksum entry for $name; skipping"
		return 0
	fi

	if [ "$got" != "$want" ]; then
		error "checksum mismatch for $name"
		error "  expected: $want"
		error "  got:      $got"
		exit 1
	fi
	log "checksum ok ($name)"
}

# ---------------------------------------------------------------------------
# install
# ---------------------------------------------------------------------------

install_binary() {
	version=$1

	base="https://github.com/${REPO}/releases/download/${version}"
	asset_url="${base}/${ASSET}"
	sums_url="${base}/checksums.txt"

	log "downloading $ASSET ($version)"
	asset_path="$TMP_DIR/$ASSET"
	if ! download "$asset_url" "$asset_path"; then
		abort "failed to download $asset_url"
	fi

	sums_path="$TMP_DIR/checksums.txt"
	if download "$sums_url" "$sums_path" 2>/dev/null; then
		verify_checksum "$asset_path" "$sums_path" "$ASSET"
	else
		warn "no checksums.txt at $sums_url; skipping verification"
	fi

	mkdir -p "$INSTALL_DIR"
	target="$INSTALL_DIR/${BIN}${EXT}"
	mv "$asset_path" "$target"
	chmod +x "$target"
	success "installed $BIN to $target"
}

# ---------------------------------------------------------------------------
# PATH wiring
# ---------------------------------------------------------------------------

dir_in_path() {
	# Returns 0 if $1 appears in PATH.
	case ":$PATH:" in
		*":$1:"*) return 0 ;;
		*) return 1 ;;
	esac
}

try_symlink() {
	# try_symlink DIR
	dir=$1
	[ -d "$dir" ] || return 1
	dir_in_path "$dir" || return 1

	# Need write access without sudo.
	if [ ! -w "$dir" ]; then
		return 1
	fi

	link="$dir/${BIN}"
	ln -sf "$INSTALL_DIR/${BIN}${EXT}" "$link" 2>/dev/null || return 1
	log "symlinked $link → $INSTALL_DIR/${BIN}${EXT}"
	return 0
}

profile_for_shell() {
	# Pick the shell config file to append a PATH export to.
	shell_name=$(basename "${SHELL:-sh}")
	case "$shell_name" in
		zsh)  echo "$HOME/.zshrc" ;;
		bash)
			# Prefer .bashrc on Linux, .bash_profile on macOS (the canonical login file).
			if [ "$OS" = "darwin" ] && [ -f "$HOME/.bash_profile" ]; then
				echo "$HOME/.bash_profile"
			else
				echo "$HOME/.bashrc"
			fi
			;;
		fish) echo "$HOME/.config/fish/config.fish" ;;
		*)    echo "$HOME/.profile" ;;
	esac
}

append_path_export() {
	profile=$1
	mkdir -p "$(dirname "$profile")"
	case "$profile" in
		*config.fish)
			printf '\n# added by prodia installer\nfish_add_path %s\n' "$INSTALL_DIR" >> "$profile"
			;;
		*)
			# shellcheck disable=SC2016 # $PATH is intentionally written literally to the profile
			printf '\n# added by prodia installer\nexport PATH="%s:$PATH"\n' "$INSTALL_DIR" >> "$profile"
			;;
	esac
	success "added $INSTALL_DIR to PATH in $profile"
	log   "restart your shell or run: ${C_BOLD}source $profile${C_RESET}"
}

wire_path() {
	if dir_in_path "$INSTALL_DIR"; then
		log "$INSTALL_DIR already on PATH"
		return 0
	fi

	if [ "${PRODIA_NO_SYMLINK:-}" = "" ]; then
		# Prefer symlinking into an existing PATH dir without touching configs.
		try_symlink "$HOME/.local/bin" && return 0
		try_symlink "/usr/local/bin"   && return 0
	fi

	if [ "${PRODIA_NO_MODIFY:-}" != "" ]; then
		warn "$INSTALL_DIR is not on PATH"
		log  "add this to your shell profile:"
		# shellcheck disable=SC2016 # we want a literal "$PATH" in the printed snippet
		printf '    %sexport PATH="%s:$PATH"%s\n' "$C_BOLD" "$INSTALL_DIR" "$C_RESET"
		return 0
	fi

	profile=$(profile_for_shell)
	append_path_export "$profile"
}

# ---------------------------------------------------------------------------
# post-install
# ---------------------------------------------------------------------------

post_install_hints() {
	echo
	success "${C_BOLD}prodia installed${C_RESET}"
	echo
	printf '  %s%s%s   sign in with your v2 token\n'         "$C_DIM" "$BIN auth login"  "$C_RESET"
	printf '  %s%s%s         interactive image generation\n' "$C_DIM" "$BIN generate"    "$C_RESET"
	printf '  %s%s%s            list curated job types\n'    "$C_DIM" "$BIN types"       "$C_RESET"
	echo
	log "docs: https://github.com/${REPO}"
}

# ---------------------------------------------------------------------------
# main
# ---------------------------------------------------------------------------

main() {
	banner

	check_prereqs
	detect_platform

	TMP_DIR=$(mktemp -d 2>/dev/null || mktemp -d -t prodia-install)
	[ -d "$TMP_DIR" ] || abort "failed to create temp dir"

	version=$(fetch_latest_version)
	log "version: ${C_BOLD}${version}${C_RESET}"

	install_binary "$version"
	wire_path
	post_install_hints
}

main "$@"
