package jsonclient

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	pathlib "path"
	"strings"
	"time"

	"github.com/wearemojo/mojo-public-go/lib/cher"
	"github.com/wearemojo/mojo-public-go/lib/merr"
	"github.com/wearemojo/mojo-public-go/lib/version"
)

type ResponseBodyHandler func(res *http.Response) error

// ErrNoResponse is returned when a client request is given a body to
// unmarshal to however the server does not return any content (HTTP 204).
var ErrNoResponse = ClientRequestError{"no response to unmarshal to body", nil}

// DefaultUserAgent is the default HTTP User-Agent Header that is presented to the server.
var DefaultUserAgent = "jsonclient/" + version.Truncated + " (+https://github.com/wearemojo/mojo-public-go/tree/main/lib/jsonclient)"

// Client represents a json-client HTTP client.
type Client struct {
	Scheme string
	Host   string
	Prefix string

	UserAgent string

	Client *http.Client
}

// NewClient returns a client configured with a transport scheme, remote host
// and URL prefix supplied as a URL <scheme>://<host></prefix>
func NewClient(baseURL string, client *http.Client) *Client {
	remote, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}

	if client == nil {
		client = &http.Client{
			Timeout: 5 * time.Second,
		}
	}

	return &Client{
		Scheme: remote.Scheme,
		Host:   remote.Host,
		Prefix: remote.Path,

		UserAgent: DefaultUserAgent,

		Client: client,
	}
}

// Do executes an HTTP request against the configured server.
func (c *Client) Do(ctx context.Context, method, path string, params url.Values, src, dst any, requestModifiers ...func(r *http.Request)) error {
	return c.do(ctx, method, path, nil, params, src, defaultJSONHandler(ctx, dst, method, path), requestModifiers...)
}

// DoWithHeaders executes an HTTP request against the configured server with custom headers.
func (c *Client) DoWithHeaders(ctx context.Context, method, path string, headers http.Header, params url.Values, src, dst any, requestModifiers ...func(r *http.Request)) error {
	return c.do(ctx, method, path, headers, params, src, defaultJSONHandler(ctx, dst, method, path), requestModifiers...)
}

// DoWithHandler executes an HTTP request against the configured server,
// and runs the response body through `responseHandler`. Useful for when
// having access to the response body is useful, such as streaming the response.
func (c *Client) DoWithHandler(
	ctx context.Context,
	method, path string,
	headers http.Header,
	params url.Values,
	src any,
	responseHandler ResponseBodyHandler,
	requestModifiers ...func(r *http.Request),
) error {
	return c.do(ctx, method, path, headers, params, src, responseHandler, requestModifiers...)
}

func (c *Client) do(
	ctx context.Context,
	method, path string,
	headers http.Header,
	params url.Values,
	src any,
	responseHandler ResponseBodyHandler,
	requestModifiers ...func(r *http.Request),
) error {
	fullPath := pathlib.Join("/", c.Prefix, path)
	req := &http.Request{
		Method: method,
		URL: &url.URL{
			Scheme: c.Scheme,
			Host:   c.Host,
			Path:   fullPath,
		},
		Header: http.Header{
			"Accept":     []string{"application/json"},
			"User-Agent": []string{c.UserAgent},
		},
		Host: c.Host,
	}

	if params != nil {
		req.URL.RawQuery = params.Encode()
	}

	maps.Copy(req.Header, headers)

	for _, modifier := range requestModifiers {
		modifier(req)
	}

	err := setRequestBody(req, src)
	if err != nil {
		return ClientRequestError{"could not marshal", err}
	}

	res, err := c.Client.Do(req.WithContext(ctx))
	if err != nil {
		if netErr, ok := errors.AsType[net.Error](err); ok {
			if netErr.Timeout() {
				return cher.New(cher.RequestTimeout, cher.M{"method": method, "path": fullPath, "host": c.Host, "scheme": c.Scheme, "timeout_error": netErr.Error()})
			}

			return ClientTransportError{method, path, "request failed", netErr}
		}

		return ClientTransportError{method, path, "unknown error", err}
	}

	defer res.Body.Close()

	return handleResponseWith(res, method, path, responseHandler)
}

func setRequestBody(req *http.Request, src any) error {
	if src != nil {
		data, err := json.Marshal(src)
		if err != nil {
			return err
		}

		req.Body = io.NopCloser(bytes.NewReader(data))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
		req.ContentLength = int64(len(data))

		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	return nil
}

func handleResponseWith(res *http.Response,
	method, path string,
	responseHandler ResponseBodyHandler,
) error {
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return responseHandler(res)
	}

	resBody, err := io.ReadAll(res.Body)
	if err != nil {
		return ClientTransportError{method, path, "could not read response body stream", err}
	}

	var body cher.E
	if err := json.Unmarshal(resBody, &body); err == nil && body.Code != "" {
		return body
	}

	var errorResBody any
	if err := json.Unmarshal(resBody, &errorResBody); err != nil {
		errorResBody = string(resBody)
	}

	statusText := http.StatusText(res.StatusCode)
	if statusText == "" {
		statusText = "unknown"
	}

	statusParts := strings.Fields(statusText)

	for i := range statusParts {
		statusParts[i] = strings.ToLower(statusParts[i])
	}

	newErrorMessage := strings.Join(statusParts, "_")

	return cher.New(newErrorMessage, cher.M{
		"httpStatus": res.StatusCode,
		"data":       errorResBody,
		"method":     res.Request.Method,
		"url":        res.Request.URL.String(),
	})
}

func defaultJSONHandler(ctx context.Context, dst any, method, path string) ResponseBodyHandler {
	return func(res *http.Response) error {
		if dst == nil {
			return nil
		}
		if res.StatusCode == http.StatusNoContent || res.Body == nil {
			return ErrNoResponse
		}
		err := json.UnmarshalDecode(jsontext.NewDecoder(res.Body), dst)
		if errors.Is(err, io.EOF) {
			return ErrNoResponse
		}

		// A body cut off mid-stream is a transport failure, not a bad payload.
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return ClientTransportError{method, path, "response body truncated", io.ErrUnexpectedEOF}
		}

		// The decode error is not kept as a reason: its message can echo
		// values from the response body.
		if semanticErr, ok := errors.AsType[*json.SemanticError](err); ok {
			meta := merr.M{"name": string(semanticErr.JSONPointer), "host": res.Request.URL.Host, "method": method}

			// both are documented as potentially unknown
			if semanticErr.GoType != nil {
				meta["expected"] = semanticErr.GoType.Kind().String()
			}
			if semanticErr.JSONKind != 0 {
				meta["actual"] = semanticErr.JSONKind.String()
			}

			return merr.New(ctx, "response_decode_failed", meta)
		}
		if syntacticErr, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			meta := merr.M{"offset": syntacticErr.ByteOffset, "host": res.Request.URL.Host, "method": method}
			if syntacticErr.JSONPointer != "" {
				meta["name"] = string(syntacticErr.JSONPointer)
			}

			return merr.New(ctx, "response_decode_failed", meta)
		}
		if err != nil {
			return ClientTransportError{method, path, "could not unmarshal", err}
		}
		return nil
	}
}

// ClientRequestError is returned when an error related to
// constructing a client request occurs.
type ClientRequestError struct {
	ErrorString string

	cause error
}

// Cause returns the causal error (if wrapped) or nil
func (cre ClientRequestError) Cause() error {
	return cre.cause
}

func (cre ClientRequestError) Error() string {
	if cre.cause != nil {
		return cre.ErrorString + ": " + cre.cause.Error()
	}

	return cre.ErrorString
}

// ClientTransportError is returned when an error related to
// executing a client request occurs.
type ClientTransportError struct {
	Method, Path, ErrorString string

	cause error
}

// Cause returns the causal error (if wrapped) or nil
func (cte ClientTransportError) Cause() error {
	return cte.cause
}

func (cte ClientTransportError) Error() string {
	if cte.cause != nil {
		return fmt.Sprintf("%s %s %s: %s", cte.Method, cte.Path, cte.ErrorString, cte.cause.Error())
	}

	return fmt.Sprintf("%s %s %s", cte.Method, cte.Path, cte.ErrorString)
}
