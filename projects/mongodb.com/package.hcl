# mongodb.com ships a VENDORED upstream binary, so its dependencies are the
# libraries that binary links, and they differ by platform. pkgxdev/pantry
# 4c8de1e (2026-12-09, "fix(mongodb.com) closes #15320 ...") split the flat
# `curl.se: 8` / `openssl.org: 1.1` into a darwin and a linux arm; this file
# follows it, because the overlay WINS for consumers and a flat curl.se here
# is reported by packages' overlaycheck as `dependencies.curl.se: dropped`.
#
#   darwin  libcurl 8, as before (openssl is pinned ^3 by packages'
#           overrides/mongodb.com.hcl, not here)
#   linux   the Ubuntu 22.04 binary links libssl.so.3 and libcurl, hence
#           curl.se/ssl3 (curl built against OpenSSL 3) and openssl ^3

dependencies = {
  "openssl.org" = "^3"
  darwin = {
    "curl.se" = 8
  }
  linux = {
    "curl.se/ssl3" = "*"
  }
}
