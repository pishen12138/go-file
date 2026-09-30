package authn

import (
	"context"
	"fmt"
)

// ResolveEffectivePolicy returns the current Session user's fully resolved
// policy. Bearer actors are rejected because the P1 policy endpoint is
// Session-only.
func (m *Manager) ResolveEffectivePolicy(ctx context.Context, actor Actor) (EffectivePolicy, error) {
	if err := validateContext(ctx); err != nil {
		return EffectivePolicy{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return EffectivePolicy{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return EffectivePolicy{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	return m.effectivePolicyTx(ctx, tx, validated.UserID)
}

// AuthorizeCapability revalidates user, membership, Group, and override state
// in one authority transaction. Token scopes remain an additional constraint.
func (m *Manager) AuthorizeCapability(ctx context.Context, actor Actor, capability Capability) (EffectivePolicy, error) {
	if err := validateContext(ctx); err != nil {
		return EffectivePolicy{}, err
	}
	if _, known := capabilityAllowed(PolicyCapabilities{}, capability); !known {
		return EffectivePolicy{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return EffectivePolicy{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{capability: capability})
	if err != nil {
		return EffectivePolicy{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	return m.effectivePolicyTx(ctx, tx, validated.UserID)
}

// AuthorizeWebUpload is the HTTP preflight contract. Intake Reserve repeats
// this check in its write transaction before accepting a reservation.
func (m *Manager) AuthorizeWebUpload(ctx context.Context, actor Actor, expectedBytes int64) (EffectivePolicy, error) {
	if expectedBytes < 0 {
		return EffectivePolicy{}, ErrInvalidInput
	}
	policy, err := m.AuthorizeCapability(ctx, actor, CapabilityUploadWeb)
	if err != nil {
		return EffectivePolicy{}, err
	}
	if policy.NumericLimits.MaxFileSizeBytes != 0 && expectedBytes > policy.NumericLimits.MaxFileSizeBytes {
		return EffectivePolicy{}, fmt.Errorf("%w: effective maximum file size exceeded", ErrPermissionDenied)
	}
	return policy, nil
}
