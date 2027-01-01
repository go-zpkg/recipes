# The Go toolchain that builds go.dev, itself built from source by gccgo.
#
# Go is written in Go, so go.dev needs a Go to start from. This recipe makes
# that one without downloading a compiled Go: gccgo builds 1.20.14, which builds
# 1.22.12, which builds 1.24.13. The steps are the ones Go documents
# (https://go.dev/doc/install/source): 1.20 needs a Go 1.17, 1.22 needs 1.20,
# 1.24 needs 1.22, and 1.24 is what Go 1.26 and 1.27 need.
#
# It is not a Go to use: go.dev is. Linux only, because gnu.org/gcc/gccgo is.

# The BoringSSL licence in src/crypto/internal/boring covers one prebuilt object
# that only GOEXPERIMENT=boringcrypto links; nothing built here does.
license = "BSD-3-Clause AND Apache-2.0"

platforms = ["linux/x86-64", "linux/aarch64"]

# One version on purpose: the chain below is pinned to it.
versions = ["1.24.13"]

# The three digests are the ones https://go.dev/dl/?mode=json&include=all
# publishes. The files were fetched from go.dev/dl and from dl.google.com/go and
# agree, but both hosts are Google's: that is not an independent witness.
distributable {
  url              = "https://go.dev/dl/go{{version.raw}}.src.tar.gz"
  strip-components = 1
  sha256 = {
    "1.24.13" = "639a6204c2486b137df1eb6e78ee3ed038f9877d0e4b5a465e796a2153f858d7"
  }
}

sources = [
  { url = "https://go.dev/dl/go1.20.14.src.tar.gz", sha256 = "1aef321a0e3e38b7e91d2d7eb64040666cabdcc77d383de3c9522d0d69b67f4e", dest = ".go1.20", "strip-components" = 1 },
  { url = "https://go.dev/dl/go1.22.12.src.tar.gz", sha256 = "012a7e1f37f362c0918c1dfa3334458ac2da1628c4b9cf4d9ca02db986e17d71", dest = ".go1.22", "strip-components" = 1 },
]

provides = ["bin/go", "bin/gofmt"]

build {
  dependencies = {
    "gnu.org/gcc/gccgo" = "*"
  }

  env = {
    GOPROXY     = "off"
    GOTOOLCHAIN = "local"
  }

  script = [
    {
      # gccgo reads neither $CC nor $LDFLAGS, so what zpkb says there about the
      # sysroot and the loader has to reach it another way. The go command runs
      # the single program $GCCGO names: a wrapper that adds those options.
      # Options naming another compiler's own directories are left out.
      run = <<EOT
set -eu
mkdir -p .tools
GCCGO_PREFIX="{{deps.gnu.org/gcc/gccgo.prefix}}"

keep=; take=
set -- $${ZPKB_CC:-gcc}
cc="$(command -v "$1")"
shift
for w in "$@" $${LDFLAGS:-}; do
  if [ -n "$take" ]; then
    t=$take; take=
    case "$w" in
      */libcxx.llvm.org/*|*/llvm.org/*|*/gnu.org/gcc/*) ;;
      *) keep="$keep $t $w" ;;
    esac
    continue
  fi
  case "$w" in
    */libcxx.llvm.org/*|*/llvm.org/*|*/gnu.org/gcc/*) ;;
    -isystem|-idirafter|-B|-L) take=$w ;;
    --sysroot=*|-isystem*|-idirafter*|-B*|-L*|-Wl,*) keep="$keep $w" ;;
  esac
done
{
  echo "#!$(command -v sh)"
  echo "exec \"$GCCGO_PREFIX/bin/gccgo\"$keep \"\$@\""
} > .tools/gccgo
chmod 755 .tools/gccgo

# dist writes $CC and $CXX into cmd/go and cmd/cgo. Left unset, they are "gcc"
# and "g++", as in the published toolchain; this gcc is the builder's compiler
# with its options, found on PATH during the build only. It runs with the PATH of
# this step, which does not have .tools: zpkb's gcc looks for the real one on
# PATH, and would find this file and call itself.
{
  echo "#!$(command -v sh)"
  echo "PATH=\"$PATH\""
  echo "export PATH"
  echo "exec \"$cc\" $* \"\$@\""
} > .tools/gcc
chmod 755 .tools/gcc
cat .tools/gccgo .tools/gcc
EOT
    },
    {
      # 1.20.14 and 1.22.12 only have to compile the next one. Without cgo their
      # tools are static and need neither a C compiler nor a loader.
      # LD_LIBRARY_PATH is for gccgo's go and for what gccgo links: both use the
      # shared libgo. The value already set is kept: a seed's `as` has no rpath
      # and finds its libbfd through it.
      run = <<EOT
set -eu
unset CC CXX GOFLAGS
TOP="$PWD"
GCCGO_PREFIX="{{deps.gnu.org/gcc/gccgo.prefix}}"
(
  export GCCGO="$TOP/.tools/gccgo"
  export LD_LIBRARY_PATH="$GCCGO_PREFIX/lib64:$GCCGO_PREFIX/lib$${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
  export PATH="$GCCGO_PREFIX/bin:$PATH"
  export CGO_ENABLED=0
  export GOCACHE="$TOP/.gocache20"
  export GOROOT_BOOTSTRAP="$GCCGO_PREFIX"
  cd .go1.20/src
  ./make.bash
)
.go1.20/bin/go version
(
  export CGO_ENABLED=0
  export GOCACHE="$TOP/.gocache22"
  export GOROOT_BOOTSTRAP="$TOP/.go1.20"
  cd .go1.22/src
  ./make.bash
)
.go1.22/bin/go version
EOT
    },
    {
      # CGO_ENABLED stays unset here: dist would record it as the default of the
      # toolchain it builds (cmd/dist/buildgo.go).
      run = <<EOT
set -eu
unset CC CXX GOFLAGS CGO_ENABLED
TOP="$PWD"
(
  export PATH="$TOP/.tools:$PATH"
  export GOCACHE="$TOP/.gocache24"
  export GOROOT_BOOTSTRAP="$TOP/.go1.22"
  cd src
  ./make.bash
)
EOT
    },
    {
      # dist and distpack are left behind by make.bash and are the only two files
      # the published linux toolchain does not have.
      run = <<EOT
set -eu
rm -f pkg/tool/*/dist pkg/tool/*/distpack
mkdir -p "{{prefix}}"
for d in api bin doc lib misc pkg src test; do
  cp -a "$d" "{{prefix}}/"
done
for f in go.env VERSION LICENSE PATENTS README.md SECURITY.md CONTRIBUTING.md codereview.cfg; do
  cp "$f" "{{prefix}}/"
done
EOT
    },
  ]
}

test {
  fixture = "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"built by the bootstrap go\") }"

  script = [
    {
      run = <<EOT
set -eu
G="{{prefix}}/bin/go"
# GOWORK=off: a go.work in a directory above the testbed is not ours to read.
export GOPROXY=off GOTOOLCHAIN=local GOWORK=off GOCACHE="$PWD/.gocache"

V="$("$G" version)"
echo "$V"
case "$V" in
  "go version go{{version.raw}} linux/"*) ;;
  *) echo "unexpected version"; exit 1 ;;
esac

# The defaults recorded at build time name no directory of the builder.
test "$(env -u CC "$G" env CC)" = gcc

cp "$FIXTURE" main.go
CGO_ENABLED=0 "$G" build -o hello main.go
test "$(./hello)" = "built by the bootstrap go"
"{{prefix}}/bin/gofmt" -l main.go
EOT
    },
  ]
}

provenance {
  read = [
    "src/make.bash",                 # :67-74 GOROOT_BOOTSTRAP >= 1.22.6
    "go1.20.14 src/make.bash",       # :70-77 GOROOT_BOOTSTRAP >= 1.17.13
    "src/cmd/dist/build.go",         # :241 GO_LDSO, :293-305 CC and CXX, :1378-1396 cmd is built with CGO_ENABLED=0
    "src/cmd/dist/buildgo.go",       # :122 the build's CGO_ENABLED becomes the default
    "src/cmd/dist/buildruntime.go",  # :64 defaultGO_LDSO
    "gcc-16.2.0 libgo/go/cmd/go/internal/work/gccgo.go", # :27-45 $GCCGO names one program
    "gcc-16.2.0 libgo/VERSION",      # go1.18, enough for 1.20
    "VERSION",                       # go1.24.13
    "LICENSE",                       # BSD-3-Clause, "The Go Authors"
    "src/cmd/vendor/github.com/google/pprof/LICENSE",                    # Apache-2.0
    "src/cmd/vendor/github.com/google/pprof/third_party/svgpan/LICENSE", # BSD-3-Clause
    "src/cmd/vendor/github.com/ianlancetaylor/demangle/LICENSE",         # BSD-3-Clause
    "src/cmd/vendor/rsc.io/markdown/LICENSE",                            # BSD-3-Clause
    "src/crypto/internal/boring/LICENSE", # BoringSSL, boringcrypto experiment only
    "https://go.dev/doc/install/source",  # the bootstrap versions
    "https://go.dev/dl/?mode=json&include=all", # the sha256 of the three sources
  ]
}
