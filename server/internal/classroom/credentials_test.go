package classroom

import (
	"strings"
	"testing"
	"time"
)

func TestCredentials(t *testing.T) {
	password := "synthetic test passphrase"
	first, second := hashPassword(password), hashPassword(password)
	if first == second || !strings.HasPrefix(first, argonHeader) || !verifyPassword(password, first) {
		t.Fatal("expected independently salted, verifiable Argon2id hashes")
	}
	if verifyPassword(password+"!", first) || verifyPassword(password, strings.Replace(first, "m=19456", "m=999999999", 1)) {
		t.Fatal("accepted a wrong password or unsupported Argon2 parameters")
	}
	if validPassword("short") || validPassword(strings.Repeat("x", 129)) {
		t.Fatal("password limits were not enforced")
	}
	token, digest := newCredential(codePrefix)
	parsed, ok := hashCredential(token, codePrefix)
	if !ok || string(parsed) != string(digest) {
		t.Fatal("issued code did not round trip to its stored digest")
	}
	if _, ok := hashCredential(token, userPrefix); ok {
		t.Fatal("a redeemable code was accepted as a user credential")
	}
}

func TestLoginBudget(t *testing.T) {
	var budget loginBudget
	now := time.Now()
	for i := 0; i < 12; i++ {
		if !budget.allow("peer", now) {
			t.Fatalf("request %d blocked too early", i+1)
		}
	}
	if budget.allow("peer", now) || !budget.allow("another-peer", now) || !budget.allow("peer", now.Add(time.Minute)) {
		t.Fatal("login rate limit did not isolate peers or expire")
	}
}

func TestPostgreSQLRejectsUnverifiedTCP(t *testing.T) {
	for _, mode := range []string{"disable", "allow", "prefer", "require", "verify-ca"} {
		db, err := Open(t.Context(), "postgres://127.0.0.1:1/classroom?sslmode="+mode)
		if db != nil || err == nil || !(strings.Contains(err.Error(), "verify-full") || strings.Contains(err.Error(), "fallback")) {
			t.Fatalf("unsafe PostgreSQL mode %s was not rejected before dialing: %v", mode, err)
		}
	}
}

func BenchmarkArgon2idVerification(b *testing.B) {
	password := "synthetic test passphrase"
	encoded := hashPassword(password)
	b.ReportAllocs()
	for b.Loop() {
		if !verifyPassword(password, encoded) {
			b.Fatal("failed to verify benchmark fixture")
		}
	}
}
