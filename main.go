
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	// Read configuration from environment variables or use defaults
	if host := os.Getenv("TUNEL_SERVER_HOST"); host != "" {
		ServerHost = host
	}
	if relaySub := os.Getenv("TUNEL_RELAY_SUBDOMAIN"); relaySub != "" {
		RelaySubdomain = relaySub
	}
	if apiSub := os.Getenv("TUNEL_API_SUBDOMAIN"); apiSub != "" {
		APISubdomain = apiSub
	}

	// Generate RSA key for the server to sign JWTs
	// In a production environment, the key should be loaded from a secure location
	serverKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Fatalf("Failed to generate RSA key: %v", err)
	}

	// Initialize in-memory store
	store := NewStore()

	// Initialize components
	controlAPI := NewControlAPI(store, serverKey)
	relayServer := NewRelayServer(store, &serverKey.PublicKey)
	proxyServer := NewProxyServer(store)

	// Define handlers for each service
	controlMux := http.NewServeMux()
	controlMux.HandleFunc("/register", controlAPI.registerHandler)

	relayMux := http.NewServeMux()
	relayMux.HandleFunc("/tunnel", relayServer.tunnelHandler)

	proxyMux := http.NewServeMux()
	proxyMux.HandleFunc("/", proxyServer.proxyHandler)

	// Start servers in separate goroutines
	go func() {
		fmt.Println("Control API listening on port :8080")
		if err := http.ListenAndServe(":8080", controlMux); err != nil {
			log.Fatalf("Control API server error: %v", err)
		}
	}()

	go func() {
		fmt.Println("Relay Server listening on port :9090")
		if err := http.ListenAndServe(":9090", relayMux); err != nil {
			log.Fatalf("Relay server error: %v", err)
		}
	}()

	go func() {
		fmt.Println("Frontend Proxy listening on port :8081")
		if err := http.ListenAndServe(":8081", proxyMux); err != nil {
			log.Fatalf("Proxy server error: %v", err)
		}
	}()

	// Wait for a shutdown signal (e.g., Ctrl+C)
	select {}
}
