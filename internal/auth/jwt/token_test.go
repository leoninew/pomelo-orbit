package authsvc

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestTokenServiceSignsAndVerifiesToken(t *testing.T) {
	service := NewTokenService("test-secret")
	token, err := service.Sign("user-1", "admin")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := service.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Sub != "user-1" || claims.Username != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestTokenServiceRejectsInvalidSignature(t *testing.T) {
	service := NewTokenService("test-secret")
	token, err := service.Sign("user-1", "admin")
	if err != nil {
		t.Fatal(err)
	}
	other := NewTokenService("other-secret")
	if _, err := other.Verify(token); err == nil {
		t.Fatal("expected invalid signature")
	}
}

func TestTokenServiceRejectsInvalidFormat(t *testing.T) {
	service := NewTokenService("test-secret")
	if _, err := service.Verify("not-a-token"); err == nil {
		t.Fatal("expected invalid token format")
	}
}

func TestTokenServiceRejectsEmptySecretUnsupportedAlgAndExactExpiry(t *testing.T) {
	empty := NewTokenService("   ")
	if _, err := empty.Sign("user-1", "admin"); err == nil {
		t.Fatal("expected Sign to reject empty secret")
	}
	valid, err := NewTokenService("test-secret").Sign("user-1", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.Verify(valid); err == nil {
		t.Fatal("expected Verify to reject empty secret")
	}

	service := NewTokenService("test-secret")
	claimsJSON, err := json.Marshal(Claims{Sub: "user-1", Username: "admin", Exp: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	for _, badHeader := range []string{`{"alg":"none","typ":"JWT"}`, `{"alg":"HS512","typ":"JWT"}`, `{"alg":"HS256","typ":"OTHER"}`} {
		h := base64.RawURLEncoding.EncodeToString([]byte(badHeader))
		b := base64.RawURLEncoding.EncodeToString(claimsJSON)
		signed := h + "." + b
		forged := signed + "." + service.jwtSignature(signed)
		if _, err := service.Verify(forged); err == nil {
			t.Fatalf("expected Verify to reject header %s", badHeader)
		}
	}

	expiredJSON, err := json.Marshal(Claims{Sub: "user-1", Username: "admin", Exp: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	expiredToken := service.signJwt(expiredJSON)
	if _, err := service.Verify(expiredToken); err == nil {
		t.Fatal("expected exp == now to be rejected as expired")
	}
}
