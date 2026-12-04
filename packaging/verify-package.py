"""Validate artifact metadata and the same extractor used at installation."""
import hashlib
import json
from pathlib import Path
import sys
import tempfile
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_update as u

directory=Path(sys.argv[1]);target=sys.argv[2]
manifest=u.validate_manifest((directory/("darfinos-update-"+target+".json")).read_bytes(),target)
blob=(directory/manifest["asset"]).read_bytes()
assert len(blob)==manifest["size"] and hashlib.sha256(blob).hexdigest()==manifest["sha256"]
with tempfile.TemporaryDirectory() as temp:
    stage=Path(temp)
    u.extract(blob,stage)
    assert (stage/"darfinos_integration.py").is_file()
    assert (stage/"darfinos_mobile.py").is_file()
    assert (stage/"indie-catalog.json").is_file()
    # ELF machine code (AMD64=62, AArch64=183), not a build for the wrong architecture.
    header=(stage/"darfinos").read_bytes()[:64]
    assert header[:4]==b"\x7fELF" and header[4]==2 and header[5]==1
    assert int.from_bytes(header[18:20],"little")=={"amd64":62,"arm64":183}[target.split("-")[1]]
