#!/usr/bin/env python3
"""Generate the data-only IPS32 key-swap patch for Minecraft Dungeons v1.17.0.0.

Swaps the 799-byte RSA-4096 SubjectPublicKeyInfo PEM pinned in main's .rodata
at memory offset 0x633B893 (NSO header-included IPS32 offset 0x633B993) for
OpenPak's RSA-4096 entitlements public key so POST /entitlements/nintendo RS256
JWT signatures verify cleanly. Zero instructions are modified.
"""
import argparse
import hashlib
import pathlib
import struct

BUILD_ID = "13F573E3017996E41E3018A128EA694400000000000000000000000000000000"
NSO_MEM_OFFSET = 0x0633B893
IPS32_OFFSET = NSO_MEM_OFFSET + 0x100
EXPECTED_LEN = 799
ORIG_SHA1 = "29708fbcea644a78a948719b946e5abce8220c36"


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--pub", default=str(pathlib.Path(__file__).with_name("openpak_mcd_pub.pem")))
    ap.add_argument("--out", default=str(pathlib.Path(__file__).with_name(f"{BUILD_ID}.ips")))
    ap.add_argument("--inc", default="", help="Optional C++ header (.inc) output for Harbor builtin patches")
    args = ap.parse_args()

    pub = pathlib.Path(args.pub).read_bytes().rstrip(b"\r\n")
    if len(pub) != EXPECTED_LEN:
        raise SystemExit(f"public key PEM must be exactly {EXPECTED_LEN} bytes (got {len(pub)})")
    if not (pub.startswith(b"-----BEGIN PUBLIC KEY-----\n") and pub.endswith(b"\n-----END PUBLIC KEY-----")):
        raise SystemExit("public key PEM header/footer mismatch")

    ips = bytearray(b"IPS32")
    ips += struct.pack(">IH", IPS32_OFFSET, len(pub))
    ips += pub
    ips += b"EEOF"

    out_path = pathlib.Path(args.out)
    out_path.write_bytes(ips)
    sha256 = hashlib.sha256(ips).hexdigest()
    print(f"wrote {out_path} ({len(ips)} bytes, sha256={sha256})")

    if args.inc:
        lines = [
            f"// {BUILD_ID}.ips, {len(ips)} bytes,",
            f"// sha256 {sha256}",
            f"// (common/minecraft-dungeons/tools/mcd-key-patch). One IPS32 record: {len(pub)} bytes at 0x{IPS32_OFFSET:X}.",
            f"constexpr std::array<u8, {len(ips)}> McdKeyIps{{",
        ]
        for i in range(0, len(ips), 16):
            chunk = ", ".join(f"0x{b:02X}" for b in ips[i : i + 16])
            lines.append(f"    {chunk},")
        lines.append("};")
        lines.append("")
        pathlib.Path(args.inc).write_text("\n".join(lines), encoding="utf-8")
        print(f"wrote {args.inc}")


if __name__ == "__main__":
    main()
