import io
import json
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_update as u

class UpdateTests(unittest.TestCase):
    def test_manifest(self):
        m={"schema":1,"sequence":5,"target":"linux-amd64","asset":"darfinos-app-5-linux-amd64.tar.gz","sha256":"a"*64,"size":123}
        self.assertEqual(u.validate_manifest(json.dumps(m).encode(),"linux-amd64")["sequence"],5)
        m["asset"]="../evil"
        with self.assertRaises(ValueError): u.validate_manifest(json.dumps(m).encode(),"linux-amd64")
    def test_traversal_and_links(self):
        for name,kind in [("../evil",tarfile.REGTYPE),("bad",tarfile.SYMTYPE)]:
            raw=io.BytesIO()
            with tarfile.open(fileobj=raw,mode="w:gz") as t:
                info=tarfile.TarInfo(name);info.type=kind
                if kind==tarfile.SYMTYPE: info.linkname="/etc/passwd"
                t.addfile(info)
            with tempfile.TemporaryDirectory() as temp:
                with self.assertRaises(ValueError): u.extract(raw.getvalue(),Path(temp))
    def test_snapshot(self):
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp);v=d/"versions"/("a"*40);v.mkdir(parents=True)
            for name in u.REQUIRED: (v/name).touch()
            self.assertEqual(u.snapshot(v,d),v)
            with self.assertRaises(ValueError): u.snapshot(d,d)

    def test_signature_roundtrip(self):
        import shutil,subprocess
        if not shutil.which("openssl"): self.skipTest("openssl unavailable")
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp);key=d/"private.pem";pub=d/"public.pem";msg=d/"manifest";sig=d/"signature"
            subprocess.run(["openssl","genpkey","-algorithm","ED25519","-out",str(key)],check=True,capture_output=True)
            subprocess.run(["openssl","pkey","-in",str(key),"-pubout","-out",str(pub)],check=True,capture_output=True)
            raw=json.dumps({"schema":1,"sequence":1,"target":"linux-amd64","asset":"darfinos-app-1-linux-amd64.tar.gz","sha256":"a"*64,"size":123}).encode()
            msg.write_bytes(raw)
            subprocess.run(["openssl","pkeyutl","-sign","-inkey",str(key),"-rawin","-in",str(msg),"-out",str(sig)],check=True,capture_output=True)
            self.assertEqual(u.verify_manifest(raw,sig.read_bytes(),pub,"linux-amd64")["sequence"],1)
            with self.assertRaises(ValueError): u.verify_manifest(raw+b" ",sig.read_bytes(),pub,"linux-amd64")
    def test_bootstrap_preserves_existing_command(self):
        from unittest.mock import patch
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp);key=d/"key";key.write_text("test key")
            link=d/"bin/darfinos";link.parent.mkdir();link.write_text("existing")
            with patch.object(u,"target",return_value="linux-amd64"),patch.object(u.shutil,"which",return_value="/bin/test"):
                with self.assertRaises(ValueError): u.bootstrap(d/"data",d/"config",link,key)
            self.assertEqual(link.read_text(),"existing")
