# libcxx.llvm.org — libc++, libc++abi and libunwind for the HOST platform, built
# with the `runtimes` CMake project of the llvm-project release tarball.
#
# ⛔ WRITTEN HERE BECAUSE IT WAS READ FROM THE PANTRY. Until now this project had
# no recipe in this overlay: the seed lock took pkgxdev/pantry
# projects/libcxx.llvm.org/package.yml (blob 9b7188cf, pantry commit
# 1879069619956097ab80525b9c27ad15f1f07229) and with it two constraints written
# for LLVM <= 17, which made the resolver pick cmake 3.28.6 and python 3.11.18,
# neither of which any recipe pins, so the builder refused them. This is that
# recipe, ported to HCL on llvm.org/package.hcl's conventions, keeping what the
# pantry's recipe does (URL, runtimes, flags, the linux /lib move, the test) and
# changing only what is cited below. The version source is NOT the pantry's: it
# read GitHub releases of llvm/llvm-project; this reads its tags, filtered like
# llvm.org's (see `versions`). Harmless either way, since the digests below pin
# every version this recipe builds. The wasm32-wasip1 flavour is the separate
# libcxx.llvm.org/wasi.

summary = "The LLVM C++ standard library: libc++, libc++abi and libunwind"

# The expression llvm.org states for the same tarball (LICENSE.TXT:2: "The LLVM
# Project is under the Apache License v2.0 with LLVM Exceptions"); third-party
# and legacy parts are not enumerated here either.
license = "Apache-2.0 WITH LLVM-exception"

versions {
  # llvm-project tags more than versions: `llvmorg-23.1.0-rc3`, and
  # `llvmorg-23-init`. A stable release has no hyphen after the number.
  github = "llvm/llvm-project/tags"
  strip  = "/^llvmorg-/"
  ignore = ["/-/"]
}

distributable {
  # The SAME tarball as llvm.org's and libcxx.llvm.org/wasi's (go-zpkg/recipes#439,
  # #440), hence the same digest: signed by Tobias Hieta
  # (D574BD5D1D0E98895E3BF90044F2485E45D59042, key from
  # https://releases.llvm.org/release-keys.asc), verified by `zpkb sourcepin`, and
  # equal to the GitHub release API's own `digest` for the asset. 179149036 bytes.
  # ⛔ A recipe that pins is fail-closed: a newer version is refused until it is
  # pinned here too.
  url              = "https://github.com/llvm/llvm-project/releases/download/llvmorg-{{ version }}/llvm-project-{{ version }}.src.tar.xz"
  strip-components = 1

  sha256 = {
    "23.1.8" = "3c29e3e3f31b01df916fabbbf3590bb1901e6e88f96daa1891f9722a33916433"
  }
}

build {
  dependencies = {
    # runtimes/CMakeLists.txt:2 (and libcxx/CMakeLists.txt:4, llvm/CMakeLists.txt:2,
    # at 23.1.8) require CMake 3.20.0.
    # ⛔ THE PANTRY SAID ">=3<3.29" ("doesn't seem to install a bunch of the libs
    # with cmake 3.29" is llvm.org's remark, from LLVM ~16). Nothing in the
    # source asks for it, and the only cmake this tree builds is 4.x, so the range
    # resolved to 3.28.6, which has no pinned digest. (The wasi recipes keep
    # "<3.29" for another reason: go-zpkg/recipes#64, a cmake 3.31 bottle that did
    # not start.)
    "cmake.org"       = ">=3.20"
    "ninja-build.org" = 1

    # runtimes/CMakeLists.txt:231-232 `find_package(Python3 REQUIRED COMPONENTS
    # Interpreter)`, no version: any Python 3 (the configure log of llvm.org found
    # "minimum required is 3.0"). ⛔ THE PANTRY SAID ">=3<3.12", the distutils era
    # (LLVM <= 17); it resolved to python 3.11.18, which has no pinned digest.
    "python.org" = "^3"

    # The compiler that builds the runtimes is the one the runtimes are for.
    "llvm.org" = "*"
  }

  # The pantry's `working-directory: build`: the runtimes are configured from
  # ../runtimes, out of tree.
  script = [
    "cmake ../runtimes -G Ninja $ARGS",
    "ninja cxx cxxabi unwind",
    "ninja install-cxx install-cxxabi install-unwind",

    # Move the linux libs into /lib: the runtimes install under
    # lib/<target>-unknown-linux-gnu.
    {
      if                = "linux"
      run               = <<EOT
TARGET="$(find . -maxdepth 1 -type d -name \*-unknown-linux-gnu)"
if test -n "$TARGET"; then
  mv "$TARGET"/* .
  rmdir "$TARGET"
  ln -s . "$TARGET"
fi
EOT
      working-directory = "$${{prefix}}/lib"
    },
  ]
  working-directory = "build"

  env {
    ARGS = [
      "-DCMAKE_INSTALL_PREFIX=\"{{ prefix }}\"",
      "-DCMAKE_BUILD_TYPE=Release",
      "-DLLVM_INCLUDE_DOCS=OFF",
      "-DLLVM_ENABLE_RUNTIMES=\"libcxx;libcxxabi;libunwind\"",
      "-DLLVM_INCLUDE_TESTS=OFF",
      "-DLLVM_ENABLE_RTTI=ON",
    ]
  }
}

test {
  dependencies = {
    "llvm.org" = "*"
  }

  fixture = <<EOT
#include <iostream>

int main() {
  std::cout << "Hello, World!" << std::endl;
  return 0;
}
EOT

  script = [
    # An installed libc++ causes a header conflict on linux: name ours first
    # when ldconfig knows no libc++.so. Same shell as the compile, so ARGS is the
    # extended one.
    {
      run = <<EOT
set -eu
if [ "$(uname -s)" = Linux ] && ! ldconfig -p | grep -q 'libc++.so'; then
  ARGS="$ARGS -cxx-isystem {{prefix}}/include/c++/v1"
fi
mv $FIXTURE $FIXTURE.cpp
clang++ $ARGS $FIXTURE.cpp
EOT
    },
    "./a.out",
  ]

  env {
    ARGS = [
      "-Wl,-rpath,$ZPKG_DIR",
      "-std=c++11",
      "-stdlib=libc++",
      "-lc++",
    ]
  }
}

provenance {
  read = [
    "runtimes/CMakeLists.txt", # :2 CMake 3.20.0; :231-232 find_package(Python3 REQUIRED COMPONENTS Interpreter), unversioned
    "libcxx/CMakeLists.txt",   # :4 CMake 3.20.0; :72 LIBCXX_INCLUDE_TESTS follows LLVM_INCLUDE_TESTS
    "llvm/CMakeLists.txt",     # :2 CMake 3.20.0 (the same project's minimum, as llvm.org reads it)
  ]

  consulted = [
    # Read for facts only: the URL, the version source, the runtimes and flags,
    # the linux /lib move and the test. NOT taken: the cmake `>=3<3.29` and python
    # `>=3<3.12` ranges (LLVM <= 17 era, unresolvable to a pinned version here).
    "pkgxdev/pantry projects/libcxx.llvm.org/package.yml",
  ]

  note = <<EOT
⛔ NOT BUILT HERE. This recipe was ported and linted; no session on this machine
built it. Its first factory run is the test of the build script, of the cmake and
python ranges (they are the minimums the source states, not versions it was
measured with) and of the test block. The test is the pantry's, with two
changes: the store variable is `ZPKG_DIR` (not `PKGX_DIR`, which nothing sets
any more) and the fixture is renamed to `.cpp` in the same step instead of
through the pantry's `extname`.
EOT
}
