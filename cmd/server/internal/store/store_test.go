package store

import (
	"context"
	"testing"

	"github.com/appthrust/appserver-go/appserver/pgstore/testutil"
	"github.com/appthrust/skill-hub/cmd/server/internal/artifact"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
	"github.com/stretchr/testify/require"
)

func TestLazyArtifactAndDuplicateDigest(t *testing.T) {
	db, _ := testutil.Database(t, Open)
	ctx := context.Background()
	require.NoError(t, db.EnsureWorkspace(ctx, "project"))
	service := NewService(db, "project")
	c := domain.Caller{Kind: domain.KindPerson, Person: domain.Person{Sub: "person", Name: "Person"}, Permissions: []string{domain.PermRead, domain.PermPublish}}
	first := []domain.FileContent{{Path: domain.SkillFile, Data: []byte("---\nname: example\ndescription: A useful example skill for deterministic artifact generation.\n---\nfirst\n")}}
	v, created, err := service.Publish(ctx, c, registry.PublishRequest{Name: "example", Files: first})
	require.NoError(t, err)
	require.True(t, created)
	format := domain.FormatClaudePluginZip
	original, raw, err := service.Artifact(ctx, v.ID, format)
	require.NoError(t, err)
	require.NoError(t, service.Do(ctx, true, func(tx *Tx) error {
		return tx.Exec(`DELETE FROM skillhub_artifact WHERE version_id=$1 AND format=$2`, v.ID, format)
	}))
	rebuilt, data, err := service.Artifact(ctx, v.ID, format)
	require.NoError(t, err)
	require.Equal(t, original, rebuilt)
	require.Equal(t, raw, data)
	tree, err := artifact.Unpack(format, data)
	require.NoError(t, err)
	require.Equal(t, v.Digest, domain.TreeDigest(tree))
	second := []domain.FileContent{{Path: domain.SkillFile, Data: append(append([]byte(nil), first[0].Data...), []byte("second\n")...)}}
	parent := 1
	v, _, err = service.Publish(ctx, c, registry.PublishRequest{Name: "example", Parent: &parent, Note: "Second", Files: second})
	require.NoError(t, err)
	parent = 2
	_, _, err = service.Publish(ctx, c, registry.PublishRequest{Name: "example", Parent: &parent, Note: "Revert", Files: first})
	var rule *domain.RuleError
	require.ErrorAs(t, err, &rule)
	require.Equal(t, domain.CodeConflict, rule.Code)
	require.NoError(t, service.Do(ctx, false, func(tx *Tx) error {
		vs, err := tx.Versions(c, "example", false, 0, 10)
		require.Len(t, vs, 2)
		return err
	}))
}
