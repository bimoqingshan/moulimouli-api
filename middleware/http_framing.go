package middleware

import "net/http"

// CloseAfterChunkedRequest enforces RFC 9112 §6.1 before Gin can redirect or
// dispatch a request. net/http removes Content-Length when parsing chunked
// requests, so we cannot distinguish a conflicting length from an absent one.
func CloseAfterChunkedRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 1 && len(r.TransferEncoding) != 0 {
			w.Header().Set("Connection", "close")
			// A protocol switch would hand the connection to the upgraded handler.
			if len(r.Header.Values("Upgrade")) != 0 {
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
