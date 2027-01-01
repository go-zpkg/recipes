# gccgo: GCC's Go front end, its libgo, and the `go` command built on them.
#
# ⛔ WHY IT EXISTS. go.dev compiles Go with a Go binary downloaded from
# go.dev/dl. Go has not been buildable from C since 1.4, so the one way to a Go
# toolchain that starts from source and a C++ compiler alone is GCC's own Go
# compiler. This member is that first step; go.dev/bootstrap is the next one.
#
# ⛔ libgo DECIDES WHAT IT CAN BOOTSTRAP. gcc 16.2.0's libgo/VERSION is go1.18.
# Go 1.20 and 1.21 need a Go 1.17 or later to build, 1.22 needs a 1.20, so this
# compiler starts the chain at 1.20 and nowhere later.
#
# It is a separate member, not one more language of gnu.org/gcc, because every
# consumer of gnu.org/gcc would otherwise carry libgo and a `go` command that
# shadows go.dev's.

summary = "GCC's Go compiler, its libgo runtime and the go command built on them"
license = "GPL-3.0-or-later AND GPL-3.0-or-later WITH GCC-exception-3.1 AND BSD-3-Clause"

# GCC leaves libgo out on darwin, "where it is known to not work": configure.ac
# :955-962 adds target-libgo to noconfigdirs there, citing PR 46986.
platforms = ["linux"]

versions {
  url   = "https://ftp.gnu.org/gnu/gcc/"
  match = "/gcc-\\d+\\.\\d+\\.\\d+/"
  strip = [
    "/^gcc-/",
    "/\\/$/",
  ]
}

# The floors are gnu.org/gcc's, read from the same configure.ac. binutils is a
# run-time dependency: gccgo runs `as` and `ld`.
dependencies = {
  "gnu.org/gmp"      = ">=4.2.3"
  "gnu.org/mpfr"     = ">=3.1.0"
  "gnu.org/mpc"      = ">=0.8.0"
  "gnu.org/binutils" = "*"
}

distributable {
  url              = "https://ftp.gnu.org/gnu/gcc/gcc-{{version.raw}}/gcc-{{version.raw}}.tar.xz"
  strip-components = 1
  sha256 = {
    # The same archive gnu.org/gcc pins; its provenance note carries the
    # signature check.
    # pin-observation 16.2.0 direct https://ftp.gnu.org/gnu/gcc/gcc-16.2.0/gcc-16.2.0.tar.xz file=gcc-16.2.0.tar.xz sha256=e6738e29597f733270731aa90600f37ffdc045079dfc27ec7e8192cc81085c3e blake2b=ab3ffe16e042da767f3f1eac170da518d6d7de3b0f92e068f79e3bf25fdc0bdf56eea0cd586bd4b9b6e9baebadd110c2ebd77b75c99c45853814f4bea5a98ef0 bytes=107200820 read=2027-01-01
    # pin-observation 16.2.0 second https://formulae.brew.sh/api/formula/gcc.json file=gcc-16.2.0.tar.xz sha256=e6738e29597f733270731aa90600f37ffdc045079dfc27ec7e8192cc81085c3e read=2027-01-01
    "16.2.0" = "e6738e29597f733270731aa90600f37ffdc045079dfc27ec7e8192cc81085c3e"
  }
}

build {
  dependencies = {
    "gnu.org/make" = "*"
  }

  env = {
    ARGS = [
      "--prefix={{prefix}}",
      "--with-gmp={{deps.gnu.org/gmp.prefix}}",
      "--with-mpfr={{deps.gnu.org/mpfr.prefix}}",
      "--with-mpc={{deps.gnu.org/mpc.prefix}}",
      "--enable-languages=c,c++,go",

      # Detections named off, so that the builder's libraries cannot leak in.
      "--without-isl",
      "--without-zstd",

      "--disable-bootstrap",
      "--disable-multilib",
      "--disable-nls",
      "--enable-threads=posix",
      "--disable-libstdcxx-pch",

      # Target libraries a Go compiler does not use. libatomic is NOT in this
      # list: libgo links libatomic_convenience.la (libgo/configure.ac:157-158),
      # and with --disable-libatomic its link fails.
      "--disable-libgomp",
      "--disable-libquadmath",
      "--disable-libsanitizer",
      "--disable-libssp",
      "--disable-libvtv",

      # No /usr/include to fix in the sovereign tree: gnu.org/gcc/libstdcxx has
      # the failure this avoids.
      "--disable-fixincludes",
    ]
  }

  # Three steps before configure, all learnt in gnu.org/gcc/libstdcxx, whose
  # comments carry the failing logs:
  #
  #  1. CPATH is searched before the compiler's own include directory, so an
  #     installed LLVM's or GCC's headers there would shadow this tree's.
  #  2. The target libraries are compiled by the xgcc this tree builds, which no
  #     zpkb shim wraps. It gets the staged glibc through *_FOR_TARGET, filtered
  #     by an allow-list: the host compiler may be clang, whose options xgcc
  #     refuses. Anything under another gcc or LLVM prefix is dropped with its
  #     option, since libstdc++ must not be compiled against another libstdc++.
  #  3. configure's preprocessor probes do not read CFLAGS, so the -isystem
  #     directories of the target flags go in CPATH as well.
  #
  # --with-stage1-ldflags: gnu.org/gcc explains why the probe for a static C++
  # runtime answers no under clang.
  script = [
    {
      run = <<EOT
set -eu
mkdir -p build
cd build

np=; IFS=:
for d in $${CPATH:-}; do
  case "$d" in
    */libcxx.llvm.org/*|*/llvm.org/*|*/gnu.org/gcc/*) ;;
    *) np="$np:$d" ;;
  esac
done
unset IFS
export CPATH="$${np#:}"

for v in CFLAGS CXXFLAGS LDFLAGS; do
  keep=; take=
  for w in $${!v:-}; do
    if [ -n "$take" ]; then
      t=$take; take=
      case "$w" in
        -*) ;;
        */libcxx.llvm.org/*|*/llvm.org/*|*/gnu.org/gcc/*) continue ;;
        *) keep="$keep $t $w"; continue ;;
      esac
    fi
    case "$w" in
      */libcxx.llvm.org/*|*/llvm.org/*|*/gnu.org/gcc/*|-stdlib=*) ;;
      -isystem|-idirafter|-iquote|-B|-L|-I) take=$w ;;
      --sysroot=*|-isystem*|-idirafter*|-iquote*|-I*|-B*|-L*|-l*|-D*|-U*|-Wl,*) keep="$keep $w" ;;
      -fPIC|-fpic|-fPIE|-fpie|-g|-g[0-9]|-O|-O[0-9sgz]|-m64|-march=*|-mtune=*|-pipe) keep="$keep $w" ;;
    esac
  done
  p="-g -O2"
  if [ "$v" = LDFLAGS ]; then p=; fi
  export "$${v}_FOR_TARGET=$p$keep"
done

p=
for w in $CFLAGS_FOR_TARGET; do
  if [ -n "$p" ]; then export CPATH="$${CPATH:+$CPATH:}$w"; fi
  p=
  if [ "$w" = -isystem ]; then p=1; fi
done

../configure $ARGS --with-stage1-ldflags="-static-libstdc++ -static-libgcc"
make --jobs {{ hw.concurrency }}
make install

# The C and C++ drivers belong to gnu.org/gcc. On a consumer's PATH a second
# `gcc` would compete with the one it asked for.
cd "{{prefix}}/bin"
for f in *; do
  case "$f" in
    gccgo|go|gofmt) ;;
    *) rm -f "$f" ;;
  esac
done
EOT
    },
  ]
}

provides = [
  "bin/gccgo",
  "bin/go",
  "bin/gofmt",
]

test {
  # ⚠ COMPILES, DOES NOT LINK, for gnu.org/gcc's reason: this compiler carries no
  # libc location. go.dev/bootstrap is the consumer that links with it.
  script = [
    {
      run = <<EOT
set -eu
"{{prefix}}/bin/gccgo" --version | grep -F "{{version}}"

# `go` and `gofmt` are linked against the shared libgo. The value already set is
# kept: a seed's `as` has no rpath and finds its libbfd through it.
export LD_LIBRARY_PATH="{{prefix}}/lib64:{{prefix}}/lib$${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
"{{prefix}}/bin/go" version | grep -F "gccgo"

# The floor Go 1.20 sets on its bootstrap compiler is 1.17.
minor="$("{{prefix}}/bin/go" version | sed -n 's/^go version go1\.\([0-9]*\).*/\1/p')"
test "$minor" -ge 17

# No type parameters: gccgo's front end does not parse them, although its
# library reports go1.18.
printf 'package p\n\nfunc Add(a, b string) string { return a + b }\n\nvar S = Add("a", "b")\n' > p.go
"{{prefix}}/bin/gccgo" -O2 -c p.go -o p.o
test -s p.o

# Only the Go programs are on PATH.
test ! -e "{{prefix}}/bin/gcc"
EOT
    },
  ]
}

provenance {
  read = [
    "configure.ac",         # :955-976 the systems libgo is left out on
    "libgo/VERSION",        # go1.18
    "libgo/configure.ac",   # :157-158 libatomic_convenience
    "libgo/Makefile.am",    # :891-899 where GOCFLAGS and the C flags come from
    "gotools/Makefile.am",  # :40-45 the go command's compile and link lines
    "Makefile.tpl",         # :325, :659, :829-830 what reaches the target Go compiler
    "libgo/go/cmd/go/internal/work/gccgo.go", # :27-45 GCCGO names one program
    "https://go.dev/doc/install/source",
  ]

  consulted = [
    "go-zpkg/recipes projects/gnu.org/gcc and projects/gnu.org/gcc/libstdcxx",
  ]
}
