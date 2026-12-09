package api

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/appthrust/appserver-go/appserver/requestlog"
)

func rejectionReason(err error) string {
	message := strings.ToLower(err.Error())
	for _, r := range []struct{ reason, needle string }{{"missing_bearer", "bearer token required"}, {"raw_access_key", "raw_key_not_accepted"}, {"issuer", "issuer"}, {"audience", "audience"}, {"expired_or_not_yet_valid", "expired"}, {"expired_or_not_yet_valid", "not currently valid"}, {"signature_or_keys", "signature"}, {"signature_or_keys", "keys"}, {"claims_shape", "claims"}, {"malformed_jwt", "jwt"}} {
		if strings.Contains(message, r.needle) {
			return r.reason
		}
	}
	return "other"
}

var edgeSessionCookie = regexp.MustCompile(`^(IdToken|AccessToken|RefreshToken|OauthHMAC|OauthExpires|OauthNonce|CodeVerifier)(-[0-9a-f]+)?$`)

func expireEdgeSession(w http.ResponseWriter, r *http.Request) {
	for _, cookie := range r.Cookies() {
		if edgeSessionCookie.MatchString(cookie.Name) {
			http.SetCookie(w, &http.Cookie{Name: cookie.Name, Path: "/", MaxAge: -1, Secure: true, HttpOnly: true})
		}
	}
}
func SafePath(path string) string {
	if strings.HasPrefix(path, "/feed/") {
		_, rest, ok := strings.Cut(strings.TrimPrefix(path, "/feed/"), "/")
		if ok {
			return "/feed/{token}/" + rest
		}
		return "/feed/{token}"
	}
	return path
}

type originalURLKey struct{}
type originalRequestURL struct {
	url *url.URL
	uri string
}

// Logged hides the path capability before requestlog snapshots it. The actual
// handler receives the original URL; only the completion log sees the redaction.
func Logged(next http.Handler, output io.Writer) http.Handler {
	logged := requestlog.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if original, ok := r.Context().Value(originalURLKey{}).(originalRequestURL); ok {
			r.URL = original.url
			r.RequestURI = original.uri
		}
		next.ServeHTTP(w, r)
	}), requestlog.Options{Service: "skill-hub", Output: output})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/feed/") {
			original := originalRequestURL{r.URL, r.RequestURI}
			r = r.Clone(context.WithValue(r.Context(), originalURLKey{}, original))
			r.URL.Path = SafePath(r.URL.Path)
			r.URL.RawPath = ""
			r.URL.RawQuery = ""
			r.RequestURI = r.URL.Path
		}
		logged.ServeHTTP(w, r)
	})
}
