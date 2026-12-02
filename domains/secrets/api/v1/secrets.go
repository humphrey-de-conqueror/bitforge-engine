package v1

import "context"

// SecretRef is a non-sensitive pointer (e.g. "secret://ssh/cloud-runner") passed across domains.
type SecretRef string

type SecretKind string

const (
	KindSSHPrivateKey SecretKind = "ssh_private_key"
	KindSigningKey    SecretKind = "signing_key"
	KindAPIToken      SecretKind = "api_token"
)

type SecretMetadata struct {
	Ref       SecretRef  `json:"ref"`
	Kind      SecretKind `json:"kind"`
	Label     string     `json:"label"`
	CreatedAt string     `json:"created_at"`
}

// ResolvedSecret is strictly ephemeral in memory and never serialized to JSON logs.
type ResolvedSecret struct {
	Ref   SecretRef  `json:"-"`
	Kind  SecretKind `json:"-"`
	Bytes []byte     `json:"-"`
}

type StoreSecretCmd struct {
	Ref   SecretRef  `json:"ref"`
	Kind  SecretKind `json:"kind"`
	Label string     `json:"label"`
	Value []byte     `json:"value"` // Accepts raw pasted key or file bytes
}

type Service interface {
	StoreSecret(ctx context.Context, cmd StoreSecretCmd) (SecretMetadata, error)
	DeleteSecret(ctx context.Context, ref SecretRef) error
	ResolveSecretRef(ctx context.Context, ref SecretRef) (ResolvedSecret, error)
	ListSecretRefs(ctx context.Context) ([]SecretMetadata, error)
}