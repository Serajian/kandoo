#!/bin/sh
# Makes the certificate that every build is signed with. macOS keeps what the user
# allowed for whoever carries it, so another one makes it ask everybody again.
# Once in the life of Kandoo. Usage: packaging/signing.sh
set -eu
cd "$(dirname "$0")"
key=${KANDOO_SIGNING_KEY:-$HOME/.config/kandoo/signing.key}
[ ! -e "$key" ] && [ ! -e signing.pem ] || { echo "there is one already" >&2; exit 1; }
umask 077
mkdir -p "$(dirname "$key")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cat > "$tmp/conf" <<'CONF'
[req]
distinguished_name = name
x509_extensions = use
prompt = no
[name]
CN = Kandoo
[use]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
CONF
/usr/bin/openssl req -x509 -newkey rsa:3072 -nodes -days 10950 -config "$tmp/conf" -keyout "$key" -out "$tmp/pem" 2>/dev/null
install -m 644 "$tmp/pem" signing.pem
echo "The key is $key. Keep a copy of it in a safe place."
