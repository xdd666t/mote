package grok

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

type httpStatusErr struct {
	status int
	msg    string
}

func (e *httpStatusErr) Error() string { return e.msg }

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	pl := decodePayload(acc)
	if pl.AuthMode == AuthModeAPIKey {
		empty := ""
		reauthFalse := false
		return spi.AccountMutation{
			QuotaError:       &empty,
			RequiresReauth:   &reauthFalse,
			ReauthReason:     &empty,
			TouchedRefreshed: true,
		}, nil
	}
	creds := p.openCredentials(acc)
	if creds.AccessToken == "" && creds.RefreshToken == "" {
		reauth := true
		reason := "缺少 Grok OIDC 凭据，请重新登录"
		return spi.AccountMutation{RequiresReauth: &reauth, ReauthReason: &reason}, nil
	}

	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	needRefresh := creds.AccessToken == "" || (pl.ExpiresAt > 0 && time.Now().Unix() >= pl.ExpiresAt-300)
	credsUpdated := false
	if needRefresh && creds.RefreshToken != "" {
		if tr, err := p.refreshOIDCToken(ctx, creds.RefreshToken, pl.TokenEndpoint, pl.OIDCClientID); err == nil {
			creds.AccessToken = strings.TrimSpace(tr.AccessToken)
			if strings.TrimSpace(tr.RefreshToken) != "" {
				creds.RefreshToken = strings.TrimSpace(tr.RefreshToken)
			}
			if tr.ExpiresIn > 0 {
				pl.ExpiresAt = time.Now().Unix() + tr.ExpiresIn
			}
			credsUpdated = true
		}
	}

	q, err := p.fetchQuotaBundle(ctx, pl, creds.AccessToken)
	if err != nil {
		var stErr *httpStatusErr
		if errors.As(err, &stErr) && stErr.status == http.StatusUnauthorized {
			if !credsUpdated && creds.RefreshToken != "" {
				if tr, rErr := p.refreshOIDCToken(ctx, creds.RefreshToken, pl.TokenEndpoint, pl.OIDCClientID); rErr == nil {
					creds.AccessToken = strings.TrimSpace(tr.AccessToken)
					if strings.TrimSpace(tr.RefreshToken) != "" {
						creds.RefreshToken = strings.TrimSpace(tr.RefreshToken)
					}
					if tr.ExpiresIn > 0 {
						pl.ExpiresAt = time.Now().Unix() + tr.ExpiresIn
					}
					credsUpdated = true
					q, err = p.fetchQuotaBundle(ctx, pl, creds.AccessToken)
				}
			}
		}
	}
	if err != nil {
		var stErr *httpStatusErr
		if errors.As(err, &stErr) {
			if stErr.status == http.StatusTooManyRequests && p.svc.Host != nil {
				p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "grok_429", false)
			}
			if stErr.status == http.StatusUnauthorized {
				reauth := true
				reason := "Grok 登录态已失效，请重新授权"
				mut := spi.AccountMutation{
					RequiresReauth:   &reauth,
					ReauthReason:     &reason,
					QuotaError:       &reason,
					TouchedRefreshed: true,
				}
				return mut, nil
			}
		}
		errMsg := err.Error()
		mut := spi.AccountMutation{QuotaError: &errMsg, TouchedRefreshed: true}
		if credsUpdated {
			sealed := p.sealCredentials(creds)
			mut.CredentialsSealed = &sealed
			mut.Payload = hostenv.MustMarshalJSON(pl)
		}
		return mut, err
	}
	if p.svc.Host != nil {
		p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
	}

	pl.PlanType = spi.NonEmptyOr(q.Plan, pl.PlanType)
	reauthFalse := false
	empty := ""
	mut := spi.AccountMutation{
		Payload:          hostenv.MustMarshalJSON(pl),
		Quota:            hostenv.MustMarshalJSON(q),
		QuotaError:       &empty,
		RequiresReauth:   &reauthFalse,
		ReauthReason:     &empty,
		TouchedRefreshed: true,
	}
	if credsUpdated {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
	}
	return mut, nil
}
