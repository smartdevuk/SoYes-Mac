"""SDK-free LLVM launcher build for Linux release checks.

Compile the same Objective-C launcher as on a Mac. Generate narrow TAPI link
interfaces for the Apple libraries it imports. These text files have no code
and are never shipped. The normal Mac build uses the system SDK instead.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess


def tool(name):
    requested = os.environ.get("LLVM_SUFFIX", "-19")
    return shutil.which(name + requested) or shutil.which(name) or name + requested


def classes(names):
    return ["_OBJC_CLASS_$_" + name for name in names.split()]


def framework(name, version):
    return f"/System/Library/Frameworks/{name}.framework/Versions/{version}/{name}"


def interfaces(output):
    # Only public symbols referenced by this launcher or Clang's ARC runtime.
    interfaces = {
        "/usr/lib/libSystem.B.dylib": """
            dyld_stub_binder __Block_object_assign __Block_object_dispose
            __NSConcreteStackBlock __NSConcreteGlobalBlock __Unwind_Resume
            ___stack_chk_fail ___stack_chk_guard _memcpy _memmove _memset ___bzero
        """.split(),
        "/usr/lib/libobjc.A.dylib": """
            _OBJC_CLASS_$_NSObject _OBJC_METACLASS_$_NSObject
            ___objc_personality_v0 __objc_empty_cache _objc_alloc _objc_alloc_init
            _objc_autoreleasePoolPop _objc_autoreleasePoolPush _objc_autoreleaseReturnValue
            _objc_copyWeak _objc_destroyWeak _objc_getProperty _objc_initWeak _objc_loadWeakRetained
            _objc_msgSend _objc_msgSend_stret _objc_release _objc_retain _objc_retainBlock
            _objc_retainAutoreleasedReturnValue _objc_setProperty_atomic _objc_storeStrong
            _objc_unsafeClaimAutoreleasedReturnValue _objc_retainAutoreleaseReturnValue
        """.split(),
        framework("CoreFoundation", "A"): ["___CFConstantStringClassReference"],
        framework("Foundation", "C"): classes("""
            NSArray NSBundle NSCharacterSet NSDictionary NSJSONSerialization NSNull
            NSNumber NSOperationQueue NSPipe NSString NSTask NSThread NSURL NSURLRequest
        """),
        framework("AppKit", "C"): ["_NSAppearanceNameDarkAqua"] + classes("""
            NSAlert NSAppearance NSApplication NSColor NSMenu NSMenuItem NSOpenPanel
            NSSavePanel NSScreen NSTextField NSWindow NSWorkspace
        """),
        framework("WebKit", "A"): classes("WKWebView WKWebViewConfiguration WKWebsiteDataStore"),
    }
    targets = "[ x86_64-macos, arm64-macos ]"
    for install_name, symbols in interfaces.items():
        path = output / (Path(install_name).name + ".tbd")
        path.write_text(
            "--- !tapi-tbd\n"
            "tbd-version: 4\n"
            f"targets: {targets}\n"
            f"install-name: '{install_name}'\n"
            "exports:\n"
            f"  - targets: {targets}\n"
            f"    symbols: {json.dumps(symbols)}\n"
            "...\n", encoding="utf8")
        yield path


def compile_launcher(arch, path):
    obj = path.with_suffix(".o")
    subprocess.run([tool("clang"), "-target", f"{arch}-apple-macos13", "-DSOYES_LLVM_CROSS",
                    "-Wall", "-Werror", "-Os", "-fobjc-arc", "-fblocks", "-c",
                    "desktop/main.m", "-o", obj], check=True)
    subprocess.run([tool("ld64.lld"), "-arch", arch, "-platform_version", "macos", "13.0", "13.0",
                    "-no_adhoc_codesign", "-o", path, obj, *interfaces(path.parent)], check=True)
