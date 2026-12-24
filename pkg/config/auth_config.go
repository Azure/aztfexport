package config

import (
	"fmt"
	"strings"
)

const redactedPlaceholder = "[REDACTED]"

type AuthConfig struct {
	Environment        string
	TenantID           string
	AuxiliaryTenantIDs []string

	ClientID                  string
	ClientSecret              string
	ClientCertificateEncoded  string
	ClientCertificatePassword string

	OIDCTokenRequestToken string
	OIDCTokenRequestURL   string
	OIDCAssertionToken    string

	UseAzureCLI        bool
	UseManagedIdentity bool
	UseOIDC            bool
}

func (c AuthConfig) redacted() AuthConfig {
	r := c
	if r.ClientSecret != "" {
		r.ClientSecret = redactedPlaceholder
	}
	if r.ClientCertificateEncoded != "" {
		r.ClientCertificateEncoded = redactedPlaceholder
	}
	if r.ClientCertificatePassword != "" {
		r.ClientCertificatePassword = redactedPlaceholder
	}
	if r.OIDCTokenRequestToken != "" {
		r.OIDCTokenRequestToken = redactedPlaceholder
	}
	if r.OIDCTokenRequestURL != "" {
		r.OIDCTokenRequestURL = redactedPlaceholder
	}
	if r.OIDCAssertionToken != "" {
		r.OIDCAssertionToken = redactedPlaceholder
	}
	return r
}

// GoString implements fmt.GoStringer to redact sensitive authentication fields in %#v output.
func (c AuthConfig) GoString() string {
	type authConfigAlias AuthConfig
	s := fmt.Sprintf("%#v", authConfigAlias(c.redacted()))
	return "config.AuthConfig" + strings.TrimPrefix(s, "config.authConfigAlias")
}

// String implements fmt.Stringer to redact sensitive authentication fields in %v/%s output.
func (c AuthConfig) String() string {
	type authConfigAlias AuthConfig
	return fmt.Sprintf("%+v", authConfigAlias(c.redacted()))
}
