//go:build easyconnect

package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/soundadam/nju-connect/internal/backend"
	gatewayauth "github.com/soundadam/nju-connect/internal/backend/easyconnect/auth"
	nativeapp "github.com/soundadam/nju-connect/internal/backend/easyconnect/session"
	"github.com/soundadam/nju-connect/internal/config"
	"github.com/soundadam/nju-connect/internal/core"
	"github.com/soundadam/nju-connect/internal/credential"
	"github.com/soundadam/nju-connect/internal/runtime"
	"github.com/soundadam/nju-connect/internal/runtimecontrol"
	"github.com/soundadam/nju-connect/internal/sessiontoken"
)

// NativeSession is the in-process EasyConnect runtime.
type NativeSession interface {
	Run(context.Context) error
	Close() error
	Traffic() nativeapp.TrafficSnapshot
	Profile() runtime.ProtocolProfileMetadata
}

// NewEasyConnectSession is the production Deps.EasyConnectSession.
func NewEasyConnectSession(sessionConfig nativeapp.SessionConfig) (NativeSession, error) {
	return nativeapp.NewSession(sessionConfig)
}

func connectEasyConnect(
	ctx context.Context,
	deps Deps,
	paths config.Paths,
	configured config.Config,
	background bool,
	events ConnectEvents,
) (ConnectResult, error) {
	if background && deps.StartBackground == nil {
		return ConnectResult{}, errors.New("prepare native runtime: background starter is unavailable")
	}
	if !background && deps.EasyConnectSession == nil {
		return ConnectResult{}, errors.New("prepare native runtime: session factory is unavailable")
	}
	var session *gatewayauth.Session
	err := signIn(ctx, deps, &configured, func() error {
		password, err := readSavedPassword(deps, paths, configured)
		if err != nil {
			return err
		}
		defer credential.Clear(password)
		session, err = authenticateEasyConnect(ctx, configured, password, func() ([]byte, error) {
			return deps.Interaction.VerificationCode(ctx, "")
		})
		if err != nil && !errors.Is(err, backend.ErrCredentialRejected) {
			return fmt.Errorf("authenticate gateway: %w", err)
		}
		return err
	})
	if err != nil {
		return ConnectResult{}, err
	}
	defer session.Close()
	events.authenticated(backend.EasyConnect, false)

	bootstrap, err := session.ProbeBootstrap(ctx)
	if err != nil {
		return ConnectResult{}, fmt.Errorf("initialize gateway session: %w", err)
	}
	plan, err := core.BuildDataplanePlan(session.State(), bootstrap)
	if err != nil {
		return ConnectResult{}, fmt.Errorf("model native dataplane: %w", err)
	}

	logPath := filepath.Join(paths.Root, "runtime.log")
	var application NativeSession
	var backgroundPID int
	statusTracker := NewRuntimeStatusTracker(runtime.ProfileCommunityUTLSCompat)
	err = session.WithNativeGatewayToken(func(token sessiontoken.NativeGatewayToken) error {
		sessionConfig := nativeapp.SessionConfig{
			Settings:               configured,
			Plan:                   plan,
			NativeGatewayToken:     token,
			NativeProfile:          runtime.ProfileCommunityUTLSCompat,
			TrafficPublishInterval: time.Second,
		}
		if background {
			var startErr error
			backgroundPID, startErr = deps.StartBackground(sessionConfig, logPath)
			return startErr
		}
		var buildErr error
		sessionConfig.Observer = RuntimeStatusObserver(events.Runtime, statusTracker)
		application, buildErr = deps.EasyConnectSession(sessionConfig)
		return buildErr
	})
	if err != nil {
		return ConnectResult{}, fmt.Errorf("prepare native runtime: %w", err)
	}
	if background {
		return ConnectResult{BackgroundPID: backgroundPID, LogPath: logPath}, nil
	}
	if application == nil {
		return ConnectResult{}, errors.New("prepare native runtime: session factory returned no session")
	}
	defer application.Close()
	statusServer, err := runtimecontrol.Serve(runtimecontrol.Path(paths.Root), func() runtimecontrol.Snapshot {
		statusTracker.UpdateTraffic(application.Traffic(), time.Now())
		return statusTracker.Snapshot()
	})
	if err != nil {
		return ConnectResult{}, fmt.Errorf("prepare runtime status: %w", err)
	}
	defer statusServer.Close()
	events.started(application.Profile())

	runtimeContext, cancelRuntime := context.WithCancel(ctx)
	defer cancelRuntime()
	statusServer.SetStop(cancelRuntime)
	return ConnectResult{}, runResult(runtimeContext, application.Run(runtimeContext))
}

// runResult turns how an EasyConnect runtime ended into the error the user
// sees: nil when it was stopped on purpose.
func runResult(ctx context.Context, err error) error {
	if err == nil || (ctx.Err() != nil && errors.Is(err, context.Canceled)) {
		return nil
	}
	if errors.Is(err, runtime.ErrRenewalRequired) {
		return errors.New(`renewal_required: run "nju-connect connect" to sign in again`)
	}
	var failure *runtime.TransportFailure
	if errors.As(err, &failure) {
		return fmt.Errorf("native transport: %s", failure.Error())
	}
	return errors.New("native transport: runtime_stopped")
}

// authenticateEasyConnect signs in to an EasyConnect gateway, asking for a
// verification code when the gateway wants one. A refused password wraps
// backend.ErrCredentialRejected.
func authenticateEasyConnect(
	ctx context.Context,
	configured config.Config,
	password []byte,
	readVerificationCode func() ([]byte, error),
) (*gatewayauth.Session, error) {
	client, err := gatewayauth.New(gatewayauth.Options{
		Server:        configured.Server,
		TLSInsecure:   configured.TLSInsecure,
		UpstreamProxy: configured.UpstreamProxy,
		Timeout:       gatewayAuthTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("prepare authentication: %w", err)
	}
	defer client.Close()

	result, err := client.AuthenticatePassword(ctx, configured.Username, password)
	if err != nil {
		return nil, fmt.Errorf("password authentication: %w", err)
	}
	if result.NeedsSMS() {
		if err := client.PrepareSMS(ctx); err != nil {
			return nil, err
		}
		if readVerificationCode == nil {
			return nil, errors.New("verification code input is required")
		}
		code, err := readVerificationCode()
		if err != nil {
			return nil, err
		}
		result, err = func() (gatewayauth.Result, error) {
			defer credential.Clear(code)
			return client.AuthenticateSMS(ctx, code)
		}()
		if err != nil {
			return nil, fmt.Errorf("verification code authentication: %w", err)
		}
	} else if !result.Accepted() && result.NextService == "" {
		return nil, fmt.Errorf("%w (gateway code %d)", backend.ErrCredentialRejected, result.Code)
	}
	if !result.Accepted() {
		if result.NextService != "" {
			return nil, errors.New("gateway requires an unsupported authentication step")
		}
		return nil, fmt.Errorf("gateway rejected authentication with code %d", result.Code)
	}
	return client.TakeSession()
}
