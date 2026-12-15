# github.com/tox-dev/python-discovery — python-discovery: Python interpreter
# discovery.
#
# ⛔ WRITTEN FROM THE SDIST'S OWN FILES (go-zpkg/packages#440), as a dependency
# of virtualenv.pypa.io (`python-discovery>=1.6.1`, its pyproject.toml:60).

summary = "python-discovery: Python interpreter discovery"

# pyproject.toml:20 `license = "MIT"`; the sdist carries LICENSE.
license = "MIT"

versions {
  github = "tox-dev/python-discovery/tags"
}

dependencies = {
  "python.org"                    = "^3"
  "github.com/tox-dev/filelock"   = "*"
}

distributable {
  url              = "https://files.pythonhosted.org/packages/source/p/python-discovery/python_discovery-{{version.raw}}.tar.gz"
  strip-components = 1

  # Fetched with `zpkb sourcepin`, and byte-identical to the sha256 PyPI's simple
  # index (pypi.org/simple/python-discovery/) records for the sdist.
  sha256 = {
    "1.9.6" = "383aa67858d73a9585a843a37a4383c6be98e4d86a981a031328e393a6eb2632"

    # 1.9.7: 148580 bytes, recorded 2026-11-24 with `zpkb sourcepin --version
    # 1.9.7`; equals the sdist's sha256 in pypi.org/pypi/python-discovery/1.9.7/json.
    "1.9.7" = "cea89e8a8b86e19731c67f8393f34eb1a2f96c9f97f3e406929a99c646a2358d"

    # 1.9.8: 148880 bytes, recorded 2026-11-28 with `zpkb sourcepin --version
    # 1.9.8`; equals the sdist's sha256 in pypi.org/pypi/python-discovery/1.9.8/json.
    "1.9.8" = "5d66dd004e6972687438a799fa0895b7a900c1b7324a525196f1826bf7cebb03"

    # 1.9.9: 153198 bytes, recorded 2026-11-30 with `zpkb sourcepin --version
    # 1.9.9`.
    "1.9.9" = "6dfa5a9d3bb478eaf4f4e6afe55dc8367ec4bcca61715c7f5542d3c5b2df51e8"

    # 1.9.10: 153865 bytes, recorded 2026-12-05 with `zpkb sourcepin --version
    # 1.9.10`; equals the sdist's sha256 in pypi.org/pypi/python-discovery/1.9.10/json.
    "1.9.10" = "048422aae4cada8777488c9925f653e6831130016fa0809d6e07fa2c87df5dd1"

    # 1.9.11: 154872 bytes, recorded 2026-12-12 with `zpkb sourcepin --version
    # 1.9.11`; equals the sdist's sha256 in pypi.org/pypi/python-discovery/1.9.11/json.
    "1.9.11" = "08c3b3f48ddd712f537bd7b85998529fadcc258102aaa859f2f9fcc8ee3d479e"

    # 1.9.12: 156644 bytes, recorded 2026-12-12 with `zpkb sourcepin --version
    # 1.9.12`; equals the sdist's sha256 in pypi.org/pypi/python-discovery/1.9.12/json
    # (same host as the file: consistency, not an independent witness).
    # WITNESS: PyPI serves a PEP 740 attestation for this sdist
    # (pypi.org/integrity/python-discovery/1.9.12/python_discovery-1.9.12.tar.gz/provenance;
    # Trusted Publisher tox-dev/python-discovery, release.yaml, environment release).
    # Rebuilt as a Sigstore bundle, `cosign verify-blob-attestation
    # --new-bundle-format --type https://docs.pypi.org/attestations/publish/v1
    # --certificate-oidc-issuer https://token.actions.githubusercontent.com
    # --certificate-identity https://github.com/tox-dev/python-discovery/.github/workflows/release.yaml@refs/tags/1.9.12
    # --certificate-github-workflow-repository tox-dev/python-discovery`
    # printed "Verified OK" on 2026-12-13 against the file with this digest.
    # Certificate identity:
    # https://github.com/tox-dev/python-discovery/.github/workflows/release.yaml@refs/tags/1.9.12.
    # NOT VERIFIED: that the workflow is trustworthy.
    "1.9.12" = "93619c779007782b254b76b3c1015707534eea8fc06e0a4a2ca9140c80671b4e"

    # 1.9.14: 157500 bytes. The digest is the sdist's sha256 in
    # pypi.org/pypi/python-discovery/1.9.14/json (same host as the file:
    # consistency, not an independent witness); the downloaded file was checked
    # against it with `shasum -a 256 -c` on 2026-12-15.
    "1.9.14" = "fe8ef14fa0cf529ff55f3a97b3b7bb271b736195cc51446fb1ba293be46d0062"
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
      # pyproject.toml:3-9 requires hatch-fancy-pypi-readme, hatch-vcs, hatchling
      # and python-sbom[hatch] (the latter on Python 3.11 and later), backend
      # hatchling.build; :108 names hatch_build.py as a custom build hook, which
      # imports python_sbom.hatch on Python 3.11 and later. The version is
      # VCS-derived (:105) and the sdist is not a checkout, so it is pinned from
      # the resolved one. The sdist carries README.md, so no stand-in is made.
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
import importlib.metadata, python_discovery
assert importlib.metadata.version("python-discovery") == "{{version.raw}}"
print(python_discovery.__file__)
PYEOF
PYTHONPATH="{{prefix}}/lib/python$PYVER/site-packages" python3 probe.py > where.txt
grep "{{prefix}}" where.txt >/dev/null || { echo "python_discovery was not imported from this prefix" >&2; cat where.txt >&2; exit 1; }
EOT
    },
  ]
}

provenance {
  read = [
    "pyproject.toml", # :3-9 build-system; :20 license MIT; :25 requires-python >=3.9; :44-50 dynamic readme, version, dependencies; :104-108 Hatch config
    "hatch_build.py", # imports python_sbom.hatch on Python 3.11 and later
    "LICENSE",        # present in the sdist
  ]

  consulted = [
    "pypi.org/simple/python-discovery/", # the second witness for the digest
  ]

  note = <<EOT
NOT BUILT. Written from the project's own files; neither the build nor the
test block has been run, on either platform.

⛔ NOT SIGNED. The digest is witnessed by PyPI's simple index and by the bytes
`zpkb sourcepin` fetched, which agree.

python-discovery itself declares Python >=3.9, but its filelock dependency
needs 3.11 or later, so in this tree it is only usable there.
EOT
}
