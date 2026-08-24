package backupartifact

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"strings"

	"filippo.io/age"
)

const signingSeedPrefix = "GFP-BACKUP-SIGNING-ED25519-SEED-V1:"

type BackupSigningKey struct {
	key   ed25519.PrivateKey
	keyID string
}

type X25519Identity struct {
	identity *age.X25519Identity
	keyID    string
}

func ParseBackupSigningKey(data []byte) (*BackupSigningKey, error) {
	value := string(data)
	if strings.TrimSpace(value) != value || !strings.HasPrefix(value, signingSeedPrefix) {
		return nil, ErrInvalidKey
	}
	seed, err := decodeRawBase64(strings.TrimPrefix(value, signingSeedPrefix), ed25519.SeedSize)
	if err != nil {
		return nil, ErrInvalidKey
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	return &BackupSigningKey{key: privateKey, keyID: SigningKeyID(publicKey)}, nil
}

func (key *BackupSigningKey) KeyID() string {
	if key == nil {
		return ""
	}
	return key.keyID
}

func ParseX25519Identity(data []byte) (*X25519Identity, error) {
	value := string(data)
	if strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n") {
		return nil, ErrInvalidKey
	}
	identity, err := age.ParseX25519Identity(value)
	if err != nil || identity.String() != value {
		return nil, ErrInvalidKey
	}
	recipient := identity.Recipient().String()
	return &X25519Identity{identity: identity, keyID: EncryptionKeyID(recipient)}, nil
}

func (identity *X25519Identity) KeyID() string {
	if identity == nil {
		return ""
	}
	return identity.keyID
}

func BackupSigningKeyFile(seed []byte) (string, error) {
	if len(seed) != ed25519.SeedSize {
		return "", ErrInvalidKey
	}
	return signingSeedPrefix + base64.RawURLEncoding.EncodeToString(seed), nil
}

func validateSigningKey(registry KeyRegistry, key *BackupSigningKey, expectedID string) (ed25519.PublicKey, error) {
	if key == nil || key.keyID == "" || key.keyID != expectedID {
		return nil, ErrKeyPurpose
	}
	record, ok := RegistryKey(registry, expectedID)
	if !ok || record.Purpose != PurposeBackupSigning || record.Algorithm != AlgorithmEd25519 {
		return nil, ErrKeyPurpose
	}
	if record.State == KeyStateRevoked {
		return nil, ErrKeyRevoked
	}
	if record.State != KeyStateActive {
		return nil, ErrKeyNotActive
	}
	publicKey := key.key.Public().(ed25519.PublicKey)
	if record.PublicKey != base64.RawURLEncoding.EncodeToString(publicKey) {
		return nil, ErrKeyPurpose
	}
	return publicKey, nil
}

func registrySigningPublicKey(registry KeyRegistry, keyID string) (ed25519.PublicKey, error) {
	record, ok := RegistryKey(registry, keyID)
	if !ok || record.Purpose != PurposeBackupSigning || record.Algorithm != AlgorithmEd25519 {
		return nil, ErrKeyPurpose
	}
	if record.State == KeyStateRevoked {
		return nil, ErrKeyRevoked
	}
	if record.State != KeyStateActive {
		return nil, ErrKeyNotActive
	}
	decoded, err := decodeRawBase64(record.PublicKey, ed25519.PublicKeySize)
	if err != nil {
		return nil, ErrInvalidRecord
	}
	return ed25519.PublicKey(decoded), nil
}

func policyRecipients(policy Policy, registry KeyRegistry, sealing bool) ([]age.Recipient, error) {
	recipients := make([]age.Recipient, 0, len(policy.Recipients))
	for _, selected := range policy.Recipients {
		record, ok := RegistryKey(registry, selected.KeyID)
		if !ok || record.Purpose != PurposeBackupEncryption || record.Algorithm != AlgorithmAgeX25519 || record.Recipient != selected.Recipient {
			return nil, ErrKeyPurpose
		}
		switch record.State {
		case KeyStateActive:
		case KeyStateDecryptOnly:
			if sealing {
				return nil, ErrKeyNotActive
			}
		case KeyStateRevoked:
			return nil, ErrKeyRevoked
		default:
			return nil, ErrInvalidRecord
		}
		recipient, err := age.ParseX25519Recipient(record.Recipient)
		if err != nil || recipient.String() != record.Recipient {
			return nil, fmt.Errorf("%w: recipient", ErrInvalidRecord)
		}
		recipients = append(recipients, recipient)
	}
	return recipients, nil
}

func validateIdentity(policy Policy, registry KeyRegistry, identity *X25519Identity) error {
	if identity == nil || identity.identity == nil {
		return ErrInvalidKey
	}
	record, ok := RegistryKey(registry, identity.keyID)
	if !ok || record.Purpose != PurposeBackupEncryption || record.Algorithm != AlgorithmAgeX25519 || record.Recipient != identity.identity.Recipient().String() {
		return ErrIncorrectRecipient
	}
	if record.State == KeyStateRevoked {
		return ErrKeyRevoked
	}
	if record.State != KeyStateActive && record.State != KeyStateDecryptOnly {
		return ErrKeyPurpose
	}
	for _, recipient := range policy.Recipients {
		if recipient.KeyID == identity.keyID && recipient.Recipient == record.Recipient {
			return nil
		}
	}
	return ErrIncorrectRecipient
}
