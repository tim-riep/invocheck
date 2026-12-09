package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// CallbackTestRequest is the body of POST /callbacks/test.
type CallbackTestRequest struct {
	URL string `json:"url"`
}

// CallbackTestResult is the answer of POST /callbacks/test.
type CallbackTestResult = callback.TestResult

// testCallback is POST /callbacks/test: one signed test delivery to the
// URL at once, without a job or retries; the answer (200) says what the
// receiver answered.
func (o Options) testCallback(w http.ResponseWriter, r *http.Request) {
	var req CallbackTestRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || strings.TrimSpace(req.URL) == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with url")
		return
	}
	t := tenancy.FromContext(r.Context())
	res, err := o.Callbacks.Test(r.Context(), t.ID, strings.TrimSpace(req.URL))
	switch {
	case errors.Is(err, callback.ErrNoSecret):
		httpx.Error(w, http.StatusConflict, "no_callback_secret", "the tenant has no callback secret; set one first")
	case errors.Is(err, callback.ErrURL):
		httpx.Error(w, http.StatusBadRequest, "bad_callback_url", err.Error())
	case errors.Is(err, callback.ErrTestLimit):
		w.Header().Set("Retry-After", strconv.Itoa(int(callback.TestEvery.Seconds())))
		httpx.Error(w, http.StatusTooManyRequests, "too_many_tests", "too many test deliveries; try again in a minute")
	case err != nil:
		o.internal(w, r, err, "testing a callback", "the test delivery could not be made")
	default:
		httpx.JSON(w, http.StatusOK, res)
	}
}
