package main

import (
	"net"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// rootDomain returns the registered domain of a host, like example.com for
// forge.example.com.
// It returns an empty string for a host without one, such as an IP address.
func rootDomain(host string) string {
	if net.ParseIP(host) != nil {
		return ""
	}
	root, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return ""
	}
	return root
}

// parseMailDomains splits a comma list of mail domains and drops empty ones.
func parseMailDomains(s string) []string {
	domains := []string{}
	for _, d := range strings.Split(s, ",") {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		domains = append(domains, d)
	}
	return domains
}

// allowEmail reports whether the domain of an email is in domains.
// "*" in domains allows every email.
func allowEmail(email string, domains []string) bool {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, d := range domains {
		if d == "*" || d == domain {
			return true
		}
	}
	return false
}

// hostedDomain returns the hd hint of the Google login page for domains.
// Several domains give "*", which shows Workspace accounts only.
// It returns an empty string when domains allow personal accounts with "*".
func hostedDomain(domains []string) string {
	for _, d := range domains {
		if d == "*" {
			return ""
		}
	}
	if len(domains) == 1 {
		return domains[0]
	}
	if len(domains) > 1 {
		return "*"
	}
	return ""
}
