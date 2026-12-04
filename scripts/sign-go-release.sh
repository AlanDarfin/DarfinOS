#!/usr/bin/env bash
# Offline signing only; private key is supplied from outside the checkout.
set -euo pipefail
[[ $# == 2 ]] || { echo "Uso: $0 /caminho/chave-privada.pem dist/darfinos-update-linux-amd64.json"; exit 2; }
key=$1
manifest=$2
[[ -f "$key" && -f "$manifest" && ! -e "$manifest.sig" ]] || exit 2
python3 - "$manifest" <<'PY'
import hashlib,json,sys
from pathlib import Path
p=Path(sys.argv[1]);m=json.loads(p.read_text());asset=m["asset"]
if Path(asset).name!=asset: raise ValueError("Asset inválido")
b=(p.parent/asset).read_bytes()
if len(b)!=m["size"] or hashlib.sha256(b).hexdigest()!=m["sha256"]: raise ValueError("Manifesto não corresponde ao arquivo")
PY
umask 077
openssl pkeyutl -sign -inkey "$key" -rawin -in "$manifest" -out "$manifest.sig"
[[ $(wc -c <"$manifest.sig") == 64 ]] || { rm -f -- "$manifest.sig"; exit 2; }
