# mongodb.com ships a VENDORED upstream binary, so its dependencies are the
# libraries that binary links, and they differ by platform. pkgxdev/pantry
# 4c8de1e (2026-12-09, "fix(mongodb.com)") moved BOTH curl.se and openssl.org
# under the platform keys; there is no top-level entry any more:
#
#   upstream darwin  curl.se 8,           openssl.org 1.1
#   upstream linux   curl.se/ssl3 "*",    openssl.org ^3
#
# This file mirrors that split, because the overlay WINS for consumers and a
# flat curl.se here is reported by packages' overlaycheck as
# `dependencies.curl.se: dropped`.
#
# openssl.org is ^3 on BOTH. The registry holds no 1.x (every artifact is 3.x
# or 4.x) and 1.1.1 is end-of-life since 2023, so upstream's darwin `1.1` cannot
# resolve. Merging is deep (zpkb recipefile/overridden.go mergeRecipe: a key the
# overlay omits is inherited) and platform keys override plain ones when the
# dependencies are reduced (build/build.go), so a top-level openssl.org here
# would NOT reach darwin: the darwin map must say it itself.

dependencies = {
  darwin = {
    "curl.se"     = 8
    "openssl.org" = "^3"
  }
  linux = {
    "curl.se/ssl3" = "*"
    "openssl.org"  = "^3"
  }
}
