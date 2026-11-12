package services

import (
	"testing"
)

func TestNormalizeAndValidateBDPhone(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"standard 11 digit", "01712345678", "+8801712345678", false},
		{"with +88 prefix", "+8801812345678", "+8801812345678", false},
		{"with 88 prefix", "8801912345678", "+8801912345678", false},
		{"with spaces and hyphens", "+88 01712-345678", "+8801712345678", false},
		{"empty phone", "", "", true},
		{"whitespace only", "   ", "", true},
		{"too short", "0171234", "", true},
		{"too long", "017123456789", "", true},
		{"wrong prefix", "02712345678", "", true},
		{"non-numeric", "017abcd5678", "", true},
		{"foreign US number", "+14155552671", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeAndValidateBDPhone(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %q, got nil (result %q)", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for input %q: %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateEmail(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"valid email", "guardian@example.com", "guardian@example.com", false},
		{"uppercase normalized", "  Parent.User@Gmail.COM ", "parent.user@gmail.com", false},
		{"empty email", "", "", true},
		{"missing @", "guardianexample.com", "", true},
		{"missing domain dot", "guardian@localhost", "", true},
		{"trailing dot in domain", "guardian@example.com.", "", true},
		{"display name not allowed", "Parent <guardian@example.com>", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateEmail(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil (%q)", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBuildNotifiersFactory(t *testing.T) {
	t.Run("development mode picks LogNotifier for both", func(t *testing.T) {
		cfg := AlertConfig{
			AppEnv:          "development",
			DryRun:          false,
			EffectiveDryRun: true,
		}
		emailN, smsN := BuildNotifiers(cfg)
		if _, ok := emailN.(*LogNotifier); !ok {
			t.Errorf("expected *LogNotifier for email in development, got %T", emailN)
		}
		if _, ok := smsN.(*LogNotifier); !ok {
			t.Errorf("expected *LogNotifier for sms in development, got %T", smsN)
		}
	})

	t.Run("production with dry run picks LogNotifier for both", func(t *testing.T) {
		cfg := AlertConfig{
			AppEnv:          "production",
			DryRun:          true,
			EffectiveDryRun: true,
			SMTPHost:        "smtp.example.com",
			SMSProvider:     "http",
			SMSAPIURL:       "https://sms.example.com/send",
		}
		emailN, smsN := BuildNotifiers(cfg)
		if _, ok := emailN.(*LogNotifier); !ok {
			t.Errorf("expected *LogNotifier for email in dry-run, got %T", emailN)
		}
		if _, ok := smsN.(*LogNotifier); !ok {
			t.Errorf("expected *LogNotifier for sms in dry-run, got %T", smsN)
		}
	})

	t.Run("production without dry run picks real notifiers", func(t *testing.T) {
		cfg := AlertConfig{
			AppEnv:          "production",
			DryRun:          false,
			EffectiveDryRun: false,
			SMTPHost:        "smtp.example.com",
			SMTPFrom:        "alerts@school.edu.bd",
			SMSProvider:     "http",
			SMSAPIURL:       "https://sms.example.com/send",
		}
		emailN, smsN := BuildNotifiers(cfg)
		if _, ok := emailN.(*SMTPNotifier); !ok {
			t.Errorf("expected *SMTPNotifier for email in production, got %T", emailN)
		}
		smsWrapper, ok := smsN.(*SMSNotifier)
		if !ok {
			t.Fatalf("expected *SMSNotifier for sms in production, got %T", smsN)
		}
		if _, ok := smsWrapper.provider.(*HTTPSMSProvider); !ok {
			t.Errorf("expected *HTTPSMSProvider, got %T", smsWrapper.provider)
		}
	})

	t.Run("production with sms_provider=log picks LogSMSProvider", func(t *testing.T) {
		cfg := AlertConfig{
			AppEnv:          "production",
			DryRun:          false,
			EffectiveDryRun: false,
			SMSProvider:     "log",
		}
		_, smsN := BuildNotifiers(cfg)
		smsWrapper, ok := smsN.(*SMSNotifier)
		if !ok {
			t.Fatalf("expected *SMSNotifier, got %T", smsN)
		}
		if _, ok := smsWrapper.provider.(*LogSMSProvider); !ok {
			t.Errorf("expected *LogSMSProvider, got %T", smsWrapper.provider)
		}
	})
}
