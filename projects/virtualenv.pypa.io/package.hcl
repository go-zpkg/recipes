# virtualenv.pypa.io — virtualenv: a tool to create isolated Python
# environments.
#
# ⛔ WRITTEN FROM THE SDIST'S OWN FILES (go-zpkg/packages#440), replacing a
# fragment that carried only three dependencies and no source.

summary = "virtualenv: create isolated Python environments"

# PKG-INFO:15 `License-Expression: MIT`; pyproject.toml:20; the sdist carries
# LICENSE and THIRD-PARTY-NOTICES.md.
license = "MIT"

versions {
  github = "pypa/virtualenv/tags"
}

# pyproject.toml:54-62. typing-extensions is declared only below Python 3.11
# (:61), and filelock and platformdirs need 3.11 themselves.
dependencies = {
  "python.org"                      = "^3.11"
  "github.com/pypa/distlib"         = "*"
  "github.com/tox-dev/filelock"     = "*"
  "pypa.io/packaging"               = "*"
  "github.com/tox-dev/platformdirs" = "*"
  "github.com/tox-dev/python-discovery" = "*"
}

distributable {
  url              = "https://files.pythonhosted.org/packages/source/v/virtualenv/virtualenv-{{version.raw}}.tar.gz"
  strip-components = 1

  # Fetched with `zpkb sourcepin`, and byte-identical to the sha256 PyPI's simple
  # index (pypi.org/simple/virtualenv/) records for the sdist.
  sha256 = {
    "21.15.12" = "a3976f886eb6019fcb1d137b223d160adaeff524ab0ad785c729a43c31cc158c"

    # 21.15.13: 5735175 bytes, recorded 2026-11-24 with `zpkb sourcepin
    # --version 21.15.13` (one fetch; not compared with PyPI's index).
    "21.15.13" = "f3ad23551343034e613f9c4d8279f282958a19729f5fc2bcb758afcf95fe3a01"

    # 21.15.14: 5737917 bytes, recorded 2026-11-28 with `zpkb sourcepin --version
    # 21.15.14`; equals the sdist's sha256 in pypi.org/pypi/virtualenv/21.15.14/json.
    "21.15.14" = "6c6e7aaf88064767c75c32a9df92eaa425cee5db4cc21caf031a78d89375d57f"

    # 21.16.0: 3057716 bytes, recorded 2026-12-05 with `zpkb sourcepin --version
    # 21.16.0`; equals the sdist's sha256 in pypi.org/pypi/virtualenv/21.16.0/json.
    "21.16.0" = "7a8d8b57159e6db1079a22a0e18fde320ff542a007dabe14737eb9e3d3d232fc"

    # 21.17.4: 3064592 bytes, recorded 2026-12-12 with `zpkb sourcepin --version
    # 21.17.4`; equals the sdist's sha256 in pypi.org/pypi/virtualenv/21.17.4/json.
    "21.17.4" = "85c4373f108e9bca4e7e4f4e02de9fc1cf03aedfbc848c5b741a59914451c6a6"

    # 21.17.5: 3065617 bytes, recorded 2026-12-12 with `zpkb sourcepin --version
    # 21.17.5`; equals the sdist's sha256 in pypi.org/pypi/virtualenv/21.17.5/json
    # (same host as the file: consistency, not an independent witness).
    # WITNESS: PyPI serves a PEP 740 attestation for this sdist
    # (pypi.org/integrity/virtualenv/21.17.5/virtualenv-21.17.5.tar.gz/provenance;
    # Trusted Publisher pypa/virtualenv, release.yaml, environment release).
    # Rebuilt as a Sigstore bundle, `cosign verify-blob-attestation
    # --new-bundle-format --type https://docs.pypi.org/attestations/publish/v1
    # --certificate-oidc-issuer https://token.actions.githubusercontent.com
    # --certificate-identity https://github.com/pypa/virtualenv/.github/workflows/release.yaml@refs/tags/21.17.5
    # --certificate-github-workflow-repository pypa/virtualenv`
    # printed "Verified OK" on 2026-12-13 against the file with this digest.
    # Certificate identity:
    # https://github.com/pypa/virtualenv/.github/workflows/release.yaml@refs/tags/21.17.5.
    # NOT VERIFIED: that the workflow is trustworthy.
    "21.17.5" = "b72bad7321b6ef64c933d54c6249b6f1b33b5e69739a70426046f01dcc102622"

    # 21.18.1: 3069047 bytes. The digest is the sdist's sha256 in
    # pypi.org/pypi/virtualenv/21.18.1/json (same host as the file: consistency,
    # not an independent witness); the downloaded file was checked against it
    # with `shasum -a 256 -c` on 2026-12-15.
    "21.18.1" = "a7bd065c3ac0c1d22f541065acfe4eb9ca047adac454d2585e8db0a77d4ce116"
  }
}

build {
  dependencies = {
    "pypa.io/hatchling"                        = "*"
    "github.com/ofek/hatch-vcs"                = "*"
    "github.com/hynek/hatch-fancy-pypi-readme" = "*"
    "github.com/tox-dev/python-sbom"           = "*"
  }

  script = [
    {
      # pyproject.toml:3-9 requires hatch-fancy-pypi-readme, hatch-vcs and
      # hatchling, plus python-sbom[hatch] on Python 3.11 and later; backend
      # hatchling.build. :254-255 enable the vcs hook and the custom hook
      # hatch_build.py, which imports python_sbom.hatch on 3.11 and later. The
      # version is VCS-derived (:251) and the sdist is not a checkout, so it is
      # pinned from the resolved one. The sdist carries README.md, so no
      # stand-in is made.
      run = <<EOT
set -eu
SETUPTOOLS_SCM_PRETEND_VERSION="{{version.raw}}" python3 -m pip install --no-build-isolation --no-index --no-deps --no-compile --prefix "{{prefix}}" .
EOT
    },
  ]
}

runtime {
  env = {
    PYTHONPATH = "{{prefix}}/lib/python{{deps.python.org.version.major}}.{{deps.python.org.version.minor}}/site-packages:$PYTHONPATH"
  }
}

test {
  script = [
    {
      run = <<EOT
set -eu
PYVER=$(python3 -c 'import sys; print("%d.%d" % sys.version_info[:2])')
cat > probe.py <<'PYEOF'
import importlib.metadata, virtualenv
assert importlib.metadata.version("virtualenv") == "{{version.raw}}"
print(virtualenv.__file__)
PYEOF
PYTHONPATH="{{prefix}}/lib/python$PYVER/site-packages" python3 probe.py > where.txt
grep "{{prefix}}" where.txt >/dev/null || { echo "virtualenv was not imported from this prefix" >&2; cat where.txt >&2; exit 1; }
PYTHONPATH="{{prefix}}/lib/python$PYVER/site-packages" python3 -m virtualenv --version > version.txt
grep "{{version.raw}}" version.txt >/dev/null || { echo "virtualenv --version did not report {{version.raw}}" >&2; cat version.txt >&2; exit 1; }
EOT
    },
  ]
}

provenance {
  read = [
    "pyproject.toml",  # :3-9 build-system; :20 license MIT; :29 requires-python >=3.9; :50-62 dynamic, dependencies; :71 console script; :250-255 Hatch config
    "hatch_build.py",  # imports python_sbom.hatch on Python 3.11 and later
    "PKG-INFO",        # :3 Version; :15 License-Expression MIT
    "LICENSE",         # present in the sdist
  ]

  consulted = [
    "pypi.org/simple/virtualenv/", # the second witness for the digest
  ]

  note = <<EOT
NOT BUILT. Written from the project's own files; neither the build nor the
test block has been run, on either platform.

⛔ NOT SIGNED. The digest is witnessed by PyPI's simple index and by the bytes
`zpkb sourcepin` fetched, which agree.

The recipe this replaces was a fragment with libexpat.github.io, openssl.org and
pkgx.sh as dependencies; none of them is a dependency of the sdist's own
pyproject (:54-62), and libexpat and openssl are the interpreter's, so they are
dropped. No recipe in the tree lists virtualenv as a dependency; the only
mention is a comment in projects/pkgx.sh/package.hcl:5 saying virtualenv depends
on pkgx.sh, which is the fragment's claim and not the sdist's.

virtualenv requires Python 3.9 or later by itself (:29) but its filelock and
platformdirs dependencies need 3.11, hence `^3.11`.
EOT
}
