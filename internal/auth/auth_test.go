package auth

import (
	"testing"
	"time"
)

func TestJWTGenerationAndVerification(t *testing.T) {
	mgr := NewAuthManager()
	mgr.jwtSecret = []byte("super-secret-key-for-test-32bytes!")
	mgr.enabled = true
	mgr.username = "testadmin"

	// 1. Valid token
	token, err := mgr.GenerateToken("testadmin", 2*time.Second)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := mgr.VerifyToken(token)
	if err != nil {
		t.Fatalf("VerifyToken failed: %v", err)
	}
	if claims.Subject != "testadmin" {
		t.Errorf("Expected subject testadmin, got %s", claims.Subject)
	}

	// 2. Tampered token
	tampered := token + "tamper"
	_, err = mgr.VerifyToken(tampered)
	if err == nil {
		t.Errorf("Expected error for tampered token, got nil")
	}

	// 3. Expired token
	expiredToken, err := mgr.GenerateToken("testadmin", -1*time.Second)
	if err != nil {
		t.Fatalf("GenerateToken for expired token failed: %v", err)
	}
	_, err = mgr.VerifyToken(expiredToken)
	if err == nil {
		t.Errorf("Expected error for expired token, got nil")
	}
}

func TestPasswordVerificationAndToggle(t *testing.T) {
	mgr := NewAuthManager()
	mgr.jwtSecret = []byte("super-secret-key-for-test-32bytes!")

	// Initially disabled
	if mgr.IsEnabled() {
		t.Errorf("Expected auth to be disabled initially")
	}

	// Enable with password
	err := mgr.ToggleAuth(true, "myPassword123")
	if err != nil {
		t.Fatalf("ToggleAuth enable failed: %v", err)
	}
	if !mgr.IsEnabled() {
		t.Errorf("Expected auth to be enabled")
	}

	// Verify correct password
	if !mgr.VerifyPassword("admin", "myPassword123") {
		t.Errorf("VerifyPassword failed with correct password")
	}

	// Verify wrong password
	if mgr.VerifyPassword("admin", "wrongPass") {
		t.Errorf("VerifyPassword succeeded with wrong password")
	}

	// Disable auth
	err = mgr.ToggleAuth(false, "")
	if err != nil {
		t.Fatalf("ToggleAuth disable failed: %v", err)
	}
	if mgr.IsEnabled() {
		t.Errorf("Expected auth to be disabled")
	}
}
