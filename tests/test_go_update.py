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

    def test_retained_snapshot_content(self):
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp);left=d/"a";right=d/"b";left.mkdir();right.mkdir()
            (left/"f").write_text("same");(right/"f").write_text("same")
            self.assertTrue(u.same_tree(left,right))
            (right/"f").write_text("modified")
            self.assertFalse(u.same_tree(left,right))
            (right/"f").unlink();(right/"f").symlink_to(left/"f")
            with self.assertRaises(ValueError): u.same_tree(left,right)
    def test_signed_offline_bootstrap(self):
        import hashlib,shutil,subprocess
        from unittest.mock import patch
        if not shutil.which("openssl"): self.skipTest("openssl unavailable")
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp);assets=d/"assets";assets.mkdir()
            key=d/"private.pem";pub=d/"public.pem"
            subprocess.run(["openssl","genpkey","-algorithm","ED25519","-out",str(key)],check=True,capture_output=True)
            subprocess.run(["openssl","pkey","-in",str(key),"-pubout","-out",str(pub)],check=True,capture_output=True)
            name="darfinos-app-1-linux-amd64.tar.gz"
            with tarfile.open(assets/name,"w:gz") as tar:
                for file in u.RELEASE_REQUIRED:
                    body=b"#!/bin/sh\nexit 0\n" if file=="darfinos" else b"fixture"
                    info=tarfile.TarInfo(file);info.size=len(body);info.mode=0o755 if file=="darfinos" else 0o644
                    tar.addfile(info,io.BytesIO(body))
            blob=(assets/name).read_bytes()
            manifest=assets/"darfinos-update-linux-amd64.json"
            manifest.write_text(json.dumps({"schema":1,"sequence":1,"target":"linux-amd64","asset":name,"sha256":hashlib.sha256(blob).hexdigest(),"size":len(blob)}))
            subprocess.run(["openssl","pkeyutl","-sign","-inkey",str(key),"-rawin","-in",str(manifest),"-out",str(manifest)+".sig"],check=True,capture_output=True)
            with patch.object(u,"target",return_value="linux-amd64"):
                link=d/"bin/darfinos"
                u.bootstrap(d/"data",d/"config",link,pub,assets)
                self.assertTrue(link.is_symlink())
                self.assertEqual((d/"data/highest-sequence").read_text(),"1")
                self.assertEqual((d/"config/update-public.pem").read_bytes(),pub.read_bytes())
                with self.assertRaises(ValueError): u.bootstrap(d/"data",d/"config",link,pub,assets)
                (assets/name).write_bytes(blob[:-1]+bytes([blob[-1]^1]))
                with self.assertRaises(ValueError): u.bootstrap(d/"bad",d/"badconf",d/"badbin/darfinos",pub,assets)
                self.assertFalse((d/"badbin/darfinos").exists())

    def test_preview_verifier_policy(self):
        from unittest.mock import patch
        from types import SimpleNamespace
        raw=json.dumps({"schema":1,"sequence":1,"target":"linux-amd64","asset":"darfinos-app-1-linux-amd64.tar.gz","sha256":"a"*64,"size":123}).encode()
        with patch.object(u.shutil,"which",return_value="/usr/bin/gh"),patch.object(u.subprocess,"run",return_value=SimpleNamespace(returncode=0)) as run:
            self.assertEqual(u.verified_preview(raw,"linux-amd64")["sequence"],1)
            args=run.call_args.args[0]
            self.assertIn(u.PREVIEW_WORKFLOW,args)
            self.assertIn("refs/heads/main",args)
            self.assertIn("--deny-self-hosted-runners",args)
        with patch.object(u.shutil,"which",return_value="/usr/bin/gh"),patch.object(u.subprocess,"run",return_value=SimpleNamespace(returncode=1)):
            with self.assertRaises(ValueError): u.verified_preview(raw,"linux-amd64")
    def test_preview_bootstrap_requires_explicit_channel(self):
        from unittest.mock import patch
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp)
            with patch.object(u.shutil,"which",return_value="/bin/test"):
                with self.assertRaises(ValueError): u.bootstrap(d/"data",d/"config",d/"bin/darfinos")

    def test_attested_channel_includes_regular_suite_release(self):
        from unittest.mock import patch
        assets=[{"name":"darfinos-preview-linux-amd64.json"}]
        releases=[{"tag_name":"v1.1.0-rc2","draft":True,"prerelease":True,"assets":assets},
                  {"tag_name":"v1.1.0-rc1","draft":False,"prerelease":True,"assets":assets},
                  {"tag_name":"v0.1.0-rc455","draft":False,"prerelease":True,"assets":assets},
                  {"tag_name":"v0.1.1","draft":False,"prerelease":False,"assets":assets},
                  {"tag_name":"v0.1.0","draft":False,"prerelease":False,"assets":assets}]
        with patch.object(u.urllib.request,"urlopen",return_value=io.BytesIO(json.dumps(releases).encode())):
            self.assertEqual(u.preview_base("linux-amd64"),"https://github.com/AlanDarfin/DarfinOS/releases/download/v1.1.0-rc1/")
        # Discovery does not relax the attestation verification in verified_preview.
