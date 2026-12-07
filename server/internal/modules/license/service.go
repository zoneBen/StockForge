package license

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/licensekit"
)

const licenseFileName = "license.sigil"

// Options configures the license service.
type Options struct {
	Dir               string
	Product           string
	TenantID          int64
	Verifier          Verifier
	Registry          *Registry
	Now               clock.Clock
	Logger            *slog.Logger
	CacheTTL          time.Duration
	ClientCacheTTL    time.Duration
	TrustProxyHeaders bool
	// CorePinned reports whether the active verifier pins the Sigil core hash.
	CorePinned bool
	// DisableGate keeps the license management UI available but skips client
	// approval and license enforcement. Local development only.
	DisableGate bool
}

// Service owns the imported license, verifies it and gates API access.
type Service struct {
	dir               string
	product           string
	tenantID          int64
	verifier          Verifier
	registry          *Registry
	now               clock.Clock
	logger            *slog.Logger
	cacheTTL          time.Duration
	clientCacheTTL    time.Duration
	trustProxyHeaders bool
	disableGate       bool
	corePinned        bool

	profile licensekit.Profile

	mu           sync.RWMutex
	status       LicenseStatus
	licenseBytes []byte
	verifiedAt   time.Time
	refreshMu    sync.Mutex

	clientMu    sync.Mutex
	clientCache map[string]cachedClient

	localIPs map[string]struct{}
}

type cachedClient struct {
	client *Client
	at     time.Time
}

// New builds the license service and loads any license already on disk.
func New(opts Options) (*Service, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "./data/license"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create license dir: %w", err)
	}
	product := strings.TrimSpace(opts.Product)
	if product == "" {
		product = "stockforge"
	}
	now := opts.Now
	if now == nil {
		now = clock.System{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	cacheTTL := opts.CacheTTL
	if cacheTTL <= 0 {
		cacheTTL = 60 * time.Second
	}
	clientTTL := opts.ClientCacheTTL
	if clientTTL <= 0 {
		clientTTL = 15 * time.Second
	}
	tenantID := opts.TenantID
	if tenantID <= 0 {
		tenantID = 1
	}
	if opts.Verifier == nil {
		return nil, fmt.Errorf("license verifier is not configured")
	}

	profile, err := licensekit.CollectProfile()
	if err != nil {
		return nil, fmt.Errorf("collect machine profile: %w", err)
	}
	svc := &Service{
		dir: dir, product: product, tenantID: tenantID,
		verifier: opts.Verifier, registry: opts.Registry,
		now: now, logger: logger, cacheTTL: cacheTTL,
		clientCacheTTL: clientTTL, trustProxyHeaders: opts.TrustProxyHeaders,
		disableGate: opts.DisableGate,
		corePinned:  opts.CorePinned,
		profile:     profile, clientCache: make(map[string]cachedClient),
		localIPs: collectLocalIPs(),
	}
	svc.status = svc.baseStatus()
	svc.status.State = StateMissing
	svc.status.Message = stateMessage(StateMissing)
	if err := svc.Refresh(context.Background()); err != nil {
		logger.Warn("load license failed", "error", err)
	}
	return svc, nil
}

// TenantID returns the tenant this service is scoped to.
func (s *Service) TenantID() int64 { return s.tenantID }

// Registry exposes the client registry to the HTTP handlers.
func (s *Service) Registry() *Registry { return s.registry }

// Verifier exposes the configured verifier (tests).
func (s *Service) Verifier() Verifier { return s.verifier }

// MachineInfo returns the current machine profile.
func (s *Service) MachineInfo() MachineInfo {
	return MachineInfo{
		MachineCode: s.profile.MachineID,
		OS:          s.profile.OS,
		Arch:        s.profile.Arch,
		Profile:     s.profile,
	}
}

// MachineFile returns the encrypted machine profile exchanged with the issuer.
func (s *Service) MachineFile() (MachineFile, error) {
	raw, err := json.Marshal(s.profile)
	if err != nil {
		return MachineFile{}, apperr.Internal("生成机器码文件失败").WithCause(err)
	}
	sealed, err := licensekit.Seal(raw)
	if err != nil {
		return MachineFile{}, apperr.Internal("加密机器码文件失败").WithCause(err)
	}
	return MachineFile{
		FileName:      "stockforge-machine.sfm",
		ContentBase64: base64.StdEncoding.EncodeToString(sealed),
	}, nil
}

// Refresh re-reads and re-verifies the license file from disk.
func (s *Service) Refresh(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	path := filepath.Join(s.dir, licenseFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.mu.Lock()
			s.licenseBytes = nil
			s.status = s.baseStatus()
			s.status.State = StateMissing
			s.status.Message = stateMessage(StateMissing)
			s.verifiedAt = s.now.Now()
			s.mu.Unlock()
			return nil
		}
		return fmt.Errorf("read license: %w", err)
	}
	return s.applyVerified(ctx, data)
}

func (s *Service) applyVerified(ctx context.Context, data []byte) error {
	plain, unwrapErr := licensekit.Unwrap(data)
	if unwrapErr != nil {
		status := s.baseStatus()
		status.State = StateInvalid
		status.Valid = false
		status.Code = licensekit.CodeInvalidFormat.String()
		status.Message = "授权文件无法解密或已损坏"
		s.mu.Lock()
		s.licenseBytes = data
		s.status = status
		s.verifiedAt = s.now.Now()
		s.mu.Unlock()
		return nil
	}
	verified, verifyErr := s.verifier.Verify(ctx, plain, s.profile, s.now.Now())
	status := s.statusFromVerification(verified, verifyErr)
	if verifyErr != nil {
		s.mu.Lock()
		s.licenseBytes = data
		s.status = status
		s.verifiedAt = s.now.Now()
		s.mu.Unlock()
		return nil
	}
	if verified == nil || verified.Payload == nil {
		status.State = StateInvalid
		status.Valid = false
		status.Message = stateMessage(StateInvalid)
		s.mu.Lock()
		s.licenseBytes = data
		s.status = status
		s.verifiedAt = s.now.Now()
		s.mu.Unlock()
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(verified.Payload.Product), s.product) {
		status.State = StateInvalid
		status.Valid = false
		status.Code = licensekit.CodeInvalidFormat.String()
		status.Message = "授权文件的产品标识不匹配"
		s.mu.Lock()
		s.licenseBytes = data
		s.status = status
		s.verifiedAt = s.now.Now()
		s.mu.Unlock()
		return nil
	}

	s.mu.Lock()
	s.licenseBytes = data
	s.status = status
	s.verifiedAt = s.now.Now()
	s.mu.Unlock()

	if s.registry != nil {
		if err := s.registry.EnforceLimits(ctx, s.tenantID, status.Limits, status.MobileAllowed); err != nil {
			s.logger.Warn("enforce client limits failed", "error", err)
		}
	}
	// Limits or the mobile entitlement may have changed; drop cached client
	// statuses so the next request sees the new decision immediately.
	s.invalidateAllClients()
	return nil
}

// EnsureFresh refreshes the license when the cached result is older than the
// configured TTL.
func (s *Service) EnsureFresh(ctx context.Context) {
	s.mu.RLock()
	verifiedAt := s.verifiedAt
	s.mu.RUnlock()
	if !verifiedAt.IsZero() && s.now.Now().Sub(verifiedAt) < s.cacheTTL {
		return
	}
	if err := s.Refresh(ctx); err != nil {
		s.logger.Warn("refresh license failed", "error", err)
	}
}

// Status returns the current license state, counts and machine code.
func (s *Service) Status(ctx context.Context) LicenseStatus {
	s.EnsureFresh(ctx)
	s.mu.RLock()
	status := s.status
	s.mu.RUnlock()

	if status.Valid && status.ExpiresAt != nil && s.now.Now().Unix() > *status.ExpiresAt {
		status.State = StateExpired
		status.Valid = false
		status.Code = licensekit.CodeExpired.String()
		status.Message = stateMessage(StateExpired)
	}
	if s.registry != nil {
		if counts, err := s.registry.Counts(ctx, s.tenantID); err == nil {
			status.Counts = counts
		} else {
			s.logger.Warn("count clients failed", "error", err)
		}
	}
	return status
}

// AllowsBusiness reports whether business endpoints may run.
func (s *Service) AllowsBusiness(ctx context.Context) bool {
	s.EnsureFresh(ctx)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.status.Valid {
		return false
	}
	if s.status.ExpiresAt != nil && s.now.Now().Unix() > *s.status.ExpiresAt {
		return false
	}
	return true
}

// CurrentStatus returns the cached status without a counts query (middleware).
func (s *Service) CurrentStatus() LicenseStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// Edition returns "single" or "multi".
func (s *Service) Edition() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.status.EditionKnown {
		return ""
	}
	return s.status.Edition
}

// MobileAllowed reports whether the mobile app is licensed.
func (s *Service) MobileAllowed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status.MobileAllowed
}

// Limits returns the signed client limits.
func (s *Service) Limits() Limits {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status.Limits
}

// Import validates and atomically stores a new license file.
func (s *Service) Import(ctx context.Context, data []byte) (LicenseStatus, error) {
	if len(data) == 0 {
		return LicenseStatus{}, apperr.Validation("授权文件为空")
	}
	if len(data) > licensekit.MaxEnvelopeSize {
		return LicenseStatus{}, apperr.Validation("授权文件过大")
	}
	plain, unwrapErr := licensekit.Unwrap(data)
	if unwrapErr != nil {
		return LicenseStatus{}, apperr.Validation("授权文件无法解密或已损坏")
	}
	verification, err := s.verifier.Verify(ctx, plain, s.profile, s.now.Now())
	if err != nil {
		return LicenseStatus{}, importError(err)
	}
	if verification == nil || verification.Payload == nil {
		return LicenseStatus{}, apperr.Validation("授权文件无效")
	}
	if !strings.EqualFold(strings.TrimSpace(verification.Payload.Product), s.product) {
		return LicenseStatus{}, apperr.Validation("授权文件的产品标识不匹配")
	}
	if desktop, _ := verification.Payload.ClientLimits(); desktop < 1 {
		return LicenseStatus{}, apperr.Validation("授权至少需要 1 个桌面客户端，避免管理员被锁在授权管理之外")
	}
	if err := writeAtomic(filepath.Join(s.dir, licenseFileName), data); err != nil {
		return LicenseStatus{}, apperr.Internal("保存授权文件失败").WithCause(err)
	}
	if err := s.applyVerified(ctx, data); err != nil {
		return LicenseStatus{}, apperr.Internal("应用授权文件失败").WithCause(err)
	}
	s.logger.Info("license imported",
		slog.String("license_id", verification.Payload.LicenseID),
		slog.String("customer", verification.Payload.Customer()))
	return s.Status(ctx), nil
}

// Export returns the installed license file, if any.
func (s *Service) Export() (LicenseExport, error) {
	s.mu.RLock()
	data := append([]byte(nil), s.licenseBytes...)
	s.mu.RUnlock()
	if len(data) == 0 {
		return LicenseExport{}, apperr.NotFound("尚未导入授权文件")
	}
	return LicenseExport{
		FileName:      licenseFileName,
		LicenseBase64: base64.StdEncoding.EncodeToString(data),
	}, nil
}

// ImportBase64 decodes and imports a license.
func (s *Service) ImportBase64(ctx context.Context, encoded string) (LicenseStatus, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return LicenseStatus{}, apperr.Validation("授权文件编码不正确")
	}
	return s.Import(ctx, data)
}

func (s *Service) baseStatus() LicenseStatus {
	limits := Limits{DesktopClients: 1, MobileClients: 0}
	return LicenseStatus{
		State:          StateMissing,
		Edition:        "single",
		Modules:        []string{},
		MachineCode:    s.profile.MachineID,
		MachineOS:      s.profile.OS,
		MachineArch:    s.profile.Arch,
		MachineMode:    string(licensekit.MachineModeNone),
		MachineScoreBP: 0,
		Limits:         limits,
		VerifiedAt:     s.now.Now(),
		CorePinned:     s.corePinned,
	}
}

func (s *Service) statusFromVerification(verification *Verification, err error) LicenseStatus {
	status := s.baseStatus()
	status.VerifiedAt = s.now.Now()
	if verification != nil {
		status.MachineScoreBP = verification.MachineScoreBP
	}
	if err != nil {
		code := licensekit.CodeCoreInternal
		message := err.Error()
		if typed, ok := err.(*licensekit.Error); ok {
			code = typed.Code
			message = typed.Message
		}
		status.State = stateForCode(code)
		status.Code = code.String()
		status.Message = stateMessage(status.State)
		if status.Message == "" {
			status.Message = message
		}
		if verification != nil && verification.Payload != nil {
			s.fillPayload(&status, verification.Payload)
		}
		return status
	}
	status.State = StateValid
	status.Valid = true
	if verification != nil && verification.Payload != nil {
		s.fillPayload(&status, verification.Payload)
	}
	return status
}

func (s *Service) fillPayload(status *LicenseStatus, payload *licensekit.Payload) {
	status.EditionKnown = true
	status.LicenseID = payload.LicenseID
	status.Product = payload.Product
	status.Customer = payload.Customer()
	status.Edition = payload.Edition()
	status.Modules = append([]string(nil), payload.Modules...)
	status.MobileAllowed = payload.MobileAllowed()
	status.NotBefore = payload.NotBefore
	status.ExpiresAt = payload.ExpiresAt
	if payload.Machine != nil {
		status.MachineMode = string(payload.Machine.Mode)
	} else {
		status.MachineMode = string(licensekit.MachineModeNone)
	}
	desktop, mobile := payload.ClientLimits()
	status.Limits = Limits{DesktopClients: desktop, MobileClients: mobile}
	if payload.ExpiresAt != nil && s.now.Now().Unix() > *payload.ExpiresAt {
		status.State = StateExpired
		status.Valid = false
		status.Code = licensekit.CodeExpired.String()
		status.Message = stateMessage(StateExpired)
	}
}

func stateForCode(code licensekit.Code) string {
	switch code {
	case licensekit.CodeExpired:
		return StateExpired
	case licensekit.CodeNotYetValid:
		return StateNotYetValid
	case licensekit.CodeMachineMismatch:
		return StateMachineMismatch
	case licensekit.CodeUntrustedKey:
		return StateUntrustedKey
	case licensekit.CodeBadSignature:
		return StateBadSignature
	case licensekit.CodeInvalidFormat, licensekit.CodeUnsupportedVersion:
		return StateInvalid
	default:
		return StateCoreError
	}
}

func stateMessage(state string) string {
	switch state {
	case StateMissing:
		return "尚未导入授权文件"
	case StateValid:
		return "授权有效"
	case StateExpired:
		return "授权已过期，请导入新的授权文件"
	case StateNotYetValid:
		return "授权尚未生效，请检查服务器时间或授权文件"
	case StateMachineMismatch:
		return "授权文件与当前服务器机器码不匹配，请重新申请授权"
	case StateUntrustedKey:
		return "授权文件不是由受信任的签发密钥签发"
	case StateBadSignature:
		return "授权文件签名校验失败"
	case StateInvalid:
		return "授权文件无效或格式不正确"
	default:
		return "授权校验失败"
	}
}

func importError(err error) error {
	typed, ok := err.(*licensekit.Error)
	if !ok {
		return apperr.Validation("授权文件无效").WithCause(err)
	}
	state := stateForCode(typed.Code)
	message := stateMessage(state)
	if message == "" {
		message = typed.Message
	}
	return apperr.Validation(message).WithCause(err)
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".license-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempName, 0o600); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
