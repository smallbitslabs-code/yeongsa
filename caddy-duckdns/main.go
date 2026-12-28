// Caddy with the DuckDNS DNS provider, for certificates when port 80 cannot be
// used. This is Caddy's own cmd/caddy/main.go plus one plugin. Versions are
// pinned in go.mod and go.sum.
package main

import (
	_ "time/tzdata"

	caddycmd "github.com/caddyserver/caddy/v2/cmd"

	_ "github.com/caddy-dns/duckdns"
	_ "github.com/caddyserver/caddy/v2/modules/standard"
)

func main() {
	caddycmd.Main()
}
