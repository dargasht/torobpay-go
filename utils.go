package torobpay

import (
	"encoding/base64"
	"encoding/json"
)

func generateBasicAuthHeaderValue(clientID, clientSecret string) string {
	credential := clientID + ":" + clientSecret
	encodedCredential := base64.StdEncoding.EncodeToString([]byte(credential))
	return "Basic " + encodedCredential
}

func generateJWTReqBody(username, password string) []byte {
	payload := JWTRequest{
		Username: username,
		Password: password,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return b
}

// IntPtr returns a pointer to v. Handy for optional integer fields such as CartItem.CommissionType.
func IntPtr(v int) *int {
	return &v
}
