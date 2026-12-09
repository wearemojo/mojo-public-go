package jsonclient

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/matryer/is"
	"github.com/wearemojo/mojo-public-go/lib/cher"
	"github.com/wearemojo/mojo-public-go/lib/merr"
	"gopkg.in/h2non/gock.v1"
)

func TestGetHTTPMethod(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	gock.New("http://coo.va/").
		Get("/test").
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "GET", "test", nil, nil, nil)

	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestPutHTTPMethod(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	gock.New("http://coo.va/").
		Put("/test").
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "PUT", "test", nil, nil, nil)
	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestPostHTTPMethod(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	gock.New("http://coo.va/").
		Post("/test").
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "POST", "test", nil, nil, nil)
	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestDeleteHTTPMethod(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	gock.New("http://coo.va/").
		Delete("/test").
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "DELETE", "test", nil, nil, nil)
	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestRequestQuery(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	paramKey := "testing"
	paramValue := "true"

	gock.New("http://coo.va/").
		Get("/test").
		MatchParam(paramKey, paramValue).
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "GET", "test", url.Values{paramKey: {paramValue}}, nil, nil)
	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestRequestBody(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	testJSON := map[string]bool{"testing": true}

	gock.New("http://coo.va/").
		Post("/test").
		MatchType("application/json; charset=utf-8").
		JSON(testJSON).
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "POST", "test", nil, testJSON, nil)
	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestRequestModifier(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	testJSON := map[string]bool{"testing": true}

	modifier := func(req *http.Request) {
		req.Header.Add("X-Test-Header", "test")
	}

	gock.New("http://coo.va/").
		Post("/test").
		MatchType("application/json; charset=utf-8").
		JSON(testJSON).
		MatchHeader("X-Test-Header", "test").
		Reply(http.StatusNoContent)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "POST", "test", nil, testJSON, nil, modifier)
	is.NoErr(err)
	is.True(gock.IsDone())
}

func TestResponseBody(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	gock.New("http://coo.va/").
		Get("/test").
		MatchHeader("Accept", "application/json").
		Reply(http.StatusOK).
		JSON(map[string]bool{"testing": true})

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	var response map[string]bool
	err := client.Do(t.Context(), "GET", "test", nil, nil, &response)
	is.NoErr(err)
	is.True(response["testing"])
	is.True(gock.IsDone())
}

func TestErrorUnmarshaling(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	responseError := cher.E{Code: "test_error"}

	gock.New("http://coo.va/").
		Get("/test").
		Reply(http.StatusBadRequest).
		JSON(responseError)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "GET", "test", nil, nil, nil)
	is.True(err != nil)
	is.Equal(responseError.Code, err.(cher.E).Code) //nolint:errorlint,forcetypeassert // required for test
	is.True(gock.IsDone())
}

func TestErrorCatching(t *testing.T) {
	is := is.New(t)

	defer gock.Off()

	gock.New("http://coo.va/").
		Get("/test").
		Reply(http.StatusInternalServerError)

	client := NewClient("http://coo.va/", nil)
	gock.InterceptClient(client.Client)

	err := client.Do(t.Context(), "GET", "test", nil, nil, nil)
	is.True(err != nil)
	is.Equal("internal_server_error", err.(cher.E).Code) //nolint:errorlint,forcetypeassert // required for test
	is.True(gock.IsDone())
}

func TestResponseDecodeFailure(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantMeta merr.M
	}{
		{
			name:     "wrong type",
			body:     `{"case":{"status":{"name":"open"}}}`,
			wantMeta: merr.M{"name": "/case/status", "expected": "string", "actual": "{", "host": "coo.va", "method": "GET"},
		},
		{
			name:     "malformed",
			body:     `{"email":}`,
			wantMeta: merr.M{"name": "/email", "offset": int64(9), "host": "coo.va", "method": "GET"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			is := is.New(t)

			defer gock.Off()

			gock.New("http://coo.va/").Get("/test").Reply(http.StatusOK).BodyString(test.body)

			client := NewClient("http://coo.va/", nil)
			gock.InterceptClient(client.Client)

			var response struct {
				Case struct {
					Status string `json:"status"`
				} `json:"case"`
			}
			err := client.Do(t.Context(), "GET", "test", nil, nil, &response)

			mErr, ok := errors.AsType[merr.E](err)
			is.True(ok)
			is.Equal(mErr.Code, merr.Code("response_decode_failed"))
			is.Equal(mErr.Meta, test.wantMeta)
			is.Equal(len(mErr.Reasons), 0)
		})
	}
}
