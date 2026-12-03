# curl.se/ca-certs — the Mozilla CA bundle, as curl.se converts and publishes it.
#
# ⛔ WRITTEN FROM THE PROJECT'S OWN PAGE AND FILE (go-zpkg/packages#431), as the
# first recipe on go-zpkg/zpkb v0.92.0's `extract = false` (go-zpkg/zpkb#518,
# go-zpkg/zpkb#487). It is what projects/curl.se/package.hcl's runtime store
# comes from (`--with-ca-fallback` reads OpenSSL's `SSL_CERT_FILE`, set below)
# and what rust-lang.org/cargo's `CARGO_HTTP_CAINFO` names.
#
# ⛔ THE DEFECT THIS REPLACES. pkgxdev/pantry's recipe has `distributable: ~` and
# fetches the bundle INSIDE THE BUILD SCRIPT with `curl -k` — TLS verification
# switched off, and no digest anywhere — so the one package whose whole content
# is "what to trust" was itself fetched trusting nothing, with a build
# dependency on curl.se that made the ca-certs ⇄ curl.se cycle (curl.se's
# recipe declares ca-certs at runtime). Here the file is the `distributable`:
# fetched by the builder's own fetcher, over verified TLS, against a pinned
# SHA-256, and the cycle is gone — nothing is needed to BUILD this package.

summary = "Mozilla's CA certificate store in PEM format, as extracted and published by curl.se"

# https://curl.se/docs/caextract.html, "CA certificate store license": "The PEM
# file is only a converted version of the original one and thus it is licensed
# under the same license as the Mozilla source file: MPL 2.0".
license = "MPL-2.0"

# ⭐ THE VERSION IS THE DATE OF THE DATED FILE, `2026.11.05` for
# https://curl.se/ca/cacert-2026-11-05.pem. Why that and not another number:
#
#   - It is the project's OWN identifier. caextract.html lists every revision
#     "per date of appearance" and links each as /ca/cacert-YYYY-MM-DD.pem with
#     a .sha256 beside it; the bundle has no other version. The undated
#     /ca/cacert.pem is a moving name (its bytes today equal the 2026-11-05 file,
#     and will not on the next conversion), which is exactly what a pin cannot
#     be built on.
#   - It orders. The bundle is replaced, never extended, so "newer" is a date
#     comparison and `*` (what curl.se and rust-lang.org/cargo declare) selects
#     the latest conversion. A curl release number or a Mozilla NSS number would
#     not identify a file: several bundles appear per NSS release, none is named.
#   - ⚠ The date is curl.se's conversion date, which is NOT the date inside the
#     file: the PEM header says "Certificate data from Mozilla as of: Thu Nov 5
#     04:12:01 2026 GMT" and caextract.html says the same of the current one, but
#     the page also says "we only make a new conversion if there is a change in
#     either the script or the source file", so the two can differ.
#
# ⚠ `zpkb versions` renders the file name's dashes as dots and keeps the zero
# padding (`cacert-2026-11-05.pem` → `2026.11.05`), and `{{version.raw}}` keeps
# the dots, so it cannot be spelled back into the URL: the URL below names the
# file and the digest map names the version, and any other version is REFUSED by
# the fail-closed map rather than resolved to the wrong bytes. A new bundle is
# a new URL and a new key (replacing the old one: the bundle is replaced, never
# extended), written by `zpkb sourcepin`.
versions {
  url   = "https://curl.se/docs/caextract.html"
  match = "/cacert-\\d{4}-\\d{2}-\\d{2}\\.pem/"
  strip = ["/^cacert-/", "/\\.pem$/"]
}

distributable {
  # 2026-12-03: moved from cacert-2026-11-05.pem. The bundle is replaced, never
  # extended, so the URL names the newest file and the map holds its one pin;
  # the 2026.11.05 pin (427c0642…) is dropped with the bytes it described.
  # Witness: https://curl.se/ca/cacert-2026-12-03.pem.sha256 (e356a521…) equals
  # the digest `zpkb sourcepin` computed from the download (189475 bytes).
  url     = "https://curl.se/ca/cacert-2026-12-03.pem"
  extract = false

  # 189475 bytes, 113 certificates. Recorded with
  #
  #   zpkb sourcepin --version 2026.12.03 https://curl.se/ca/cacert-2026-12-03.pem
  #
  # ⛔ NOT SIGNED, SO THERE IS NO SIGNER TO NAME. https://curl.se/ca/ has no
  # .asc for the bundle (cacert-2026-11-05.pem.asc answered 404, measured
  # 2026-11-20; not re-measured for 2026-12-03), and
  # https://curl.se/docs/verify.html says nothing about the
  # bundle (a search of it for "cacert", "pem" and "ca bundle" found none). Daniel
  # Stenberg's key, recorded in projects/curl.se/package.hcl, signs curl's
  # release archives and is not claimed here. What curl.se publishes is a digest:
  # https://curl.se/ca/cacert-2026-12-03.pem.sha256, which is
  # e356a521… for this file.
  #
  # TWO FETCHES AGREE (2026-12-03):
  #   - the builder's own fetcher (`zpkb sourcepin`), e356a521…;
  #   - the .sha256 file curl.se publishes beside the bundle, e356a521…
  #     (a second `curl` + `shasum -a 256` download gave the same).
  # The Internet Archive cross-check made for 2026.11.05 was NOT repeated.
  # ⚠ THE HONEST LIMIT: no signature, so nothing says WHO made these bytes
  # beyond "what curl.se serves over TLS", and both witnesses are curl.se
  # itself. A digest pins the
  # bytes; whether Mozilla's store is what you want to trust is a policy question
  # this recipe does not answer. caextract.html also says the bundle carries NO
  # NAME CONSTRAINTS ("Several of those CAs have constraints in Firefox … those
  # constraints are thus not brought along"), which is a property of the
  # conversion and is not repaired here.
  sha256 = {
    "2026.12.03" = "e356a5219f234da64b8589947e3a6f1ed9fc0906358c8d354d804bf3c0ff2f12"
  }
}

build {
  # `extract = false` leaves the file in the build directory under the last
  # segment of the URL's path, mode 0644. The installed name `ssl/cert.pem` is
  # the one both consumers use: runtime.env below and rust-lang.org/cargo's
  # CARGO_HTTP_CAINFO.
  script = [
    "mkdir -p \"{{prefix}}/ssl\"",
    "cp cacert-2026-12-03.pem \"{{prefix}}/ssl/cert.pem\"",
    "chmod 0644 \"{{prefix}}/ssl/cert.pem\"",
  ]
}

# OpenSSL's documented store variable (X509_get_default_cert_file_env). Two
# readers honour it in curl.se's recipe: the curl tool itself
# (src/tool_operate.c:2273-2289) and libcurl through `--with-ca-fallback`
# (lib/vtls/openssl.c:3081-3088), both cited in projects/curl.se/package.hcl.
runtime {
  env = {
    SSL_CERT_FILE = "{{prefix}}/ssl/cert.pem"
  }
}

test {
  dependencies = {
    "openssl.org" = "*"
  }

  script = [
    "test -f \"{{prefix}}/ssl/cert.pem\"",

    # ⛔ EVERY CERTIFICATE PARSES, not just the first: `storeutl` decodes each
    # PEM block as X.509 and stops with an error on one that is not, and its
    # `Total found` has to equal the number of BEGIN lines — a bundle truncated
    # mid-certificate, or an HTML error page saved as .pem, fails one of the two.
    # 113 at 2026.12.03 (118 at 2026.11.05); the floor is a sanity bound, not a pin, because the
    # next conversion changes the count (caextract.html: 145, 144, 148 … 118).
    {
      run = <<EOT
set -eu
pem="{{prefix}}/ssl/cert.pem"
want=$(grep -c '^-----BEGIN CERTIFICATE-----$' "$pem")
[ "$want" -ge 100 ] || { echo "only $want certificates in the bundle" >&2; exit 1; }
openssl storeutl -noout -certs "$pem" > store.txt
grep -qx "Total found: $want" store.txt || { cat store.txt >&2; echo "openssl parsed a different number than the $want BEGIN lines" >&2; exit 1; }
EOT
    },

    # ⛔ AND THE ENVIRONMENT VARIABLE POINTS AT IT, shown by use rather than by
    # string: the first certificate of the bundle is a self-signed root, so it
    # verifies only if the default store is the bundle. With the variable set it
    # must verify; with the variable pointing nowhere the SAME command must fail,
    # which is what makes the first result mean something.
    {
      run = <<EOT
set -eu
pem="{{prefix}}/ssl/cert.pem"
openssl x509 -in "$pem" -out first.pem
SSL_CERT_FILE="$pem" openssl verify -no-CApath first.pem
if SSL_CERT_FILE=/nonexistent openssl verify -no-CApath first.pem >/dev/null 2>&1; then
  echo "verification succeeded without the bundle: the control is void" >&2
  exit 1
fi
EOT
    },
  ]
}

provenance {
  read = [
    "https://curl.se/docs/caextract.html",              # the dated-revision table (10 entries), "we only make a new conversion if there is a change", the MPL 2.0 licence, the missing name constraints, the "Automated downloads" statement
    "https://curl.se/ca/cacert-2026-12-03.pem",         # header: "Certificate data from Mozilla as of: Thu Dec  3 04:12:02 2026 GMT"; 113 BEGIN CERTIFICATE blocks, 189475 bytes
    "https://curl.se/ca/cacert-2026-12-03.pem.sha256",  # e356a521… for cacert-2026-12-03.pem
    "https://curl.se/docs/verify.html",                 # searched for the bundle: it covers release archives only
  ]

  consulted = [
    # Read for ONE fact, not copied: the consumption contract
    # (`SSL_CERT_FILE: ${{prefix}}/ssl/cert.pem`), and the defect — the bundle
    # fetched with `curl -k` from inside the build script.
    "pkgxdev/pantry projects/curl.se/ca-certs/package.yml",
  ]

  note = <<EOT
⭐ FIRST RECIPE ON `extract = false`. The package IS one file, so it is the
`distributable` and there is no build script that fetches anything.

⛔ NOT SIGNED. The bundle has a digest (.sha256) published by the same host and
no signature, so the chain is: the digest curl.se publishes and the builder's
own fetch (plus a second download hashed locally), all
e356a5219f234da64b8589947e3a6f1ed9fc0906358c8d354d804bf3c0ff2f12 for
2026.12.03 (the 2026.11.05 pin, 427c0642…, additionally had an Internet
Archive copy and is dropped with its bytes). That is
more than the pantry's `curl -k` had (nothing), and less than a signature: no
key of Daniel Stenberg's is claimed to cover it.

The version is the date of curl.se's dated file; see `versions` for why and for
the one limit it carries (the URL names the file, the digest map names the
version).

⚠ NOT BUILT by the factory. Measured for 2026.11.05 with a local OpenSSL 4.1.0
(not repeated for 2026.12.03): the test's three commands against the real
file — 118 BEGIN lines, `Total found: 118`, the
first root verifying with SSL_CERT_FILE set and failing with it pointing at a
missing file.
EOT
}
