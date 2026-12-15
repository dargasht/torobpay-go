package torobpay

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
)

// Helper function to create the expected base64 encoded string for verification
func expectedBasicAuth(clientID, clientSecret string) string {
	credential := clientID + ":" + clientSecret
	encoded := base64.StdEncoding.EncodeToString([]byte(credential))
	return "Basic " + encoded
}

func TestGenerateBasicAuthHeaderValue(t *testing.T) {
	tests := []struct {
		name         string
		clientID     string
		clientSecret string
		want         string
	}{
		{
			name:         "Standard Credentials",
			clientID:     "client123",
			clientSecret: "secret456",
			want:         expectedBasicAuth("client123", "secret456"),
		},
		{
			name:         "Empty ClientID",
			clientID:     "",
			clientSecret: "secret",
			want:         expectedBasicAuth("", "secret"), // Expected: "Basic OnNlY3JldA=="
		},
		{
			name:         "Empty ClientSecret",
			clientID:     "client",
			clientSecret: "",
			want:         expectedBasicAuth("client", ""), // Expected: "Basic Y2xpZW50Og=="
		},
		{
			name:         "Both Empty",
			clientID:     "",
			clientSecret: "",
			want:         expectedBasicAuth("", ""), // Expected: "Basic Og=="
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generateBasicAuthHeaderValue(tt.clientID, tt.clientSecret)
			if got != tt.want {
				t.Errorf("generateBasicAuthHeaderValue() got = %v, want %v", got, tt.want)
			}
		})
	}
}

// --- Tests for generateJWTReqBody ---

func TestGenerateJWTReqBody(t *testing.T) {
	tests := []struct {
		name     string
		username string
		password string
		wantBody JWTRequest
	}{
		{
			name:     "Standard Credentials",
			username: "testuser",
			password: "password123",
			wantBody: JWTRequest{Username: "testuser", Password: "password123"},
		},
		{
			name:     "Empty Fields",
			username: "",
			password: "",
			wantBody: JWTRequest{Username: "", Password: ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotBytes := generateJWTReqBody(tt.username, tt.password)

			// 1. Unmarshal the resulting bytes back into a struct to check structure
			var gotBody JWTRequest
			err := json.Unmarshal(gotBytes, &gotBody)
			if err != nil {
				t.Fatalf("generateJWTReqBody() returned invalid JSON: %v", err)
			}

			// 2. Compare the resulting struct against the expected struct
			if !reflect.DeepEqual(gotBody, tt.wantBody) {
				t.Errorf("generateJWTReqBody() returned JSON unmarshaled to:\n\t got: %+v\n\twant: %+v", gotBody, tt.wantBody)
			}
		})
	}
}

// Test the panic condition
func TestGenerateJWTReqBody_NoPanic(t *testing.T) {

	// Since both Username and Password are strings, json.Marshal will not fail
	// under normal circumstances. We test to ensure it *doesn't* panic with valid input.
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("generateJWTReqBody() panicked unexpectedly with valid input: %v", r)
		}
	}()

	// The function should run without panicking
	_ = generateJWTReqBody("valid_user", "valid_password")
}
