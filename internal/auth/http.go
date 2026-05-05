package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

type httpAuth struct {
	url string
}

var (
	_ PlainAuthenticator = (*httpAuth)(nil)
)

func newHTTP(url string) (*Authenticator, error) {
	return &Authenticator{
		Plain: &httpAuth{
			url: url,
		},
	}, nil
}

func (auth *httpAuth) AuthPlain(ctx context.Context, bearer string, username, password string) error {
	creds := struct {
		AccountName string `json:"accountName"`
		Passphrase  string `json:"passphrase"`
	}{
		AccountName: username,
		Passphrase:  password,
	}
	u, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("failed to marshal HTTP auth request: %v", err)
	}

	var buf bytes.Buffer
	buf.Write(u)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, auth.url, &buf)
	if err != nil {
		return fmt.Errorf("failed to create HTTP auth request: %v", err)
	}
	req.Header.Add("Authorization", "Bearer " + bearer)
	setHTTPForwardedHeader(ctx, req)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send HTTP auth request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		return newInvalidCredentialsError(errors.New("HTTP auth server returned forbidden"))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP auth error: %v", resp.Status)
	}

	respData := struct {
		success     bool
		accountName string
	}{}

	dec := json.NewDecoder(resp.Body)
	err = dec.Decode(&respData)
	if err != nil {
		return fmt.Errorf("failed to demarshal auth data: %v", err)
	}

	if !respData.success {
		return fmt.Errorf("HTTP auth error: %v", resp.Status)
	}
	return nil
}
