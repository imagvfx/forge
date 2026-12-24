package forge

// OIDC stands for OpenID Connect.
type OIDC struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	HostDomain   string
}
