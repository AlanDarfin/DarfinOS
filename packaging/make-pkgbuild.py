"""Generate local-asset PKGBUILD; not an AUR publication."""
import json
from pathlib import Path
import sys
directory=Path(sys.argv[1]);target=sys.argv[2]
assert target in ("linux-amd64","linux-arm64")
m=json.loads((directory/("darfinos-update-"+target+".json")).read_text())
arch={"linux-amd64":"x86_64","linux-arm64":"aarch64"}[target]
assert m["asset"]==f"darfinos-app-{int(m['sequence'])}-{target}.tar.gz"
assert len(m["sha256"])==64 and all(c in "0123456789abcdef" for c in m["sha256"])
body=f"""pkgname=darfinos-app
pkgver=0.1.{int(m['sequence'])}
pkgrel=1
pkgdesc='DarfinOS terminal control center'
arch=('{arch}')
url='https://github.com/AlanDarfin/DarfinOS'
license=('MIT')
depends=('python' 'bash' 'openssl' 'ncurses' 'curl')
source=('{m['asset']}')
sha256sums=('{m['sha256']}')
noextract=('{m['asset']}')
options=('!strip')
package() {{
    install -d "$pkgdir/usr/lib/darfinos-app" "$pkgdir/usr/bin"
    tar -xzf "$srcdir/{m['asset']}" -C "$pkgdir/usr/lib/darfinos-app" --no-same-owner
    ln -s /usr/lib/darfinos-app/darfinos "$pkgdir/usr/bin/darfinos"
    install -Dm644 "$pkgdir/usr/lib/darfinos-app/LICENSE" "$pkgdir/usr/share/licenses/$pkgname/LICENSE"
}}
"""
(directory/"PKGBUILD").write_text(body)
