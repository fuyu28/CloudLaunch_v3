"""Issue #203: read-only comparison for the investigated Siglus build."""

import argparse
import struct
from pathlib import Path

LIMIT = 16 * 1024 * 1024


def read(path):
    with path.open("rb") as source:
        data = source.read(LIMIT + 1)
    if len(data) > LIMIT:
        raise ValueError("input exceeds limit")
    return data


def read_key(exe):
    if exe[:2] != b"MZ":
        raise ValueError("not PE")
    pe = struct.unpack_from("<I", exe, 0x3C)[0]
    if exe[pe:pe + 4] != b"PE\0\0":
        raise ValueError("invalid PE signature")
    machine, count = struct.unpack_from("<HH", exe, pe + 4)
    optional = pe + 24
    size = struct.unpack_from("<H", exe, pe + 20)[0]
    if machine != 0x14C or struct.unpack_from("<H", exe, optional)[0] != 0x10B:
        raise ValueError("only investigated PE32 layout supported")
    rva = 0xADE800 - struct.unpack_from("<I", exe, optional + 28)[0]
    for index in range(count):
        _, address, length, offset = struct.unpack_from("<IIII", exe, optional + size + index * 40 + 8)
        if address <= rva and rva + 256 <= address + length:
            key = exe[offset + rva - address:offset + rva - address + 256]
            if len(key) == 256:
                return key
    raise ValueError("key outside section data")


def unpack_lz(packed):
    if len(packed) < 8:
        raise ValueError("truncated header")
    size, output_size = struct.unpack_from("<II", packed)
    if size != len(packed) or not 0 < output_size <= LIMIT:
        raise ValueError("invalid size")
    out, pos = bytearray(), 8
    while len(out) < output_size:
        if pos >= len(packed):
            raise ValueError("missing flags")
        flags = packed[pos]
        pos += 1
        for bit in range(8):
            if len(out) == output_size:
                break
            if flags & (1 << bit):
                if pos >= len(packed):
                    raise ValueError("truncated literal")
                out.append(packed[pos])
                pos += 1
            else:
                if pos + 2 > len(packed):
                    raise ValueError("truncated reference")
                token = struct.unpack_from("<H", packed, pos)[0]
                pos += 2
                distance, length = token >> 4, (token & 15) + 2
                if not 0 < distance <= len(out) or len(out) + length > output_size:
                    raise ValueError("invalid reference")
                for _ in range(length):
                    out.append(out[-distance])
    if pos != len(packed):
        raise ValueError("trailing bytes")
    return bytes(out)


def decode(raw, key):
    if len(raw) < 12 or len(key) != 256:
        raise ValueError("invalid header or key")
    version, revision, size = struct.unpack_from("<III", raw)
    if (version, revision) != (2, 0) or size != len(raw) - 12:
        raise ValueError("unsupported global.sav header")
    return unpack_lz(bytes(value ^ key[index % 256] for index, value in enumerate(raw[12:])))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ["exe", "before", "after"]:
        parser.add_argument("--" + name, type=Path, required=True)
    args = parser.parse_args()
    try:
        key = read_key(read(args.exe))
        before, after = decode(read(args.before), key), decode(read(args.after), key)
    except (OSError, ValueError, struct.error) as error:
        parser.exit(1, f"analysis failed: {error}\n")
    differences = [i for i in range(min(len(before), len(after))) if before[i] != after[i]]
    print(f"decoded sizes: {len(before)} -> {len(after)}")
    print(f"different overlapping bytes: {len(differences)}")
    for index in differences[:80]:
        print(f"0x{index:x}: {before[index]:02x} -> {after[index]:02x}")
    if len(differences) > 80:
        print("remaining differences omitted")
    if len(before) != len(after):
        print("length differs; trailing bytes excluded from count")


if __name__ == "__main__":
    main()
