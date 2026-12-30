package utils

import "testing"

func TestLoadSecretsFromInfisical_OptionalWhenNotConfigured(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("INFISICAL_CLIENT_ID", "")
	t.Setenv("INFISICAL_CLIENT_SECRET", "")
	t.Setenv("INFISICAL_URL", "")
	t.Setenv("INFISICAL_PROJECT_ID", "")
	t.Setenv("INFISICAL_PROJECT_SLUG", "")

	if err := LoadSecretsFromInfisical(); err != nil {
		t.Fatalf("Infisical should be optional when no credentials are configured: %v", err)
	}
}

func TestLoadSecretsFromInfisical_RejectsPartialConfiguration(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("INFISICAL_CLIENT_ID", "client-id")
	t.Setenv("INFISICAL_CLIENT_SECRET", "")
	t.Setenv("INFISICAL_URL", "")

	if err := LoadSecretsFromInfisical(); err == nil {
		t.Fatal("expected an error for partial Infisical credentials")
	}
}

func TestLoadSecretsFromInfisical_RejectsMissingSiteURL(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("INFISICAL_CLIENT_ID", "client-id")
	t.Setenv("INFISICAL_CLIENT_SECRET", "client-secret")
	t.Setenv("INFISICAL_URL", "")

	if err := LoadSecretsFromInfisical(); err == nil {
		t.Fatal("expected an error when INFISICAL_URL is missing")
	}
}

func TestLoadSecretsFromInfisical_RejectsMissingProjectInProd(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("INFISICAL_CLIENT_ID", "client-id")
	t.Setenv("INFISICAL_CLIENT_SECRET", "client-secret")
	t.Setenv("INFISICAL_URL", "https://infisical.example.com")
	t.Setenv("INFISICAL_PROJECT_ID", "")
	t.Setenv("INFISICAL_PROJECT_SLUG", "")

	if err := LoadSecretsFromInfisical(); err == nil {
		t.Fatal("expected an error when INFISICAL_PROJECT_ID and INFISICAL_PROJECT_SLUG are missing in production")
	}
}
