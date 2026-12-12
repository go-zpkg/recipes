# python.org/tkinter — `_tkinter`, `tkinter`, IDLE and turtle, split out of
# python.org the way Debian ships python3-tk beside python3.
#
# ⛔⛔ WHY IT IS A PACKAGE OF ITS OWN: python.org named tcl-lang.org/tk, and Tk's
# own closure (the X stack, then gnu.org/glibc) uses python.org as a build tool,
# so the dependency closed a cycle: tk -> X stack -> glibc -> python.org -> tk.
# Seed pass 1h failed on it at glibc and llvm. Splitting the one optional module
# that needs Tk out of python.org makes Python a leaf with respect to Tk. THIS
# package is the one that depends on both, and nothing below Tk depends on it.
#
# ⭐ WRITTEN FROM CPYTHON'S OWN FILES, at 3.15.2 (the tarball python.org builds):
#
#   configure.ac:4602-4622  the pkg-config queries; the first is
#                           `tcl >= 8.5.12 tk >= 8.5.12`
#   configure.ac:4636-4643  the link test over <tcl.h> and <tk.h>
#   configure.ac:8543-8545  PY_STDLIB_MOD([_tkinter], [], [test "$have_tcltk" = "yes"], ...)
#   Modules/Setup.stdlib.in:162   `@MODULE__TKINTER_TRUE@_tkinter _tkinter.c tkappinit.c`
#   Makefile.pre.in:1626-1633     `sharedmods` links every built extension into
#                                 the directory named by pybuilddir.txt
#   Lib/tkinter, Lib/idlelib, Lib/turtledemo, Lib/turtle.py   the pure-Python half
#
# There is no `--without-tk`/`--with-tk`: CPython enables `_tkinter` by finding
# Tcl and Tk, and python.org turns it off with `py_cv_module__tkinter=n/a`
# (configure.ac:8233-8238). So the module cannot be built apart from an
# interpreter, and this recipe builds the SAME tarball with Tk visible, then
# keeps only the pieces python.org removed.
#
# ⚠ THE COST IS A SECOND CONFIGURE+MAKE of CPython (the interpreter and the
# libraries it can find, which are none here: every other optional module comes
# out `missing`, which is fine because only `_tkinter` is kept). Compiling
# `_tkinter.c` alone against python.org's headers would avoid it and would tie
# this recipe to python.org's install layout; the same-tarball build is the one
# whose ABI is by construction the interpreter's.
#
# ⛔ NOT BUILT. No session here can run the factory: the inputs are traced to
# the files above and the build is unproven, as it is for python.org.

summary = "Python's tkinter: the _tkinter extension, the tkinter package, IDLE and turtle, built against Tcl 9 and Tk 9"

license = "Python-2.0"

platforms = ["linux", "darwin"]

dependencies = {
  # The extension is `_tkinter.cpython-<minor>-<platform>.so`: it loads only
  # into the interpreter of the SAME minor, so the constraint is the minor, not
  # `^3` (`~3.15` is `>=3.15, <3.16`). A new minor is a new version of this
  # package, with its own sha256 line.
  "python.org" = "~3.15"

  # What `_tkinter` links, through tcl.pc and tk.pc (configure.ac:4607). At
  # `^9`, the line CPython 3.15.2 itself ships (PCbuild/get_externals.bat:60,83).
  "tcl-lang.org"    = "^9"
  "tcl-lang.org/tk" = "^9"
}

# Same listing, same ignore list, as python.org: this package has the version of
# the interpreter it is built from. `ignore` replaces rather than extends, so
# the list is carried whole (see python.org for the measurement behind each).
versions {
  github = "python/cpython/tags"
  ignore = [
    "3.4.[0-1]",
    "3.3.[1-7]",
    "2.7.1[0-7]",
    "2.7.[0-9]",
    "^v?3\\.[0-2](\\.|$)",
    "^v?2\\.[0-6](\\.|$)",
    "^v?0\\.",
    "^v?1\\.",
    "^v?\\d+\\.\\d+$",
  ]
}

distributable {
  url              = "https://www.python.org/ftp/python/{{version.raw}}/Python-{{version.raw}}.tar.xz"
  strip-components = 1

  # The same tarball as python.org, so the same digest (recorded there with
  # `zpkb sourcepin` and equal to the one on the release page). A version
  # absent from this map is refused, not fetched unverified.
  sha256 = {
    "3.15.2" = "8b5536d280142ecf6cdfe15d12a21ba1c65e300bbf7b28a8d0cdb849575797de"
    # 3.15.3: the same tarball and digest as python.org (see there).
    "3.15.3" = "56662f9aa410e0477977b21dcda5f81884e5e0083c915e7259d2f4ccde4fb1a8"
  }
}

build {
  env = {
    ARGS = [
      "--prefix={{prefix}}",

      # Nothing but `_tkinter` is kept, so nothing else is worth building: no
      # test extension modules (configure.ac:8005-8008, default yes), no pip.
      "--disable-test-modules",
      "--without-ensurepip",
      "--disable-optimizations",
      "--without-lto",
      "--disable-shared",
    ]
  }

  script = [
    "./configure $ARGS",
    "make --jobs {{ hw.concurrency }}",
    {
      run = <<EOT
set -eu
PYVER={{version.major}}.{{version.minor}}
SP="{{prefix}}/lib/python$PYVER/site-packages"
BUILD=$(cat pybuilddir.txt)

# The assertion that matters before anything is copied: `_tkinter` was BUILT.
# configure.ac:8236 gives a module whose library was not found the state
# `missing`, the build still exits 0, and the loop below would then fail on a
# glob that matched nothing. Naming it here says what happened.
set -- "$BUILD"/_tkinter*.so
test -e "$1" || { echo "tkinter: no _tkinter extension was built in $BUILD (Tcl/Tk not found by configure?)" >&2; ls "$BUILD" >&2; exit 1; }

mkdir -p "$SP" "{{prefix}}/bin"
# sharedmods links each extension into $BUILD (Makefile.pre.in:1631), so -L.
cp -L "$1" "$SP/"
cp -R Lib/tkinter Lib/idlelib Lib/turtledemo "$SP/"
cp Lib/turtle.py "$SP/"

# bin/idle3: the installed one carries a shebang naming THIS prefix's python,
# which does not exist here, so it is written to find the interpreter on PATH
# and to put this package's site-packages first (the same thing the package's
# runtime PYTHONPATH does, for a caller that never activated it).
cat > "{{prefix}}/bin/idle3" <<'IDLE'
#!/bin/sh
d=$(cd "$(dirname "$0")/.." && pwd)
sp="$d/lib/python{{version.major}}.{{version.minor}}/site-packages"
if [ -n "$PYTHONPATH" ]; then PYTHONPATH="$sp:$PYTHONPATH"; else PYTHONPATH="$sp"; fi
export PYTHONPATH
exec python3 -m idlelib "$@"
IDLE
chmod 755 "{{prefix}}/bin/idle3"

# Byte-compile with the interpreter this package runs under, so the .pyc files
# carry its magic number and nothing is written at first import.
python3 -m compileall -q "$SP/tkinter" "$SP/idlelib" "$SP/turtledemo" "$SP/turtle.py"
EOT
    },
  ]
}

provides = [
  "bin/idle3",
]

runtime {
  env = {
    # Chained, so a caller's own PYTHONPATH survives (as python-pillow.org does).
    PYTHONPATH = "{{prefix}}/lib/python{{version.major}}.{{version.minor}}/site-packages:$PYTHONPATH"
  }
}

test {
  script = [
    # ⛔⛔ THE WITNESS #122 ASKED FOR, MOVED HERE FROM python.org. `import
    # tkinter` only proves `_tkinter` exists. This proves the Tcl library behind
    # it is LOADED and that Tk was compiled in:
    #
    #   tkinter.Tcl()            creates a Tcl interpreter through _tkinter —
    #                            needs libtcl at run time, NO display
    #   _tkinter.TCL_VERSION /   the versions _tkinter.c was COMPILED against;
    #   _tkinter.TK_VERSION      TK_VERSION exists only because configure.ac:4636-4643
    #                            link-tested <tk.h> too
    #   info patchlevel          the library actually loaded must be the one
    #                            compiled against
    #
    # ⚠ `package require Tk` is NOT run: it opens a display. On a headless X
    # host it raises, and on a darwin Aqua Tk with no window server it can hang,
    # so a Tk() here would make the test depend on the builder's session. A real
    # `Tk()` is attempted only where DISPLAY is set on a non-darwin host.
    #
    # ⚠ WRITTEN, NOT EXECUTED: the verdict comes from the next factory run.
    {
      run = <<EOT
set -e
PYVER={{version.major}}.{{version.minor}}
SP="{{prefix}}/lib/python$PYVER/site-packages"
PYTHONPATH="$SP" python3 - <<'PY'
import os, sys, tkinter, _tkinter, turtle, idlelib
sp = os.environ["PYTHONPATH"]
for m in (_tkinter, tkinter, turtle, idlelib):
    assert m.__file__.startswith(sp), (m.__name__, m.__file__, sp)
t = tkinter.Tcl()
patch = t.eval("info patchlevel")
assert patch.startswith(_tkinter.TCL_VERSION + "."), (patch, _tkinter.TCL_VERSION)
assert _tkinter.TK_VERSION, "_tkinter was built without Tk"
assert tkinter.TkVersion >= 8.5, tkinter.TkVersion
print("tkinter: Tcl", patch, "Tk", _tkinter.TK_VERSION)
if sys.platform != "darwin" and os.environ.get("DISPLAY"):
    root = tkinter.Tk()
    assert root.tk.call("tk", "windowingsystem") == "x11"
    root.destroy()
PY
EOT
    },

    # bin/idle3 exists, is the wrapper written above, and the module it runs
    # imports. IDLE itself is not started: it opens a window.
    {
      run = <<EOT
set -e
test -x "{{prefix}}/bin/idle3"
head -n 1 "{{prefix}}/bin/idle3" | grep -q '^#!/bin/sh'
PYVER={{version.major}}.{{version.minor}}
PYTHONPATH="{{prefix}}/lib/python$PYVER/site-packages" python3 -c 'import idlelib.pyshell'
EOT
    },
  ]
}

provenance {
  read = [
    "configure.ac",         # :4602-4643 the tcl/tk probes; :8229-8247 PY_STDLIB_MOD and the `n/a` state; :8543-8545 the _tkinter condition
    "Modules/Setup.stdlib.in",  # :162 _tkinter _tkinter.c tkappinit.c
    "Makefile.pre.in",      # :1626-1633 sharedmods and pybuilddir.txt
    "LICENSE",              # the PSF agreement, as python.org
  ]

  note = <<EOT
NOT BUILT. The inputs are traced to CPython's own files (cited in `read`); the
build, the `idle3` wrapper and the `compileall` step are unproven until a
factory run. The split exists to break the cycle tcl-lang.org/tk -> X stack ->
gnu.org/glibc -> python.org -> tcl-lang.org/tk that failed seed pass 1h.
EOT
}
