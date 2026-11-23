#!/usr/bin/env python3
"""arm64 + amd64 macOS 실행 파일을 하나의 유니버설 실행 파일로 합칩니다 (macOS의 lipo와 같은 일).
사용법: python3 macfat.py 출력파일 arm64파일 amd64파일"""
import struct, sys

CPU = {"arm64": (0x0100000C, 0), "amd64": (0x01000007, 3)}
ALIGN = 14  # 16KB


def main(out, arm, amd):
    parts = [(CPU["arm64"], open(arm, "rb").read()), (CPU["amd64"], open(amd, "rb").read())]
    head = struct.pack(">II", 0xCAFEBABE, len(parts))
    off = 8 + 20 * len(parts)
    table, body = b"", b""
    for (cpu, sub), data in parts:
        off = (off + (1 << ALIGN) - 1) // (1 << ALIGN) * (1 << ALIGN)
        table += struct.pack(">IIIII", cpu, sub, off, len(data), ALIGN)
        body_off = off - (8 + 20 * len(parts))
        body = body.ljust(body_off, b"\0") + data
        off += len(data)
    with open(out, "wb") as f:
        f.write(head + table + body)


if __name__ == "__main__":
    main(*sys.argv[1:4])
