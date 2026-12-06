# videolan.org/dav1d — dav1d, the VideoLAN AV1 decoder: libdav1d and the `dav1d`
# command-line decoder.
#
# WHY IT EXISTS: go-avkit/av1 is a clean-room AV1 decoder, and its speed has to
# be measured against the reference decoder of the field. That reference is the
# released `dav1d` CLI run as a BLACK BOX (`dav1d --threads 1`, linux/amd64).
# Nothing of dav1d's source is read to write this recipe: the build documents
# (meson_options.txt, read at the tag) and the configure output are the only
# inputs, and the facts below come from running the build.
#
# ⛔ WRITTEN FROM THE RELEASE'S OWN BUILD FILES (go-zpkg/packages#431), at 1.5.5.
#
# meson_options.txt (1.5.5), EVERY option, named below (default in brackets):
#   bitdepths        left unset [all]: 8 and 16 bit, a decoder that refuses
#                    10-bit streams is no reference.
#   enable_asm       true  [true]  ⛔⛔ see below: stated, and CHECKED after configure.
#   enable_tools     true  [true]  the `dav1d` CLI, the whole point.
#   enable_examples  false [false]
#   enable_tests     false [true]  not built.
#   enable_seek_stress false [false]
#   enable_docs      false [false]
#   logging          left [true]
#   testdata_tests   false [false]
#   fuzzing_engine   none  [none]; fuzzer_ldflags left unset (fuzzers only).
#   stack_alignment  left [0]
#   xxhash_muxer     disabled [auto] no xxhash recipe is used; the md5/yuv/y4m
#                    muxers stay. (`auto` would pick it up from the host.)
#   trim_dsp         left [if-release]; asm_debug false [false].

summary = "dav1d: the VideoLAN AV1 decoder (libdav1d and the dav1d CLI)"

# COPYING: BSD-2-Clause. (The CLI's bundled tools carry the same terms.)
license = "BSD-2-Clause"

versions {
  # code.videolan.org is a GitLab instance; the tags are the plain version
  # numbers (1.5.5, 1.5.4, ...), read from its tags API on 2026-12-06.
  gitlab = "code.videolan.org:videolan/dav1d"
}

distributable {
  # The RELEASE tarball the project publishes (and signs, and checksums), not
  # GitLab's archive of the tag.
  url              = "https://downloads.videolan.org/pub/videolan/dav1d/{{version.raw}}/dav1d-{{version.raw}}.tar.xz"
  strip-components = 1

  # 1051484 bytes, recorded with `zpkb sourcepin --version 1.5.5`. SECOND
  # WITNESS: the project's own dav1d-1.5.5.tar.xz.sha256, published beside the
  # tarball on downloads.videolan.org, holds the same digest. (The detached
  # .asc beside it was NOT verified: no fingerprint published by the project
  # was read, and a key taken from the same host would prove nothing.)
  sha256 = {
    "1.5.5" = "ca96b1d0ba3f01f55de7231d775892b64994ba061aaeeaaa4f662a390b3abf9e"
  }
}

build {
  dependencies = {
    "mesonbuild.com"  = "*"
    "ninja-build.org" = "*"

    # ⛔ x86 ONLY, BUT DECLARED UNCONDITIONALLY (as libjpeg-turbo.org does): the
    # x86 assembly is NASM. On aarch64 the assembly is GNU-as syntax and nasm
    # is not run. nasm.us is not a recipe of this tree: it comes from the pantry
    # fallback (pkgxdev/pantry projects/nasm.us/package.yml).
    "nasm.us" = "*"
  }

  env = {
    ARGS = [
      "--prefix={{prefix}}",
      "--libdir=lib",
      "--buildtype=release",
      "--wrap-mode=nofallback",

      # ⛔⛔ 1. ASSEMBLY, REQUIRED. enable_asm is "Build asm files, IF AVAILABLE":
      # `true` does not make a missing nasm an error, it can leave a C-only
      # decoder that is several times slower and still decodes every stream.
      # The step below refuses that, on the generated config.h.
      "-Denable_asm=true",
      "-Denable_tools=true",
      "-Denable_tests=false",
      "-Denable_examples=false",
      "-Denable_seek_stress=false",
      "-Denable_docs=false",
      "-Dtestdata_tests=false",
      "-Dxxhash_muxer=disabled",
    ]

    # The CLI links libdav1d from {{prefix}}/lib; meson strips the build rpath
    # at install, so name it.
    LDFLAGS = "-Wl,-rpath,{{prefix}}/lib"
  }

  script = [
    "meson setup build $ARGS",

    # ⛔⛔ THE ASSEMBLY GATE. The configure output does not say whether asm is
    # on (read from a real run: it prints only the user-defined options, which
    # echo enable_asm=true either way), so the result is read where it is
    # recorded: build/config.h defines HAVE_ASM 1 or 0 (0 when -Denable_asm=false,
    # checked) and ARCH_X86_64 / ARCH_X86 for the target. On x86 nasm must be
    # on PATH and HAVE_ASM must be 1; on every other target HAVE_ASM must still
    # be 1. Anything else FAILS the build here, before one object is compiled.
    {
      run = <<EOT
set -eu
if grep -Eq '^#define ARCH_X86(_64|_32)? 1' build/config.h; then
  command -v nasm > /dev/null || { echo "dav1d: x86 target and no nasm on PATH: refusing a C-only build" >&2; exit 1; }
  nasm --version
fi
grep -q '^#define HAVE_ASM 1' build/config.h || { echo "dav1d: configure left assembly OFF (HAVE_ASM is not 1 in build/config.h): refusing a C-only build" >&2; exit 1; }
EOT
    },

    "meson compile -C build --jobs {{ hw.concurrency }}",
    "meson install -C build",
  ]
}

# The one installed program: dav1d (the `enable_tools` executable). libdav1d
# and its headers/pkg-config file come with it.
provides = [
  "bin/dav1d",
]

test {
  script = [
    "\"{{prefix}}/bin/dav1d\" --version",
    {
      run = <<EOT
set -eu
"{{prefix}}/bin/dav1d" --version > version.txt 2>&1
grep -q '{{version.raw}}' version.txt || { echo "dav1d --version does not say {{version.raw}}" >&2; cat version.txt >&2; exit 1; }
EOT
    },
    "test -f \"{{prefix}}/include/dav1d/dav1d.h\"",
  ]
}

provenance {
  read = [
    "meson_options.txt", # every option (:3-75) and its default; enable_asm :8-11 "if available"
  ]

  consulted = [
    "https://downloads.videolan.org/pub/videolan/dav1d/1.5.5/ (tarball, .sha256, .asc)",
    "https://code.videolan.org/api/v4/projects/videolan%2Fdav1d/repository/tags (newest tag 1.5.5, 2026-11-16)",
  ]

  note = <<EOT
⛔⛔ ASSEMBLY IS "IF AVAILABLE", SO IT IS CHECKED. enable_asm=true is not a
promise: the option's own description is "Build asm files, if available". The
recipe therefore reads build/config.h after `meson setup` (HAVE_ASM, ARCH_X86*)
and refuses to build without assembly, and on x86 without nasm. The check was
run both ways on darwin/arm64: HAVE_ASM 1 with -Denable_asm=true, HAVE_ASM 0 with
-Denable_asm=false. The x86 branch (nasm probe) has not been run: no x86 host
was used.

⛔ NOT BUILT BY THE FACTORY. Configured, built, installed and run once on
darwin/arm64 (`dav1d --version` printed 1.5.5, meson 1.12.1); nothing was built
on linux or x86. No source file of dav1d was read: the facts are the build
document, the configure output and the generated config.h.

The recipe is plain: `versions` uses the gitlab source, host and project named
as in freedesktop.org/shared-mime-info.
EOT
}
