package authx

import "testing"

func testParams() Argon2Params {
	return Argon2Params{
		Memory:      8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  8,
		KeyLength:   16,
	}
}

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPasswordWithParams("Admin@12345", testParams())
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if hash == "Admin@12345" {
		t.Fatal("password must not be stored in plain text")
	}

	ok, err := VerifyPassword("Admin@12345", hash)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !ok {
		t.Fatal("expected password to verify")
	}

	ok, err = VerifyPassword("wrong", hash)
	if err != nil {
		t.Fatalf("verify wrong: %v", err)
	}
	if ok {
		t.Fatal("wrong password must not verify")
	}
}

func TestVerifyPasswordErrors(t *testing.T) {
	cases := map[string]string{
		"empty":            "",
		"wrong-algorithm":  "$argon2i$v=19$m=8192,t=1,p=1$c2FsdA$aGFzaA",
		"missing-segments": "$argon2id$v=19$m=8192,t=1,p=1$c2FsdA",
		"bad-params":       "$argon2id$v=19$m=0,t=0,p=0$c2FsdA$aGFzaA",
	}
	for name, encoded := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := VerifyPassword("x", encoded); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestHashRejectsEmptyPassword(t *testing.T) {
	if _, err := HashPasswordWithParams("", testParams()); err == nil {
		t.Fatal("expected an error for empty password")
	}
}
