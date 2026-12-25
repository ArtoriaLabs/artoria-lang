# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Issue short-lived loopback certificates with an independent implementation.

The directory belongs to TemporaryDirectory. No private keys enter the source
tree or a system trust store. Only the test harness needs the OpenSSL CLI.
https://github.com/golang/go/blob/8b66a5f5102d116d51deb9fcf0619e908ec192ac/src/crypto/x509/verify_test.go#L86-L205
"""

import subprocess

SERVER = (
    "basicConstraints=critical,CA:false",
    "keyUsage=critical,digitalSignature",
    "extendedKeyUsage=serverAuth",
    "subjectAltName=DNS:localhost,DNS:*.test.localhost,IP:127.0.0.1,IP:::1",
)


def ca(depth):
    return (
        f"basicConstraints=critical,CA:true,pathlen:{depth}",
        "keyUsage=critical,keyCertSign,cRLSign",
    )


class Certificates:
    def __init__(self, directory):
        self.directory = directory
        self.serial = 0
        (directory / "request.cnf").write_text("[req]\ndistinguished_name=dn\n[dn]\n", encoding="ascii")

    def openssl(self, *args):
        result = subprocess.run(
            ["openssl", *args], cwd=self.directory, capture_output=True, timeout=20,
        )
        if result.returncode:
            raise RuntimeError(result.stderr.decode(errors="replace"))

    def issue(self, name, issuer=None, extensions=SERVER, *, subject=None, key="ec", pss=False):
        self.serial += 1
        config = self.directory / "extensions.cnf"
        config.write_text("\n".join(extensions) + "\n", encoding="ascii")
        generation = (
            ["-newkey", "rsa:2048"] if key == "rsa" else
            ["-newkey", "ec", "-pkeyopt", f"ec_paramgen_curve:{key if key != 'ec' else 'P-256'}"]
        )
        self.openssl(
            "req", "-new", "-config", "request.cnf", "-nodes", *generation, "-keyout", f"{name}.key",
            "-subj", f"/CN={subject or name}", "-out", "request.csr",
        )
        signing = (
            ["-CA", f"{issuer}.pem", "-CAkey", f"{issuer}.key"] if issuer else
            ["-signkey", f"{name}.key"]
        )
        if pss:
            signing.extend(["-sigopt", "rsa_padding_mode:pss", "-sigopt", "rsa_pss_saltlen:digest"])
        self.openssl(
            "x509", "-req", "-in", "request.csr", *signing, "-sha384", "-days", "2",
            "-set_serial", str(self.serial), "-extfile", config.name, "-out", f"{name}.pem",
        )
        self.openssl("x509", "-in", f"{name}.pem", "-outform", "DER", "-out", f"{name}.der")

    def chain(self, leaf, *parents):
        target = self.directory / f"{leaf}.chain"
        target.write_bytes(b"".join(
            (self.directory / f"{name}.pem").read_bytes() for name in (leaf, *parents)
        ))
        return target

    def prepare(self):
        self.issue("root", None, ca(1), key="rsa")
        self.issue("intermediate", "root", ca(0), key="P-384")
        self.issue("other", None, ca(1), subject="root")
        self.issue("alternate", "root", ca(0), subject="intermediate")
        self.issue("leaf", "intermediate")
        self.issue("rsa", "root", key="rsa", pss=True)
        self.issue("wrong", "intermediate", (*SERVER[:3], "subjectAltName=DNS:127.0.0.1"), subject="localhost")
        self.issue("client", "intermediate", (*SERVER[:2], "extendedKeyUsage=clientAuth", SERVER[3]))
        self.issue("unknown", "intermediate", (*SERVER, "1.2.3.4=critical,DER:05:00"))
        self.issue("extra", "intermediate", ca(0))
        self.issue("deep", "extra")
        self.chain("leaf", "intermediate")
        self.chain("wrong", "intermediate")
        self.chain("rsa")
