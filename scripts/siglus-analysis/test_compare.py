import struct
import unittest

import compare


def packed(payload, size):
    return struct.pack("<II", len(payload) + 8, size) + payload


class DecodeTests(unittest.TestCase):
    def test_overlapping_reference(self):
        self.assertEqual(compare.unpack_lz(packed(b"\x01a\x12\x00", 5)), b"aaaaa")

    def test_invalid_streams(self):
        cases = [b"", packed(b"", 1), packed(b"\x01", 1),
                 packed(b"\x00\x10", 2), packed(b"\x00\x00\x00", 2),
                 packed(b"\x00\x10\x00", 2), packed(b"\x01a\x12\x00", 2),
                 packed(b"\x01ab", 1), packed(b"", compare.LIMIT + 1)]
        for value in cases:
            with self.subTest(value=value), self.assertRaises(ValueError):
                compare.unpack_lz(value)

    def test_global_header(self):
        key = bytes(range(256))
        payload = packed(b"\x07abc", 3)
        encoded = bytes(value ^ key[i % 256] for i, value in enumerate(payload))
        raw = struct.pack("<III", 2, 0, len(encoded)) + encoded
        self.assertEqual(compare.decode(raw, key), b"abc")
        for value in [b"", struct.pack("<I", 1) + raw[4:], raw + b"x"]:
            with self.subTest(value=value), self.assertRaises(ValueError):
                compare.decode(value, key)


if __name__ == "__main__":
    unittest.main()
