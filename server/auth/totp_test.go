package auth

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

// The SHA-1 vectors of RFC 6238, appendix B, cut to six digits.
func TestTOTPRFC6238(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for _, c := range []struct {
		unix int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}, {20000000000, "353130"}} {
		got, err := TOTPCode(secret, TOTPStep(time.Unix(c.unix, 0)))
		if err != nil || got != c.want {
			t.Errorf("at %d: %q %v, want %q", c.unix, got, err, c.want)
		}
	}
}

func TestVerifyTOTP(t *testing.T) {
	s := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	cur := TOTPStep(now)
	code, _ := TOTPCode(s, cur)
	if step, ok := VerifyTOTP(s, code[:3]+" "+code[3:], now, 0); !ok || step != cur {
		t.Fatalf("the current code: %d %v", step, ok)
	}
	if _, ok := VerifyTOTP(s, code, now, cur); ok {
		t.Error("a code of a used step passed")
	}
	prev, _ := TOTPCode(s, cur-1)
	if step, ok := VerifyTOTP(s, prev, now, 0); !ok || step != cur-1 {
		t.Error("the code of the step before did not pass")
	}
	old, _ := TOTPCode(s, cur-2)
	if _, ok := VerifyTOTP(s, old, now, 0); ok && old != code && old != prev {
		t.Error("a code two steps old passed")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if _, ok := VerifyTOTP(s, bad, now, 0); ok {
			t.Errorf("%q passed", bad)
		}
	}
	if !strings.HasPrefix(TOTPURI("invocheck acme", "a@b.test", s), "otpauth://totp/invocheck%20acme:a@b.test?") {
		t.Error(TOTPURI("invocheck acme", "a@b.test", s))
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes := NewRecoveryCodes()
	if len(codes) != RecoveryCodes || len(hashes) != RecoveryCodes {
		t.Fatal(len(codes))
	}
	seen := map[string]bool{}
	for i, c := range codes {
		if len(c) != 11 || c[5] != '-' || seen[c] {
			t.Errorf("code %q", c)
		}
		seen[c] = true
		if HashRecoveryCode(" "+strings.ToUpper(strings.ReplaceAll(c, "-", ""))) != hashes[i] {
			t.Errorf("the hash of %q differs for its typed forms", c)
		}
	}
}
