#!/usr/bin/env sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
test_root=$(mktemp -d "${TMPDIR:-/tmp}/skills-manager-installer-test.XXXXXX")
trap 'rm -rf "$test_root"' EXIT HUP INT TERM
fixture_dir="$test_root/release"
install_dir="$test_root/dir with spaces/bin"
archive_root="$test_root/archive"
mkdir -p "$fixture_dir" "$archive_root"

platform_os=$(uname -s)
case "$platform_os" in
  Linux) platform_os=linux ;;
  Darwin) platform_os=darwin ;;
  *) printf '%s\n' "teste do instalador: SO '$platform_os' não suportado" >&2; exit 1 ;;
esac
platform_arch=$(uname -m)
case "$platform_arch" in
  x86_64|amd64) platform_arch=amd64 ;;
  arm64|aarch64) platform_arch=arm64 ;;
  *) printf '%s\n' "teste do instalador: arquitetura '$platform_arch' não suportada" >&2; exit 1 ;;
esac

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  else
    shasum -a 256 "$1" | awk '{ print $1 }'
  fi
}

assert_install_fails_with() {
  expected_fragment="$1"
  shift
  stderr_file="$test_root/stderr.txt"
  set +e
  "$@" >/dev/null 2>"$stderr_file"
  status=$?
  set -e
  [ "$status" -ne 0 ] || { printf '%s\n' "teste do instalador: esperado falha contendo '$expected_fragment'" >&2; exit 1; }
  grep -F "$expected_fragment" "$stderr_file" >/dev/null 2>&1 || {
    printf 'teste do instalador: stderr %q não contém %q\n' "$(cat "$stderr_file")" "$expected_fragment" >&2
    exit 1
  }
}

archive_name="skills-manager_${platform_os}_${platform_arch}.tar.gz"
printf '%s\n' '#!/bin/sh' 'printf "fixture\\n"' > "$archive_root/skills-manager"
chmod 0755 "$archive_root/skills-manager"
tar -czf "$fixture_dir/$archive_name" -C "$archive_root" skills-manager
sha256=$(sha256_of "$fixture_dir/$archive_name")
mkdir -p "$install_dir"
printf '%s\n' 'binário anterior' > "$install_dir/skills-manager"

# 1. Rejeita URL não HTTPS fora do modo de teste
assert_install_fails_with "não é HTTPS" \
  env SKILLS_MANAGER_DOWNLOAD_BASE_URL=http://example.com/release \
      SKILLS_MANAGER_INSTALL_DIR="$install_dir" \
      SKILLS_MANAGER_VERSION=v0.1.0 \
      sh "$script_dir/install.sh"

# 2. Checksum divergente falha e preserva binário anterior
printf '%s  %s\n' '0000000000000000000000000000000000000000000000000000000000000000' "$archive_name" > "$fixture_dir/skills-manager_checksums.txt"
assert_install_fails_with "checksum divergente" \
  env SKILLS_MANAGER_TEST_MODE=1 \
      SKILLS_MANAGER_DOWNLOAD_BASE_URL=fixture://release \
      SKILLS_MANAGER_CURL_BIN="$script_dir/test-support/fake-curl.sh" \
      SKILLS_MANAGER_FIXTURE_DIR="$fixture_dir" \
      SKILLS_MANAGER_INSTALL_DIR="$install_dir" \
      SKILLS_MANAGER_VERSION=v0.1.0 \
      sh "$script_dir/install.sh"
[ "$(cat "$install_dir/skills-manager")" = 'binário anterior' ] || { printf '%s\n' 'teste do instalador: checksum divergente substituiu o binário' >&2; exit 1; }

# 3. Tarball contendo symlink no lugar do binário é rejeitado
symlink_archive_root="$test_root/symlink-archive"
symlink_fixture_dir="$test_root/symlink-release"
mkdir -p "$symlink_archive_root" "$symlink_fixture_dir"
ln -s /etc/hosts "$symlink_archive_root/skills-manager"
tar -czf "$symlink_fixture_dir/$archive_name" -C "$symlink_archive_root" skills-manager
symlink_sha=$(sha256_of "$symlink_fixture_dir/$archive_name")
printf '%s  %s\n' "$symlink_sha" "$archive_name" > "$symlink_fixture_dir/skills-manager_checksums.txt"
assert_install_fails_with "esperado um binário regular" \
  env SKILLS_MANAGER_TEST_MODE=1 \
      SKILLS_MANAGER_DOWNLOAD_BASE_URL=fixture://release \
      SKILLS_MANAGER_CURL_BIN="$script_dir/test-support/fake-curl.sh" \
      SKILLS_MANAGER_FIXTURE_DIR="$symlink_fixture_dir" \
      SKILLS_MANAGER_INSTALL_DIR="$install_dir" \
      SKILLS_MANAGER_VERSION=v0.1.0 \
      sh "$script_dir/install.sh"

# 4. Checksum válido em letras maiúsculas com CRLF instala corretamente (inclusive com espaços no destino)
upper_sha256=$(printf '%s\n' "$sha256" | tr '[:lower:]' '[:upper:]')
printf '%s  %s\r\n' "$upper_sha256" "$archive_name" > "$fixture_dir/skills-manager_checksums.txt"

SKILLS_MANAGER_TEST_MODE=1 \
SKILLS_MANAGER_DOWNLOAD_BASE_URL=fixture://release \
SKILLS_MANAGER_CURL_BIN="$script_dir/test-support/fake-curl.sh" \
SKILLS_MANAGER_FIXTURE_DIR="$fixture_dir" \
SKILLS_MANAGER_INSTALL_DIR="$install_dir" \
SKILLS_MANAGER_VERSION=v0.1.0 \
sh "$script_dir/install.sh"

[ -x "$install_dir/skills-manager" ] || { printf '%s\n' 'teste do instalador: binário não instalado' >&2; exit 1; }
[ "$("$install_dir/skills-manager")" = 'fixture' ] || { printf '%s\n' 'teste do instalador: binário instalado não executou' >&2; exit 1; }
printf '%s\n' 'instalador POSIX validado com fixtures locais'
