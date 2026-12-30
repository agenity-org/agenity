package pods

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"

	"github.com/agenity-org/agenity/internal/places"
)

// A disk of a cloud is on one node at a time (ReadWriteOnce), and several Pods of that node can use
// it together. So each Claude account has a claim of its own, and its Pods find each other by their
// labels (form). A person signs in in the first one, and nothing of the sign-in is ever copied.
//
// Two installations can be in one namespace, and both can have an account of the same ID. So the
// name of the installation is in the name of the claim, in its labels and in those of the Pods.

const (
	claimMost = "1Gi" // the smallest disk that clouds have. A sign-in is a few kilobytes
	longName  = 63    // of a claim, as for the other names of the cluster
)

// claimOf is the name of the claim of an account in this installation. One that is too long is cut,
// and ends with a part of the hash of all of it.
func (s *Settings) claimOf(account string) string {
	name := s.Owner + "-account-" + account
	if len(name) <= longName {
		return name
	}
	return fmt.Sprintf("%s-%.5x", name[:longName-11], sha256.Sum256([]byte(name)))
}

// ofAccount are the labels by which the claim of an account and its Pods are known.
func (s *Settings) ofAccount(account string) map[string]string {
	return map[string]string{labelOwner: s.Owner, labelAccount: account}
}

// claim is the one form that a claim of this program has.
func (s *Settings) claim(account string) object {
	spec := object{
		"accessModes": []string{"ReadWriteOnce"},
		"resources":   object{"requests": object{"storage": cmp.Or(s.AccountSize, claimMost)}},
	}
	if s.AccountClass != "" {
		spec["storageClassName"] = s.AccountClass
	}
	labels := object{"app.kubernetes.io/managed-by": "agenity"}
	for name, value := range s.ofAccount(account) {
		labels[name] = value
	}
	return object{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": object{"name": s.claimOf(account), "labels": labels}, "spec": spec,
	}
}

// hasClaim makes the claim of an account unless it is there. It belongs to nobody, not even to the
// account of this program: with that it would go away with the sign-in in it. This program cannot
// remove it either.
func (p *Pods) hasClaim(ctx context.Context, account string) error {
	path := "/api/v1/namespaces/" + url.PathEscape(p.Namespace) + "/persistentvolumeclaims"
	name := p.claimOf(account)
	// Not simply make it: a quota that is full says no before the cluster sees that it is there.
	err := p.isMine(ctx, path, name, account)
	if !isCode(err, http.StatusNotFound) {
		return err
	}
	if err = p.cluster.call(ctx, http.MethodPost, path, nil, p.claim(account), nil); isCode(err, http.StatusConflict) {
		return p.isMine(ctx, path, name, account) // somebody was faster
	}
	return err
}

// isMine is nil when the claim is there and is that of this account in this installation. The name
// alone does not say it: whoever may write in the namespace can give it to a claim.
func (p *Pods) isMine(ctx context.Context, path, name, account string) error {
	var is struct {
		Metadata struct {
			Labels map[string]string `json:"labels"`
		} `json:"metadata"`
	}
	if err := p.cluster.call(ctx, http.MethodGet, path+"/"+url.PathEscape(name), nil, nil, &is); err != nil {
		return err
	}
	for label, value := range p.ofAccount(account) {
		if is.Metadata.Labels[label] != value {
			return &places.Refusal{Code: places.Conflict, Message: fmt.Sprintf(
				"The disk %q in the cluster is not that of this account in this installation, so no agent gets a sign-in from it. Whoever runs the cluster can remove it, or give it the label %s=%s if it belongs here.", name, label, value)}
		}
	}
	return nil
}
