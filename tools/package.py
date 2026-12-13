"""Build one native, universal SoYes.app and a script-free macOS package."""
from hashlib import sha256
from pathlib import Path
import os
import json
import shutil
import subprocess
import re
import plistlib
import sys
import llvm

os.chdir(Path(__file__).resolve().parents[1])
version = json.loads(Path('package.json').read_text())['version']
out = Path('out')
downloads = Path('downloads')
for path in (out, downloads):
    path.mkdir(exist_ok=True)

os.environ.setdefault("SOURCE_DATE_EPOCH", "1797033600")


def run(*args, **kwargs):
    subprocess.run(args, check=True, **kwargs)


def notice(text, license):
    return '\n\n' + text + '\n' + ('=' * len(text)) + '\n\n' + license.read_text(encoding='utf8').strip()

def licenses():
    data = 'SoYes ' + version + ' • Open source licences\n\n' + Path('LICENSE').read_text(encoding='utf8') + '\nThird-party notices'
    go = Path(subprocess.check_output(['go', 'env', 'GOROOT'], text=True).strip())
    data += notice('Go runtime and standard library', go / 'LICENSE')
    for dep in re.findall(r'^\s*([^\s]+) v[0-9].*$', Path('go.mod').read_text(), flags=re.M):
        module = Path(subprocess.check_output(['go', 'list', '-m', '-f', '{{.Dir}}', dep], text=True).strip())
        path = next(p for p in (module/'LICENSE', module/'UNLICENSE', module/'LICENSE.txt',module/'LICENSE.md') if p.exists())
        data += notice(dep, path)
    for dep in ['react','react-dom','scheduler','qrcode.react','lucide-react','media-captions','@fontsource-variable/inter',
                '@fontsource-variable/space-grotesk','@fontsource/ibm-plex-mono']:
        data += notice(dep, Path('node_modules')/dep/'LICENSE')
    data += '\n\nQR Code generator library (TypeScript)\nCopyright (c) Project Nayuki. MIT licence as reproduced above.\n'
    data += notice('LAME / @breezystack/lamejs 1.2.7 (LGPL) · https://lame.sourceforge.io/',Path('node_modules/@breezystack/lamejs/LICENSE'))
    data += '\nThe unmodified encoder is a separate script. To replace it, see third_party/README.md in the source repository.\n'
    data += notice('GNU Lesser General Public License v3', Path('third_party/LGPL-3.0.txt'))
    data += notice('GNU General Public License v3', Path('third_party/GPL-3.0.txt'))
    Path('NOTICES.txt').write_text(data + '\n', encoding='utf8')


def build(app):
    contents = app / 'Contents'
    macos = contents / 'MacOS'
    resources = contents / 'Resources'
    macos.mkdir(parents=True)
    resources.mkdir()
    shutil.copyfile('desktop/Info.plist', contents / 'Info.plist')
    plist = plistlib.loads((contents / 'Info.plist').read_bytes())
    assert plist['CFBundleShortVersionString'] == version
    run('node', 'tools/icon.cjs', resources / 'SoYes.icns')
    for file in ('GUIDE.md', 'NOTICES.txt'):
        shutil.copyfile(file, resources / file)

    native = sys.platform == 'darwin'
    for arch, goarch in (('arm64', 'arm64'), ('x86_64', 'amd64')):
        env = {**os.environ, 'GOARCH': goarch, 'GOOS': 'darwin', 'CGO_ENABLED': '0'}
        run('go', 'build', '-buildvcs=false', '-trimpath', '-ldflags', '-s -w',
            '-o', out / ('soyes-core-' + arch), '.', env=env)
        launcher = out / ('SoYes-' + arch)
        if native:
            run('xcrun', 'clang', '-arch', arch, '-mmacosx-version-min=13.0',
                '-Os', '-fobjc-arc', '-fblocks', '-Wall', 'desktop/main.m',
                '-framework', 'Cocoa', '-framework', 'WebKit', '-o', launcher)
        else:
            llvm.compile_launcher(arch, launcher)

    lipo = 'lipo' if native else llvm.tool('llvm-lipo')
    for name in ('SoYes', 'soyes-core'):
        binary = macos / name
        run(lipo, '-create', out / (name + '-arm64'), out / (name + '-x86_64'),
            '-output', binary)
        binary.chmod(0o755)

    if native:
        for path in (macos / 'soyes-core', app):
            run('codesign', '--force', '--sign', '-', '--timestamp=none', path)
        run('codesign', '--verify', '--strict', '--deep', '--verbose=2', app)
    else:
        run('rcodesign', 'sign', '--timestamp-url', 'none', app)
    for name in ('SoYes', 'soyes-core'):
        run(lipo, macos / name, '-verify_arch', 'arm64', 'x86_64')
    return plist


def package():
    run('npm', 'run', 'build')
    run('go', 'test', './...')
    licenses()
    stage = out / 'payload'
    if stage.exists():
        shutil.rmtree(stage)
    app = stage / 'SoYes.app'
    plist = build(app)
    pkg = downloads / f'SoYes-{version}-mac-universal.pkg'
    pkg.unlink(missing_ok=True)
    identifier = plist['CFBundleIdentifier'] + '.pkg'
    if sys.platform == 'darwin':
        run('pkgbuild', '--root', stage, '--identifier', identifier, '--version', version,
            '--install-location', '/Applications', '--ownership', 'recommended', pkg)
        run('pkgutil', '--payload-files', pkg)
    else:
        run('macospkg', 'build', stage, pkg, '--identifier', identifier, '--version', version,
            '--install-location', '/Applications', '--ownership', 'recommended',
            '--min-os-version', '13.0', '--no-bundle-relocation')
        verify = out / 'unpacked'
        if verify.exists():
            shutil.rmtree(verify)
        run('macospkg', 'extract', '--verify', pkg, verify)
        for file in stage.rglob('*'):
            if file.is_file():
                other = verify / file.relative_to(stage)
                assert file.read_bytes() == other.read_bytes(), file
                assert (file.stat().st_mode & 0o111) == (other.stat().st_mode & 0o111), file
    pkg.chmod(0o644)
    run(sys.executable, 'tests/bundle.py', app)
    checks = sha256(pkg.read_bytes()).hexdigest() + '  ' + pkg.name + '\n'
    (downloads / 'SHA256SUMS').write_text(checks, encoding='ascii')
    print(checks)


if __name__ == '__main__':
    package()
