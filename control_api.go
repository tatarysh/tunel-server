package main

import (
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ControlAPI handles the Control Plane logic.
type ControlAPI struct {
	store      *Store
	privateKey *rsa.PrivateKey
}

func NewControlAPI(store *Store, privateKey *rsa.PrivateKey) *ControlAPI {
	return &ControlAPI{store: store, privateKey: privateKey}
}

// registerHandler handles the client registration process.
func (a *ControlAPI) registerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate and parse the public key
	pubKey, err := parsePublicKey(req.PublicKey)
	if err != nil {
		http.Error(w, fmt.Sprintf("Invalid public key: %v", err), http.StatusBadRequest)
		return
	}

	// Calculate the public key fingerprint
	fingerprint, err := calculateFingerprint(pubKey)
	if err != nil {
		http.Error(w, "Failed to calculate fingerprint", http.StatusInternalServerError)
		return
	}

	// Check if a client with this public key already exists
	existingClient, exists := a.store.GetClientByFingerprint(fingerprint)
	if exists {
		// If so, just generate a new JWT for the existing subdomain
		returnLease(w, existingClient, a.privateKey)
		return
	}

	// Allocate a subdomain
	subdomain := a.allocateSubdomain(req.RequestedSubdomain)
	if subdomain == "" {
		http.Error(w, "Subdomain is already taken", http.StatusConflict)
		return
	}

	// Create a new client record
	client := &Client{
		PublicKey:          pubKey,
		PublicKeyPEM:       req.PublicKey,
		Fingerprint:        fingerprint,
		Subdomain:          subdomain,
		RegistrationTime: time.Now(),
	}

	// Save the client in the store
	a.store.AddClient(client)
	fmt.Printf("[ControlAPI] Registered new client: subdomain=%s, fingerprint=%s\n", subdomain, fingerprint)

	// Return the response with JWT
	returnLease(w, client, a.privateKey)
}

// returnLease generates a JWT and sends the response to the client.
func returnLease(w http.ResponseWriter, client *Client, privateKey *rsa.PrivateKey) {
	// Generate JWT
	jwtToken, err := generateJWT(client.Subdomain, client.Fingerprint, privateKey)
	if err != nil {
		http.Error(w, "Failed to generate JWT", http.StatusInternalServerError)
		return
	}

	// Prepare the response
	resp := RegisterResponse{
		AssignedSubdomain: fmt.Sprintf("%s.%s", client.Subdomain, ServerHost),
		LeaseJWT:          jwtToken,
		RelayURL:          fmt.Sprintf("wss://%s.%s/tunnel", RelaySubdomain, ServerHost),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

// allocateSubdomain allocates a subdomain - either requested or random.
func (a *ControlAPI) allocateSubdomain(requested string) string {
	if requested != "" {
		_, exists := a.store.GetClientBySubdomain(requested)
		if !exists {
			return requested
		}
		return "" // Taken
	}
	// Generate a random one until a free one is found
	for i := 0; i < 100; i++ {
		randomSub := strings.ToLower(uuid.New().String()[:8])
		_, exists := a.store.GetClientBySubdomain(randomSub)
		if !exists {
			return randomSub
		}
	}
	return "" // Failed to find a free one
}

// --- Helper Functions ---

func parsePublicKey(pubKeyPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(pubKeyPEM))
	if block == nil {
		return nil, fmt.Errorf("failed to parse PEM block containing the public key")
	}

	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse DER encoded public key: %w", err)
	}

	switch pub := pub.(type) {
	case *rsa.PublicKey:
		return pub, nil
	default:
		return nil, fmt.Errorf("not an RSA public key")
	}
}

func calculateFingerprint(pubKey *rsa.PublicKey) (string, error) {
	pubBytes, err := x509.MarshalPKIXPublicKey(pubKey)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(pubBytes)
	return hex.EncodeToString(hash[:]), nil
}

func generateJWT(subdomain, fingerprint string, privateKey *rsa.PrivateKey) (string, error) {
	claims := jwt.MapClaims{
		"sub": subdomain,
		"fp":  fingerprint,
		"exp": time.Now().Add(JWTLeaseDuration).Unix(),
		"iat": time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	return token.SignedString(privateKey)
}
