package consul

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	consulApi "github.com/hashicorp/consul/api/v2"
)

var errConsulLogin = errors.New("failed to log in to Consul")

const consulACLDisabledMessage = "ACL support disabled"

type consulToken struct {
	secretID       string
	expirationTime *time.Time
	authMethod     string
}

type tokenProvider interface {
	GetToken(ctx context.Context) (*consulToken, error)
}

type loginTokenProvider struct {
	credentials loginCredentials
	acl         func() *consulApi.ACL
}

func (p *loginTokenProvider) GetToken(ctx context.Context) (*consulToken, error) {
	authMethod := p.credentials.AuthMethod()
	bearer, err := p.credentials.BearerToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get bearer token for auth method '%s': %w", authMethod, err)
	}
	if bearer == "" {
		return &consulToken{}, nil
	}

	aclToken, _, err := p.acl().Login(&consulApi.ACLLoginParams{
		AuthMethod:  authMethod,
		BearerToken: bearer,
	}, nil)
	if isConsulACLDisabled(err) {
		logger.InfoC(ctx, "Consul ACLs are disabled: working without a Consul token")
		return &consulToken{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w with auth method '%s': %w", errConsulLogin, authMethod, err)
	}

	return &consulToken{
		secretID:       aclToken.SecretID,
		expirationTime: aclToken.ExpirationTime,
		authMethod:     aclToken.AuthMethod,
	}, nil
}

// IsACLDisabled reports whether a Consul HTTP response means that the Consul cluster has its ACL system disabled:
// statusCode is 401 and body is "ACL support disabled", surrounding whitespace ignored.
func IsACLDisabled(statusCode int, body string) bool {
	return statusCode == http.StatusUnauthorized && strings.TrimSpace(body) == consulACLDisabledMessage
}

func isConsulACLDisabled(err error) bool {
	var statusErr consulApi.StatusError
	return errors.As(err, &statusErr) && IsACLDisabled(statusErr.Code, statusErr.Body)
}
