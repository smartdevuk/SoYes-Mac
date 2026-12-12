"""Inspect both slices, their ad-hoc code hashes and the signed resource manifest.

These checks do not establish an Apple identity, notarization or Gatekeeper status.
"""
from hashlib import sha256
from pathlib import Path
import plistlib
import struct
import sys

contents = Path(sys.argv[1]) / 'Contents'
info = (contents / 'Info.plist').read_bytes()
resources = (contents / '_CodeSignature/CodeResources').read_bytes()
files = plistlib.loads(resources)['files2']
identifier = plistlib.loads(info)['CFBundleIdentifier'].encode()
cpus = {0x01000007: 'x86_64', 0x0100000c: 'arm64'}


def u32(data, offset):
    return struct.unpack_from('>I', data, offset)[0]


def verify_slice(image, cpu, launcher):
    magic, arch, _, kind, ncmd = struct.unpack_from('<5I', image)
    assert magic == 0xfeedfacf and arch == cpu and kind == 2
    pos, libs, sig = 32, [], None
    for _ in range(ncmd):
        cmd, size = struct.unpack_from('<2I', image, pos)
        assert size >= 8
        if cmd == 0x1d:
            start, length = struct.unpack_from('<2I', image, pos + 8)
            sig = image[start:start + length]
        if cmd == 0xc:
            name = struct.unpack_from('<I', image, pos + 8)[0]
            libs.append(image[pos+name:pos+size].split(b'\0')[0])
        pos += size
    assert sig and u32(sig, 0) == 0xfade0cc0
    if launcher:
        for framework in [b'AppKit', b'WebKit']:
            assert any(lib.endswith(b'/' + framework) for lib in libs)
    assert all(lib.startswith((b'/System/Library/', b'/usr/lib/')) for lib in libs)
    blobs = {}
    for i in range(u32(sig, 8)):
        index, off = struct.unpack_from('>2I', sig, 12 + 8*i)
        blobs[index] = sig[off:off + u32(sig, off + 4)]
    cd = blobs[0]
    assert u32(cd, 0) == 0xfade0c02 and u32(cd, 12) & 2
    hashes, ident, special, pages, end = struct.unpack_from('>5I', cd, 16)
    size, alg, _, page = struct.unpack_from('>4B', cd, 36)
    assert size == 32 and alg == 2 and end == start
    stride = 1 << page
    assert pages == (end + stride - 1)//stride
    for n in range(pages):
        digest = sha256(image[n*stride:min((n+1)*stride, end)]).digest()
        assert digest == cd[hashes + n*size:hashes + (n+1)*size], (cpu, n)
    if launcher:
        assert cd[ident:].split(b'\0', 1)[0] == identifier and special >= 3
        for index, data in [(1, info), (3, resources)]:
            assert sha256(data).digest() == cd[hashes-index*size:hashes-(index-1)*size]
    print(f"PASS {cpus[cpu]} · {pages:,} SHA-256 pages · {cd[ident:].split(bytes(1),1)[0].decode()}")
    return sha256(cd).digest()[:20]


def binary(name):
    path = contents / 'MacOS' / name
    assert path.stat().st_mode & 0o111 == 0o111
    data = path.read_bytes()
    assert u32(data, 0) == 0xcafebabe and u32(data, 4) == 2
    found = {}
    for i in range(2):
        cpu, _, offset, size, align = struct.unpack_from('>5I', data, 8 + i*20)
        assert offset % (1 << align) == 0
        found[cpu] = verify_slice(data[offset:offset + size], cpu, name == 'SoYes')
    assert found.keys() == cpus.keys()
    return found.values()


binary('SoYes')
signed_core = files['MacOS/soyes-core']
hashes = list(binary('soyes-core'))
assert signed_core['cdhash'] in hashes
for path in (contents / 'Resources').iterdir():
    key = str(path.relative_to(contents))
    assert sha256(path.read_bytes()).digest() == files[key]['hash2'], key
print('PASS bundle metadata, linked frameworks, nested code and resources')
