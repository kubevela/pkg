// Send a CONNECT to a proxy, and read back whether it agreed to open the tunnel.
import "vela/http"

tunnel: http.#Connect & {
	$params: url: "https://proxy.example.com:3128"
}

output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "proxy-check"
	data: status:   "\(tunnel.$returns.statusCode)"
}
